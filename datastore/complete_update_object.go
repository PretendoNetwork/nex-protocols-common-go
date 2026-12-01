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

func (commonProtocol *CommonProtocol) completeUpdateObject(err error, packet nex.PacketInterface, callID uint32, param datastore_types.DataStoreCompleteUpdateParam) (*nex.RMCMessage, *nex.Error) {
	if err != nil {
		common_globals.Logger.Error(err.Error())
		return nil, nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
	}

	manager := commonProtocol.manager
	connection := packet.Sender()
	endpoint := connection.Endpoint()

	if param.DataID == types.UInt64(datastore_constants.InvalidDataID) {
		return nil, nex.NewError(nex.ResultCodes.DataStore.NotFound, "Tried to complete update using INVALID_DATAID")
	}

	transaction, err := manager.BeginTransaction()
	if err != nil {
		// TODO - Send more specific errors?
		return nil, nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
	}

	// * Does nothing once the transaction has been committed successfully
	defer transaction.Rollback(context.Background())

	// * Only the user who initiated the update can actually complete it
	preparer, flags, errCode := database.GetObjectUpdatePreparerAndFlags(transaction, param.DataID, param.Version)
	if errCode != nil {
		return nil, errCode
	}

	if preparer != connection.PID() {
		return nil, nex.NewError(nex.ResultCodes.DataStore.PermissionDenied, "Tried to complete another users update")
	}

	// * Note: The official servers do not seem to validate this against S3.
	// *       Because of this, we do not either. But it might be something
	// *       to add later if it becomes a problem

	if param.IsSuccess {
		if errCode := database.CompleteObjectUpdate(transaction, param.DataID, param.Version); errCode != nil {
			return nil, errCode
		}

		if flags.HasFlag(datastore_constants.DataFlagUseNotificationOnUpdate) {
			objectInfos, errCode := database.GetDataStoreObjectsAllInfoLatest(transaction, types.List[types.UInt64]{param.DataID})
			if errCode != nil {
				return nil, errCode
			}

			if errCode := database.SendUpdateNotifications(transaction, manager, objectInfos, connection.PID()); errCode != nil {
				return nil, errCode
			}
		}
	}

	if err := transaction.Commit(context.Background()); err != nil {
		// TODO - Send more specific errors?
		return nil, nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
	}

	rmcResponse := nex.NewRMCSuccess(endpoint, nil)
	rmcResponse.ProtocolID = datastore.ProtocolID
	rmcResponse.MethodID = datastore.MethodCompleteUpdateObject
	rmcResponse.CallID = callID

	return rmcResponse, nil
}
