package datastore

import (
	"context"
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
		return nil, nex.NewError(nex.ResultCodes.DataStore.Unknown, "change_error")
	}

	manager := commonProtocol.manager
	connection := packet.Sender()
	endpoint := connection.Endpoint()

	// * This IS BatchProcessingCapacity, unlike other rating methods
	if len(dataIDs) > datastore_constants.BatchProcessingCapacity {
		return nil, nex.NewError(nex.ResultCodes.DataStore.OverCapacity, "change_error")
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

	for i, dataID := range dataIDs {
		// * Checking the previous object for errors was just a simpler refactor.
		// * The final object error is checked after the loop because lazy
		if bool(transactional) && i > 0 && pResults[i-1].IsError() {
			break
		}

		if dataID == types.UInt64(datastore_constants.InvalidDataID) {
			pResults = append(pResults, types.NewQResultError(nex.ResultCodes.DataStore.NotFound))
			continue
		}

		objectInfo, ok := objectInfos[dataID]
		if !ok {
			pResults = append(pResults, types.NewQResultError(nex.ResultCodes.DataStore.NotFound))
			continue
		}

		if !objectInfo.Uploaded || !objectInfo.ExpireTime.Standard().After(now) {
			pResults = append(pResults, types.NewQResultError(nex.ResultCodes.DataStore.NotFound))
			continue
		}

		if objectInfo.Status != datastore_constants.DataStatusNone && objectInfo.Status != datastore_constants.DataStatusPending && objectInfo.Status != datastore_constants.DataStatusRejected {
			pResults = append(pResults, types.NewQResultError(nex.ResultCodes.DataStore.NotFound))
			continue
		}

		errCode := manager.VerifyObjectUpdatePermission(connection.PID(), objectInfo.MetaInfo(), objectInfo.UpdatePassword, 0, ownerFriendPIDs[uint64(objectInfo.OwnerID)])
		if errCode != nil {
			pResults = append(pResults, types.NewQResult(errCode.ResultCode))
			continue
		}

		// * Unlike most methods, not even the owner can interact with objects in this case
		if objectInfo.Status != datastore_constants.DataStatusNone {
			if objectInfo.OwnerID == connection.PID() {
				pResults = append(pResults, types.NewQResultError(nex.ResultCodes.DataStore.NotFound))
			} else {
				pResults = append(pResults, types.NewQResultError(nex.ResultCodes.DataStore.UnderReviewing))
			}

			continue
		}

		resetDataIDs = append(resetDataIDs, dataID)
		pResults = append(pResults, types.NewQResultSuccess(nex.ResultCodes.DataStore.Unknown))
	}

	// * NOW we check the latest objects error
	if bool(transactional) && len(pResults) != 0 && pResults[len(pResults)-1].IsError() {
		return nil, nex.NewError(uint32(pResults[len(pResults)-1]), "change_error")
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
