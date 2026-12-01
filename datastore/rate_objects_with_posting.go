package datastore

import (
	"context"
	"fmt"
	"math"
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

func (commonProtocol *CommonProtocol) rateObjectsWithPosting(err error, packet nex.PacketInterface, callID uint32, targets types.List[datastore_types.DataStoreRatingTarget], rateParams types.List[datastore_types.DataStoreRateObjectParam], postParams types.List[datastore_types.DataStorePreparePostParam], transactional types.Bool, fetchRatings types.Bool) (*nex.RMCMessage, *nex.Error) {
	if err != nil {
		common_globals.Logger.Error(err.Error())
		return nil, nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
	}

	manager := commonProtocol.manager
	connection := packet.Sender()
	endpoint := connection.Endpoint()

	// * Reusing this constant. Name doesn't make sense but it's the same value so w/e
	if len(targets) > datastore_constants.BatchProcessingCapacityPostObject {
		return nil, nex.NewError(nex.ResultCodes.DataStore.OverCapacity, "Tried to rate more than BATCH_PROCESSING_CAPACITY_POST_OBJECT objects")
	}

	if len(rateParams) > datastore_constants.BatchProcessingCapacityPostObject {
		return nil, nex.NewError(nex.ResultCodes.DataStore.OverCapacity, "Tried to rate with more than BATCH_PROCESSING_CAPACITY_POST_OBJECT rate params")
	}

	if len(postParams) > datastore_constants.BatchProcessingCapacityPostObject {
		return nil, nex.NewError(nex.ResultCodes.DataStore.OverCapacity, "Tried to rate with more than BATCH_PROCESSING_CAPACITY_POST_OBJECT post params")
	}

	// * Sending 1 param is supported, all targets will get the same value applied to them.
	// * Otherwise, params and targets need to have the same number of elements
	if len(rateParams) != 1 && len(rateParams) != len(targets) {
		return nil, nex.NewError(nex.ResultCodes.DataStore.InvalidArgument, "Tried to rate with a rate param count which is not 1 or the target count")
	}

	if len(postParams) != 1 && len(postParams) != len(targets) {
		return nil, nex.NewError(nex.ResultCodes.DataStore.InvalidArgument, "Tried to rate with a post param count which is not 1 or the target count")
	}

	transaction, err := manager.BeginTransaction()
	if err != nil {
		// TODO - Send more specific errors?
		return nil, nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
	}

	// * Does nothing once the transaction has been committed successfully
	defer transaction.Rollback(context.Background())

	// * Lock the slots until the end to prevent multiple ratings from the same user
	// * in a short timeframe getting past the rating locks
	errCode := database.LockRatingSlotsByDataStoreRatingTargets(transaction, targets)
	if errCode != nil {
		return nil, errCode
	}

	dataIDs := types.NewList[types.UInt64]()
	for _, target := range targets {
		dataIDs = append(dataIDs, target.DataID)
	}

	objectInfos, errCode := database.GetDataStoreObjectsAllInfoLatest(transaction, dataIDs)
	if errCode != nil {
		return nil, errCode
	}

	ratingLogs, errCode := database.GetUserRatingLogsByDataStoreRatingTargets(transaction, targets, connection.PID())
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

	// * Simulate the ratings in memory first before committing to save
	// * on queries
	now := time.Now().UTC()
	initializedDataIDs := types.NewList[types.UInt64]()
	initializedSlots := types.NewList[datastore_types.DataStoreRatingInitParamWithSlot]()
	ratedTargets := types.NewList[datastore_types.DataStoreRatingTarget]()
	ratedInfos := types.NewList[datastore_types.DataStoreRatingInfo]()
	ratedLogs := types.NewList[datastore_types.DataStoreRatingLog]()
	pRatings := types.NewList[datastore_types.DataStoreRatingInfo]()
	pResults := types.NewList[types.QResult]()
	invalidRatingInfo := datastore_types.NewDataStoreRatingInfo() // * Quick hack to get a zeroed struct

	var batchError *nex.Error

	for i, target := range targets {
		if bool(transactional) && batchError != nil {
			break
		}

		var rateParam datastore_types.DataStoreRateObjectParam
		if len(rateParams) == 1 {
			rateParam = rateParams[0]
		} else {
			rateParam = rateParams[i]
		}

		var postParam datastore_types.DataStorePreparePostParam
		if len(postParams) == 1 {
			postParam = postParams[0]
		} else {
			postParam = postParams[i]
		}

		if target.DataID == types.UInt64(datastore_constants.InvalidDataID) {
			pRatings = append(pRatings, invalidRatingInfo)
			batchError = nex.NewError(nex.ResultCodes.DataStore.NotFound, "Tried to rate object using INVALID_DATAID")
			pResults = append(pResults, types.NewQResultError(batchError.ResultCode))
			continue
		}

		if target.Slot >= types.UInt8(datastore_constants.NumRatingSlot) {
			pRatings = append(pRatings, invalidRatingInfo)
			batchError = nex.NewError(nex.ResultCodes.DataStore.InvalidArgument, fmt.Sprintf("Tried to rate object %d with invalid rating slot %d", target.DataID, target.Slot))
			pResults = append(pResults, types.NewQResultError(batchError.ResultCode))
			continue
		}

		objectInfo, ok := objectInfos[target.DataID]
		if !ok {
			pRatings = append(pRatings, invalidRatingInfo)
			batchError = nex.NewError(nex.ResultCodes.DataStore.NotFound, fmt.Sprintf("Object %d not found", target.DataID))
			pResults = append(pResults, types.NewQResultError(batchError.ResultCode))
			continue
		}

		if !objectInfo.Uploaded || !objectInfo.ExpireTime.Standard().After(now) {
			pRatings = append(pRatings, invalidRatingInfo)
			batchError = nex.NewError(nex.ResultCodes.DataStore.NotFound, fmt.Sprintf("Object %d not uploaded or expired", target.DataID))
			pResults = append(pResults, types.NewQResultError(batchError.ResultCode))
			continue
		}

		if objectInfo.Status != datastore_constants.DataStatusNone && objectInfo.Status != datastore_constants.DataStatusPending && objectInfo.Status != datastore_constants.DataStatusRejected {
			pRatings = append(pRatings, invalidRatingInfo)
			batchError = nex.NewError(nex.ResultCodes.DataStore.NotFound, fmt.Sprintf("Object %d has an unknown status", target.DataID))
			pResults = append(pResults, types.NewQResultError(batchError.ResultCode))
			continue
		}

		errCode := manager.VerifyObjectAccessPermission(connection.PID(), objectInfo.MetaInfo(), objectInfo.AccessPassword, rateParam.AccessPassword, ownerFriendPIDs[uint64(objectInfo.OwnerID)])
		if errCode != nil {
			pRatings = append(pRatings, invalidRatingInfo)
			batchError = nex.NewError(errCode.ResultCode, fmt.Sprintf("Object %d: %s", target.DataID, errCode.Message))
			pResults = append(pResults, types.NewQResultError(batchError.ResultCode))
			continue
		}

		// * The owner of an object can always view their objects, but normal users cannot
		if objectInfo.Status != datastore_constants.DataStatusNone && objectInfo.OwnerID != connection.PID() {
			pRatings = append(pRatings, invalidRatingInfo)
			batchError = nex.NewError(nex.ResultCodes.DataStore.UnderReviewing, fmt.Sprintf("Object %d is under review", target.DataID))
			pResults = append(pResults, types.NewQResultError(batchError.ResultCode))
			continue
		}

		ratingIndex := slices.IndexFunc(objectInfo.RatingSettings, func(ratingSettings datastore_types.DataStoreRatingInitParamWithSlot) bool {
			return types.UInt8(ratingSettings.Slot) == target.Slot
		})

		// * A slot which wasnt setup at object creation is setup here first
		if ratingIndex == -1 {
			ratingInitParamIndex := slices.IndexFunc(postParam.RatingInitParams, func(ratingInitParam datastore_types.DataStoreRatingInitParamWithSlot) bool {
				return int(ratingInitParam.Slot) == int(target.Slot)
			})

			if ratingInitParamIndex != -1 {
				ratingInitParam := postParam.RatingInitParams[ratingInitParamIndex]

				errCode := database.ValidateRatingInitParam(ratingInitParam)
				if errCode != nil {
					pRatings = append(pRatings, invalidRatingInfo)
					batchError = nex.NewError(errCode.ResultCode, fmt.Sprintf("Object %d rating slot %d: %s", target.DataID, target.Slot, errCode.Message))
					pResults = append(pResults, types.NewQResultError(batchError.ResultCode))
					continue
				}

				rating := datastore_types.NewDataStoreRatingInfoWithSlot()
				rating.Slot = ratingInitParam.Slot
				rating.Rating.TotalValue = ratingInitParam.Param.InitialValue
				rating.Rating.InitialValue = ratingInitParam.Param.InitialValue

				objectInfo.Ratings = append(objectInfo.Ratings, rating)
				objectInfo.RatingSettings = append(objectInfo.RatingSettings, ratingInitParam)
				objectInfos[target.DataID] = objectInfo

				initializedDataIDs = append(initializedDataIDs, target.DataID)
				initializedSlots = append(initializedSlots, ratingInitParam)

				ratingIndex = len(objectInfo.RatingSettings) - 1
			}
		}

		if ratingIndex == -1 {
			pRatings = append(pRatings, invalidRatingInfo)
			batchError = nex.NewError(nex.ResultCodes.DataStore.InvalidArgument, fmt.Sprintf("Object %d has no rating slot %d", target.DataID, target.Slot))
			pResults = append(pResults, types.NewQResultError(batchError.ResultCode))
			continue
		}

		ratingSettings := objectInfo.RatingSettings[ratingIndex].Param
		rating := objectInfo.Ratings[ratingIndex].Rating

		// * The unknown flags 0x01, 0x02 and 0x20 make the slot impossible to rate.
		// * 0x01 crashes on official servers, failing the whole request, while 0x02
		// * and 0x20 are just refused
		// TODO - Move these unknown flags to nex-protocols-go

		if ratingSettings.Flag.HasFlag(0x01) {
			return nil, nex.NewError(nex.ResultCodes.PythonCore.Exception, "Rating slot uses flag 0x01")
		}

		if ratingSettings.Flag.HasFlag(0x02) || ratingSettings.Flag.HasFlag(0x20) {
			pRatings = append(pRatings, invalidRatingInfo)
			batchError = nex.NewError(nex.ResultCodes.DataStore.InvalidArgument, fmt.Sprintf("Object %d rating slot %d uses flag 0x02 or 0x20", target.DataID, target.Slot))
			pResults = append(pResults, types.NewQResultError(batchError.ResultCode))
			continue
		}

		modifiable := ratingSettings.Flag.HasFlag(datastore_constants.RatingFlagModifiable)
		roundMinus := ratingSettings.Flag.HasFlag(datastore_constants.RatingFlagRoundMinus)
		disableSelfRating := ratingSettings.Flag.HasFlag(datastore_constants.RatingFlagDisableSelfRating)

		useMinimum := ratingSettings.InternalFlag.HasFlag(datastore_constants.RatingInternalFlagUseRangeMin)
		useMaximum := ratingSettings.InternalFlag.HasFlag(datastore_constants.RatingInternalFlagUseRangeMax)

		value := rateParam.RatingValue

		if useMinimum && value < ratingSettings.RangeMin {
			pRatings = append(pRatings, invalidRatingInfo)
			batchError = nex.NewError(nex.ResultCodes.DataStore.InvalidArgument, fmt.Sprintf("Rating value %d is below the minimum of object %d rating slot %d", value, target.DataID, target.Slot))
			pResults = append(pResults, types.NewQResultError(batchError.ResultCode))
			continue
		}

		if useMaximum && value > ratingSettings.RangeMax {
			pRatings = append(pRatings, invalidRatingInfo)
			batchError = nex.NewError(nex.ResultCodes.DataStore.InvalidArgument, fmt.Sprintf("Rating value %d is above the maximum of object %d rating slot %d", value, target.DataID, target.Slot))
			pResults = append(pResults, types.NewQResultError(batchError.ResultCode))
			continue
		}

		if disableSelfRating && objectInfo.OwnerID == connection.PID() {
			pRatings = append(pRatings, invalidRatingInfo)
			batchError = nex.NewError(nex.ResultCodes.DataStore.OperationNotAllowed, fmt.Sprintf("Tried to rate own object %d on rating slot %d with self rating disabled", target.DataID, target.Slot))
			pResults = append(pResults, types.NewQResultError(batchError.ResultCode))
			continue
		}

		ratingLog := ratingLogs[target.DataID][target.Slot]
		if ratingSettings.LockType != datastore_constants.RatingLockNone && !ratingLog.LockExpirationTime.IsNever() && time.Now().UTC().Before(ratingLog.LockExpirationTime.Standard()) {
			pRatings = append(pRatings, invalidRatingInfo)
			batchError = nex.NewError(nex.ResultCodes.DataStore.OperationNotAllowed, fmt.Sprintf("Object %d rating slot %d is locked for the caller", target.DataID, target.Slot))
			pResults = append(pResults, types.NewQResultError(batchError.ResultCode))
			continue
		}

		replacesRating := modifiable && bool(ratingLog.IsRated)
		change := int64(value)
		if replacesRating {
			// * This is what the real server does, and yes it leads to weird results with negative rating values
			change -= int64(ratingLog.RatingValue)
		}

		// * Going past an SInt64 throws an exception official servers and fails the whole request
		overflows := change > 0 && int64(rating.TotalValue) > math.MaxInt64-change
		underflows := change < 0 && int64(rating.TotalValue) < math.MinInt64-change
		if overflows || (underflows && !roundMinus) {
			return nil, nex.NewError(nex.ResultCodes.PythonCore.Exception, "Rating value would overflow past max int64")
		}

		if underflows {
			rating.TotalValue = 0
		} else {
			rating.TotalValue += types.Int64(change)
		}

		if roundMinus && rating.TotalValue < 0 {
			rating.TotalValue = 0
		}

		if !replacesRating {
			// TODO - This is a guess, need to verify if correct
			if rating.Count == math.MaxUint32 {
				return nil, nex.NewError(nex.ResultCodes.PythonCore.Exception, "Rating count would overflow past max uint32")
			}

			rating.Count++
		}

		ratingLog.IsRated = true
		ratingLog.RatingValue = value

		if ratingSettings.LockType != datastore_constants.RatingLockNone {
			ratingLog.LockExpirationTime.FromTimestamp(manager.CalculateRatingExpirationTime(ratingSettings))
		}

		objectInfo.Ratings[ratingIndex].Rating = rating
		objectInfos[target.DataID] = objectInfo
		ratingLogs[target.DataID][target.Slot] = ratingLog

		ratedTargets = append(ratedTargets, target)
		ratedInfos = append(ratedInfos, rating)
		ratedLogs = append(ratedLogs, ratingLog)

		pRatings = append(pRatings, rating)
		pResults = append(pResults, types.NewQResultSuccess(nex.ResultCodes.DataStore.Unknown))

		// TODO - Create a log here manually, or continue to manually create logs at runtime?
	}

	// * NOW we check the latest targets error
	if bool(transactional) && batchError != nil {
		return nil, batchError
	}

	errCode = database.InsertObjectRatingSlotsByDataIDs(transaction, initializedDataIDs, initializedSlots)
	if errCode != nil {
		return nil, errCode
	}

	errCode = database.RateObjectSlotsByDataStoreRatingTargets(transaction, connection.PID(), ratedTargets, ratedInfos, ratedLogs)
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

	if !fetchRatings {
		// * Ratings list is empty when not requested
		pRatings = types.NewList[datastore_types.DataStoreRatingInfo]()
	}

	rmcResponseStream := nex.NewByteStreamOut(endpoint.LibraryVersions(), endpoint.ByteStreamSettings())

	pRatings.WriteTo(rmcResponseStream)
	pResults.WriteTo(rmcResponseStream)

	rmcResponseBody := rmcResponseStream.Bytes()

	rmcResponse := nex.NewRMCSuccess(endpoint, rmcResponseBody)
	rmcResponse.ProtocolID = datastore.ProtocolID
	rmcResponse.MethodID = datastore.MethodRateObjectsWithPosting
	rmcResponse.CallID = callID

	return rmcResponse, nil
}
