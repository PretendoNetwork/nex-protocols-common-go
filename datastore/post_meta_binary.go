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

func (commonProtocol *CommonProtocol) postMetaBinary(err error, packet nex.PacketInterface, callID uint32, param datastore_types.DataStorePreparePostParam) (*nex.RMCMessage, *nex.Error) {
	// * This method functions identically to DataStore::PreparePostObject, except
	// * these objects do not use the file server. This is a more light-weight,
	// * and faster, way to manage "files" that are sufficently small

	if err != nil {
		common_globals.Logger.Error(err.Error())
		return nil, nex.NewError(nex.ResultCodes.DataStore.Unknown, "change_error")
	}

	if common_globals.HasSurrogatePair(param.Name) || common_globals.HasSurrogatePair(param.Tags...) {
		return nil, nex.NewError(nex.ResultCodes.PythonCore.ConversionError, "change_error")
	}

	manager := commonProtocol.manager
	connection := packet.Sender()
	endpoint := connection.Endpoint()

	if param.Size != 0 {
		return nil, nex.NewError(nex.ResultCodes.DataStore.InvalidArgument, "change_error")
	}

	// * Objects which do not use the file server cant be updated, so no
	// * update notifications can be generated for them
	if param.Flag.HasFlag(datastore_constants.DataFlagUseNotificationOnUpdate) {
		return nil, nex.NewError(nex.ResultCodes.DataStore.InvalidArgument, "change_error")
	}

	// * Server sets this if not set already
	if !param.Flag.HasFlag(datastore_constants.DataFlagNotUseFileServer) {
		param.Flag |= datastore_constants.DataFlagNotUseFileServer
	}

	transaction, err := manager.BeginTransaction()
	if err != nil {
		// TODO - Send more specific errors?
		return nil, nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
	}

	// * Does nothing once the transaction has been committed successfully
	defer transaction.Rollback(context.Background())

	dataID, errCode := database.InsertObjectByPreparePostParam(transaction, manager, connection.PID(), param)
	if errCode != nil {
		common_globals.Logger.Errorf("Error on object init: %s", errCode.Error())
		return nil, errCode
	}

	// TODO - Should this be moved inside InsertObjectByPreparePostParam?
	errCode = database.InsertObjectRatingSettings(transaction, dataID, param.RatingInitParams)
	if errCode != nil {
		common_globals.Logger.Errorf("Error on rating init: %s", errCode.Error())
		return nil, errCode
	}

	// TODO - Should this be moved inside InsertObjectByPreparePostParam?
	if param.PersistenceInitParam.PersistenceSlotID != types.UInt16(datastore_constants.InvalidPersistenceSlotID) {
		slot := param.PersistenceInitParam.PersistenceSlotID

		errCode = database.LockPersistenceSlot(transaction, connection.PID(), slot)
		if errCode != nil {
			return nil, errCode
		}

		oldDataID, err := database.GetPerpetuatedObjectID(transaction, connection.PID(), slot)
		if err != nil {
			common_globals.Logger.Errorf("Error on persisting object: %s", err.Error())
			return nil, err
		}

		if oldDataID != datastore_constants.InvalidDataID {
			err := database.UnperpetuateObjectByDataID(transaction, oldDataID, param.PersistenceInitParam.DeleteLastObject)
			if err != nil {
				common_globals.Logger.Errorf("Error on unperpetuating object: %s", err.Error())
				return nil, err
			}
		}

		err = database.PerpetuateObject(transaction, connection.PID(), param.PersistenceInitParam.PersistenceSlotID, dataID)
		if err != nil {
			common_globals.Logger.Errorf("Error on perpetuating object: %s", err.Error())
			return nil, err
		}
	}

	// TODO - Should this be moved inside InsertObjectByPreparePostParam?
	// * If DataFlagNeedCompletion is not set then the object is immediately "completed", so send
	// * its notifications now. Otherwise they get sent when the object is completed
	if !param.Flag.HasFlag(datastore_constants.DataFlagNeedCompletion) {
		objectInfos, errCode := database.GetDataStoreObjectsAllInfoLatest(transaction, types.List[types.UInt64]{types.UInt64(dataID)})
		if errCode != nil {
			return nil, errCode
		}

		if errCode := database.SendPostNotifications(transaction, manager, objectInfos, connection.PID()); errCode != nil {
			return nil, errCode
		}
	}

	if err := transaction.Commit(context.Background()); err != nil {
		// TODO - Send more specific errors?
		return nil, nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
	}

	rmcResponseStream := nex.NewByteStreamOut(endpoint.LibraryVersions(), endpoint.ByteStreamSettings())

	rmcResponseStream.WriteUInt64LE(dataID)

	rmcResponseBody := rmcResponseStream.Bytes()

	rmcResponse := nex.NewRMCSuccess(endpoint, rmcResponseBody)
	rmcResponse.ProtocolID = datastore.ProtocolID
	rmcResponse.MethodID = datastore.MethodPostMetaBinary
	rmcResponse.CallID = callID

	if commonProtocol.OnAfterPostMetaBinary != nil {
		go commonProtocol.OnAfterPostMetaBinary(packet, param)
	}

	return rmcResponse, nil
}
