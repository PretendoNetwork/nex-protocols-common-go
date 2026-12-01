package datastore

import (
	"context"

	"github.com/PretendoNetwork/nex-go/v2"
	"github.com/PretendoNetwork/nex-go/v2/types"
	"github.com/PretendoNetwork/nex-protocols-common-go/v2/datastore/database"
	common_globals "github.com/PretendoNetwork/nex-protocols-common-go/v2/globals"
	datastore "github.com/PretendoNetwork/nex-protocols-go/v2/datastore"
	datastore_constants "github.com/PretendoNetwork/nex-protocols-go/v2/datastore/constants"
	datastore_types "github.com/PretendoNetwork/nex-protocols-go/v2/datastore/types"
)

func (commonProtocol *CommonProtocol) perpetuateObject(err error, packet nex.PacketInterface, callID uint32, persistenceSlotID types.UInt16, dataID types.UInt64, deleteLastObject types.Bool) (*nex.RMCMessage, *nex.Error) {
	if err != nil {
		common_globals.Logger.Error(err.Error())
		return nil, nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
	}

	manager := commonProtocol.manager
	connection := packet.Sender()
	endpoint := connection.Endpoint()

	// * Defined up here unlike the other RMC handlers because theres
	// * so many early bails here. I dont super love this pattern, try
	// * to find a way around it
	rmcResponse := nex.NewRMCSuccess(endpoint, nil)
	rmcResponse.ProtocolID = datastore.ProtocolID
	rmcResponse.MethodID = datastore.MethodPerpetuateObject
	rmcResponse.CallID = callID

	if persistenceSlotID >= types.UInt16(datastore_constants.NumPersistenceSlot) {
		return nil, nex.NewError(nex.ResultCodes.DataStore.InvalidArgument, "Invalid persistence slot ID")
	}

	transaction, err := manager.BeginTransaction()
	if err != nil {
		// TODO - Send more specific errors?
		return nil, nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
	}

	// * Does nothing once the transaction has been committed successfully
	defer transaction.Rollback(context.Background())

	errCode := database.LockPersistenceSlot(transaction, connection.PID(), persistenceSlotID)
	if errCode != nil {
		return nil, errCode
	}

	// * Trying to use InvalidDataID on an empty slot does nothing, but
	// * a slot with an object already in it does error for some reason
	if dataID == types.UInt64(datastore_constants.InvalidDataID) {
		persistenceTarget := datastore_types.NewDataStorePersistenceTarget()
		persistenceTarget.OwnerID = connection.PID()
		persistenceTarget.PersistenceSlotID = persistenceSlotID

		oldDataIDs, errCode := database.GetObjectDataIDsByPersistenceTargets(transaction, types.List[datastore_types.DataStorePersistenceTarget]{persistenceTarget})
		if errCode != nil {
			return nil, errCode
		}

		if oldDataIDs[0] != types.UInt64(datastore_constants.InvalidDataID) {
			return nil, nex.NewError(nex.ResultCodes.DataStore.NotFound, "Tried to put INVALID_DATAID into a filled persistence slot")
		}

		return rmcResponse, nil
	}

	// * Lock the object too, after the slot, so that it cannot be perpetuated
	// * into two empty slots at the same time
	errCode = database.LockObjectsByDataIDs(transaction, types.List[types.UInt64]{dataID})
	if errCode != nil {
		return nil, errCode
	}

	ownerPID, currentSlotID, oldDataID, errCode := database.GetPerpetuationInfoByDataID(transaction, connection.PID(), persistenceSlotID, dataID)
	if errCode != nil {
		return nil, errCode
	}

	// * Only an object owner can perpetuate it
	if ownerPID != connection.PID() {
		return nil, nex.NewError(nex.ResultCodes.DataStore.PermissionDenied, "Tried to perpetuate another users object")
	}

	// * Trying to move an existing persisted object into an empty slot does nothing
	if currentSlotID != datastore_constants.InvalidPersistenceSlotID && currentSlotID != uint16(persistenceSlotID) && oldDataID == datastore_constants.InvalidDataID {
		return rmcResponse, nil
	}

	// * Trying to move an existing persisted object into an occupied slot is not allowed
	if currentSlotID != datastore_constants.InvalidPersistenceSlotID && currentSlotID != uint16(persistenceSlotID) && oldDataID != datastore_constants.InvalidDataID {
		return nil, nex.NewError(nex.ResultCodes.DataStore.OperationNotAllowed, "Tried to move an object that is already in a persistence slot into a persistence slot which is also already filled")
	}

	errCode = database.PerpetuateObject(transaction, connection.PID(), persistenceSlotID, uint64(dataID), deleteLastObject)
	if errCode != nil {
		common_globals.Logger.Errorf("Error on perpetuating object: %s", errCode.Error())
		return nil, errCode
	}

	if err := transaction.Commit(context.Background()); err != nil {
		// TODO - Send more specific errors?
		return nil, nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
	}

	return rmcResponse, nil
}
