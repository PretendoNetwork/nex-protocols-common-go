package datastore

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/PretendoNetwork/nex-go/v2"
	"github.com/PretendoNetwork/nex-go/v2/types"
	"github.com/PretendoNetwork/nex-protocols-common-go/v2/datastore/database"
	common_globals "github.com/PretendoNetwork/nex-protocols-common-go/v2/globals"
	datastore "github.com/PretendoNetwork/nex-protocols-go/v2/datastore"
	datastore_constants "github.com/PretendoNetwork/nex-protocols-go/v2/datastore/constants"
	datastore_types "github.com/PretendoNetwork/nex-protocols-go/v2/datastore/types"
)

func (commonProtocol *CommonProtocol) deleteObjects(err error, packet nex.PacketInterface, callID uint32, params types.List[datastore_types.DataStoreDeleteParam], transactional types.Bool) (*nex.RMCMessage, *nex.Error) {
	if err != nil {
		common_globals.Logger.Error(err.Error())
		return nil, nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
	}

	manager := commonProtocol.manager
	connection := packet.Sender()
	endpoint := connection.Endpoint()

	if len(params) > datastore_constants.BatchProcessingCapacity {
		return nil, nex.NewError(nex.ResultCodes.DataStore.OverCapacity, "Tried to delete more than BATCH_PROCESSING_CAPACITY objects")
	}

	pResults := types.NewList[types.QResult]()

	dataIDs := types.NewList[types.UInt64]()
	for _, param := range params {
		dataIDs = append(dataIDs, param.DataID)
	}

	transaction, err := manager.BeginTransaction()
	if err != nil {
		// TODO - Send more specific errors?
		return nil, nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
	}

	// * Does nothing once the transaction has been committed successfully
	defer transaction.Rollback(context.Background())

	errCode := database.LockObjectsByDataIDs(transaction, dataIDs)
	if errCode != nil {
		return nil, errCode
	}

	objectInfos, errCode := database.GetDataStoreObjectsAllInfoLatest(transaction, dataIDs)
	if errCode != nil {
		return nil, errCode
	}

	ownerPIDs := make([]uint64, 0, len(objectInfos))
	for _, objectInfo := range objectInfos {
		if objectInfo.DelPermission.Permission == datastore_constants.PermissionFriend || objectInfo.DelPermission.Permission == datastore_constants.PermissionSpecifiedFriend {
			if !slices.Contains(ownerPIDs, uint64(objectInfo.OwnerID)) {
				ownerPIDs = append(ownerPIDs, uint64(objectInfo.OwnerID))
			}
		}
	}

	ownerFriendPIDs := make(map[uint64][]uint64)
	if len(ownerPIDs) != 0 && manager.GetUserFriendPIDsMulti != nil {
		ownerFriendPIDs = manager.GetUserFriendPIDsMulti(ownerPIDs)
	}

	now := time.Now().UTC()
	deletedDataIDs := types.NewList[types.UInt64]()

	var batchError *nex.Error

	for _, param := range params {
		if bool(transactional) && batchError != nil {
			break
		}

		objectInfo, ok := objectInfos[param.DataID]
		if !ok {
			batchError = nex.NewError(nex.ResultCodes.DataStore.NotFound, fmt.Sprintf("Object %d not found", param.DataID))
			pResults = append(pResults, types.NewQResultError(batchError.ResultCode))
			continue
		}

		// * Simulates an object having already been deleted earlier in the request
		if slices.Contains(deletedDataIDs, param.DataID) {
			batchError = nex.NewError(nex.ResultCodes.DataStore.NotFound, fmt.Sprintf("Object %d was deleted earlier in the call", param.DataID))
			pResults = append(pResults, types.NewQResultError(batchError.ResultCode))
			continue
		}

		if !objectInfo.Uploaded || !objectInfo.ExpireTime.Standard().After(now) {
			batchError = nex.NewError(nex.ResultCodes.DataStore.NotFound, fmt.Sprintf("Object %d not uploaded or expired", param.DataID))
			pResults = append(pResults, types.NewQResultError(batchError.ResultCode))
			continue
		}

		if objectInfo.Status != datastore_constants.DataStatusNone && objectInfo.Status != datastore_constants.DataStatusPending && objectInfo.Status != datastore_constants.DataStatusRejected {
			batchError = nex.NewError(nex.ResultCodes.DataStore.NotFound, fmt.Sprintf("Object %d has an unknown status", param.DataID))
			pResults = append(pResults, types.NewQResultError(batchError.ResultCode))
			continue
		}

		// TODO - Move this to VerifyObjectUpdatePermission?
		// * Objects in the DataID range 900,000-999,999 belong to the system, and a
		// * normal client is not allowed to touch them
		// * https://nintendo.wiki/wiki/Nintendo_Network/NEX/Protocols/DataStoreProtocol#Object_Data_ID
		if objectInfo.DataID < 1000000 {
			// * Unsure if this is the correct error, but it feels right
			batchError = nex.NewError(nex.ResultCodes.DataStore.OperationNotAllowed, fmt.Sprintf("Tried to delete system object %d", param.DataID))
			pResults = append(pResults, types.NewQResultError(batchError.ResultCode))
			continue
		}

		errCode := manager.VerifyObjectUpdatePermission(connection.PID(), objectInfo.MetaInfo(), objectInfo.UpdatePassword, param.UpdatePassword, ownerFriendPIDs[uint64(objectInfo.OwnerID)])
		if errCode != nil {
			batchError = nex.NewError(errCode.ResultCode, fmt.Sprintf("Object %d: %s", param.DataID, errCode.Message))
			pResults = append(pResults, types.NewQResultError(batchError.ResultCode))
			continue
		}

		deletedDataIDs = append(deletedDataIDs, param.DataID)
		pResults = append(pResults, types.NewQResultSuccess(nex.ResultCodes.DataStore.Unknown))
	}

	// * NOW we check the latest params error
	if bool(transactional) && batchError != nil {
		return nil, batchError
	}

	if errCode := database.DeleteObjectsByDataIDs(transaction, deletedDataIDs); errCode != nil {
		return nil, errCode
	}

	if err := transaction.Commit(context.Background()); err != nil {
		// TODO - Send more specific errors?
		return nil, nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
	}

	if transactional {
		// * Results list is empty when transactions are used
		pResults = types.NewList[types.QResult]()
	}

	rmcResponseStream := nex.NewByteStreamOut(endpoint.LibraryVersions(), endpoint.ByteStreamSettings())

	pResults.WriteTo(rmcResponseStream)

	rmcResponseBody := rmcResponseStream.Bytes()

	rmcResponse := nex.NewRMCSuccess(endpoint, rmcResponseBody)
	rmcResponse.ProtocolID = datastore.ProtocolID
	rmcResponse.MethodID = datastore.MethodDeleteObjects
	rmcResponse.CallID = callID

	return rmcResponse, nil
}
