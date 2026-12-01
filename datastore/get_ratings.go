package datastore

import (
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

func (commonProtocol *CommonProtocol) getRatings(err error, packet nex.PacketInterface, callID uint32, dataIDs types.List[types.UInt64], accessPassword types.UInt64) (*nex.RMCMessage, *nex.Error) {
	if err != nil {
		common_globals.Logger.Error(err.Error())
		return nil, nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
	}

	manager := commonProtocol.manager
	connection := packet.Sender()
	endpoint := connection.Endpoint()

	// * Does not seem to be a constant in DataStore, so just inline it for now?
	if len(dataIDs) > 512 {
		return nil, nex.NewError(nex.ResultCodes.DataStore.OverCapacity, "Tried to get more than 512 objects ratings")
	}

	// * Unlike GetRating, INVALID_DATAID anywhere in the input kills the whole request
	if slices.Contains(dataIDs, types.UInt64(datastore_constants.InvalidDataID)) {
		return nil, nex.NewError(nex.ResultCodes.DataStore.InvalidArgument, "Tried to get ratings using INVALID_DATAID")
	}

	objectInfos, errCode := database.GetDataStoreObjectsAllInfoLatest(manager.Database, dataIDs)
	if errCode != nil {
		return nil, errCode
	}

	ownerPIDs := make([]uint64, 0, len(objectInfos))
	for _, objectInfo := range objectInfos {
		if objectInfo.Permission.Permission == datastore_constants.PermissionFriend || objectInfo.Permission.Permission == datastore_constants.PermissionSpecifiedFriend {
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
	pRatings := types.NewList[types.List[datastore_types.DataStoreRatingInfoWithSlot]]()
	pResults := types.NewList[types.QResult]()
	invalidRatingInfoWithSlot := types.NewList[datastore_types.DataStoreRatingInfoWithSlot]() // * Quick hack to get a zeroed struct

	for _, dataID := range dataIDs {
		objectInfo, ok := objectInfos[dataID]
		if !ok {
			pRatings = append(pRatings, invalidRatingInfoWithSlot)
			pResults = append(pResults, types.NewQResultError(nex.ResultCodes.DataStore.NotFound))
			continue
		}

		if !objectInfo.Uploaded || !objectInfo.ExpireTime.Standard().After(now) {
			pRatings = append(pRatings, invalidRatingInfoWithSlot)
			pResults = append(pResults, types.NewQResultError(nex.ResultCodes.DataStore.NotFound))
			continue
		}

		if objectInfo.Status != datastore_constants.DataStatusNone && objectInfo.Status != datastore_constants.DataStatusPending && objectInfo.Status != datastore_constants.DataStatusRejected {
			pRatings = append(pRatings, invalidRatingInfoWithSlot)
			pResults = append(pResults, types.NewQResultError(nex.ResultCodes.DataStore.NotFound))
			continue
		}

		errCode := manager.VerifyObjectAccessPermission(connection.PID(), objectInfo.MetaInfo(), objectInfo.AccessPassword, accessPassword, ownerFriendPIDs[uint64(objectInfo.OwnerID)])
		if errCode != nil {
			pRatings = append(pRatings, invalidRatingInfoWithSlot)
			pResults = append(pResults, types.NewQResult(errCode.ResultCode))
			continue
		}

		// * The owner of an object can always view their objects, but normal users cannot
		if objectInfo.Status != datastore_constants.DataStatusNone && objectInfo.OwnerID != connection.PID() {
			pRatings = append(pRatings, invalidRatingInfoWithSlot)
			pResults = append(pResults, types.NewQResultError(nex.ResultCodes.DataStore.UnderReviewing))
			continue
		}

		pRatings = append(pRatings, objectInfo.Ratings)
		pResults = append(pResults, types.NewQResultSuccess(nex.ResultCodes.DataStore.Unknown))
	}

	rmcResponseStream := nex.NewByteStreamOut(endpoint.LibraryVersions(), endpoint.ByteStreamSettings())

	pRatings.WriteTo(rmcResponseStream)
	pResults.WriteTo(rmcResponseStream)

	rmcResponseBody := rmcResponseStream.Bytes()

	rmcResponse := nex.NewRMCSuccess(endpoint, rmcResponseBody)
	rmcResponse.ProtocolID = datastore.ProtocolID
	rmcResponse.MethodID = datastore.MethodGetRatings
	rmcResponse.CallID = callID

	return rmcResponse, nil
}
