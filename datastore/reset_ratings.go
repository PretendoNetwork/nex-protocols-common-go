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
)

func (commonProtocol *CommonProtocol) resetRatings(err error, packet nex.PacketInterface, callID uint32, dataIDs types.List[types.UInt64], transactional types.Bool) (*nex.RMCMessage, *nex.Error) {
	if err != nil {
		common_globals.Logger.Error(err.Error())
		return nil, nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
	}

	manager := commonProtocol.manager
	connection := packet.Sender()
	endpoint := connection.Endpoint()

	// * This IS BatchProcessingCapacity, unlike other rating methods
	if len(dataIDs) > datastore_constants.BatchProcessingCapacity {
		return nil, nex.NewError(nex.ResultCodes.DataStore.OverCapacity, "Tried to reset more than BATCH_PROCESSING_CAPACITY objects ratings")
	}

	transaction, err := manager.BeginTransaction()
	if err != nil {
		// TODO - Send more specific errors?
		return nil, nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
	}

	// * Does nothing once the transaction has been committed successfully
	defer transaction.Rollback(context.Background())

	// * Lock the slots until the end to prevent ratings made at the same time
	// * as the reset from messing with things
	errCode := database.LockRatingSlotsByDataIDs(transaction, dataIDs)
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
	resetDataIDs := types.NewList[types.UInt64]()
	pResults := types.NewList[types.QResult]()

	var batchError *nex.Error

	for _, dataID := range dataIDs {
		if bool(transactional) && batchError != nil {
			break
		}

		if dataID == types.UInt64(datastore_constants.InvalidDataID) {
			batchError = nex.NewError(nex.ResultCodes.DataStore.NotFound, "Tried to reset ratings using INVALID_DATAID")
			pResults = append(pResults, types.NewQResultError(batchError.ResultCode))
			continue
		}

		objectInfo, ok := objectInfos[dataID]
		if !ok {
			batchError = nex.NewError(nex.ResultCodes.DataStore.NotFound, fmt.Sprintf("Object %d not found", dataID))
			pResults = append(pResults, types.NewQResultError(batchError.ResultCode))
			continue
		}

		if !objectInfo.Uploaded || !objectInfo.ExpireTime.Standard().After(now) {
			batchError = nex.NewError(nex.ResultCodes.DataStore.NotFound, fmt.Sprintf("Object %d not uploaded or expired", dataID))
			pResults = append(pResults, types.NewQResultError(batchError.ResultCode))
			continue
		}

		if objectInfo.Status != datastore_constants.DataStatusNone && objectInfo.Status != datastore_constants.DataStatusPending && objectInfo.Status != datastore_constants.DataStatusRejected {
			batchError = nex.NewError(nex.ResultCodes.DataStore.NotFound, fmt.Sprintf("Object %d has an unknown status", dataID))
			pResults = append(pResults, types.NewQResultError(batchError.ResultCode))
			continue
		}

		errCode := manager.VerifyObjectUpdatePermission(connection.PID(), objectInfo.MetaInfo(), objectInfo.UpdatePassword, 0, ownerFriendPIDs[uint64(objectInfo.OwnerID)])
		if errCode != nil {
			batchError = nex.NewError(errCode.ResultCode, fmt.Sprintf("Object %d: %s", dataID, errCode.Message))
			pResults = append(pResults, types.NewQResultError(batchError.ResultCode))
			continue
		}

		// * Unlike most methods, not even the owner can interact with objects in this case
		if objectInfo.Status != datastore_constants.DataStatusNone {
			if objectInfo.OwnerID == connection.PID() {
				batchError = nex.NewError(nex.ResultCodes.DataStore.NotFound, fmt.Sprintf("Object %d is under review", dataID))
				pResults = append(pResults, types.NewQResultError(batchError.ResultCode))
			} else {
				batchError = nex.NewError(nex.ResultCodes.DataStore.UnderReviewing, fmt.Sprintf("Object %d is under review", dataID))
				pResults = append(pResults, types.NewQResultError(batchError.ResultCode))
			}

			continue
		}

		resetDataIDs = append(resetDataIDs, dataID)
		pResults = append(pResults, types.NewQResultSuccess(nex.ResultCodes.DataStore.Unknown))
	}

	if bool(transactional) && batchError != nil {
		return nil, batchError
	}

	errCode = database.DeleteObjectRatingsByDataIDs(transaction, resetDataIDs)
	if errCode != nil {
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
	rmcResponse.MethodID = datastore.MethodResetRatings
	rmcResponse.CallID = callID

	return rmcResponse, nil
}
