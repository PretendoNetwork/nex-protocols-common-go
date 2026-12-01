package datastore

import (
	"context"
	"time"

	"github.com/PretendoNetwork/nex-go/v2"
	"github.com/PretendoNetwork/nex-go/v2/types"
	"github.com/PretendoNetwork/nex-protocols-common-go/v2/datastore/database"
	common_globals "github.com/PretendoNetwork/nex-protocols-common-go/v2/globals"
	datastore "github.com/PretendoNetwork/nex-protocols-go/v2/datastore"
	datastore_types "github.com/PretendoNetwork/nex-protocols-go/v2/datastore/types"
)

func (commonProtocol *CommonProtocol) completePostObject(err error, packet nex.PacketInterface, callID uint32, param datastore_types.DataStoreCompletePostParam) (*nex.RMCMessage, *nex.Error) {
	if err != nil {
		common_globals.Logger.Error(err.Error())
		return nil, nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
	}

	manager := commonProtocol.manager
	connection := packet.Sender()
	endpoint := connection.Endpoint()

	transaction, err := manager.BeginTransaction()
	if err != nil {
		// TODO - Send more specific errors?
		return nil, nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
	}

	// * Does nothing once the transaction has been committed successfully
	defer transaction.Rollback(context.Background())

	errCode := database.LockObjectsByDataIDs(transaction, types.List[types.UInt64]{param.DataID})
	if errCode != nil {
		return nil, errCode
	}

	objectInfos, errCode := database.GetDataStoreObjectsAllInfoLatest(transaction, types.List[types.UInt64]{param.DataID})
	if errCode != nil {
		return nil, nex.NewError(nex.ResultCodes.DataStore.Unknown, errCode.Message)
	}

	objectInfo, ok := objectInfos[param.DataID]
	if !ok {
		// * Unlike CompletePostObjects, this method uses DataStore::Unknown
		// * for objects which do not exist, rather than DataStore::NotFound
		return nil, nex.NewError(nex.ResultCodes.DataStore.Unknown, "Object not found")
	}

	// * If 3 hours pass and the upload was not completed, object
	// * is removed. Simulating this removal by just bailing
	if time.Now().UTC().Sub(objectInfo.CreatedTime.Standard()) >= 3*time.Hour {
		return nil, nex.NewError(nex.ResultCodes.DataStore.NotFound, "Tried to complete object more than 3 hours after it was prepared")
	}

	if objectInfo.OwnerID != connection.PID() {
		return nil, nex.NewError(nex.ResultCodes.DataStore.PermissionDenied, "Tried to complete another users object")
	}

	// * Cannot successfully complete an object more than once
	if objectInfo.Uploaded && bool(param.IsSuccess) {
		return nil, nex.NewError(nex.ResultCodes.DataStore.Unknown, "Object has already been completed")
	}

	// * Note: The official servers do not seem to validate this against S3.
	// *       Because of this, we do not either. But it might be something
	// *       to add later if it becomes a problem

	if param.IsSuccess {
		if errCode := database.MarkObjectsUploaded(transaction, types.List[types.UInt64]{param.DataID}); errCode != nil {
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

	rmcResponse := nex.NewRMCSuccess(endpoint, nil)
	rmcResponse.ProtocolID = datastore.ProtocolID
	rmcResponse.MethodID = datastore.MethodCompletePostObject
	rmcResponse.CallID = callID

	if commonProtocol.OnAfterCompletePostObject != nil {
		go commonProtocol.OnAfterCompletePostObject(packet, param)
	}

	return rmcResponse, nil
}
