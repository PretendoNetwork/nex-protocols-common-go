package datastore

import (
	"context"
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

func (commonProtocol *CommonProtocol) rateObjectWithPosting(err error, packet nex.PacketInterface, callID uint32, target datastore_types.DataStoreRatingTarget, rateParam datastore_types.DataStoreRateObjectParam, postParam datastore_types.DataStorePreparePostParam, fetchRatings types.Bool) (*nex.RMCMessage, *nex.Error) {
	if err != nil {
		common_globals.Logger.Error(err.Error())
		return nil, nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
	}

	manager := commonProtocol.manager
	connection := packet.Sender()
	endpoint := connection.Endpoint()

	if target.DataID == types.UInt64(datastore_constants.InvalidDataID) {
		return nil, nex.NewError(nex.ResultCodes.DataStore.NotFound, "Tried to rate object using INVALID_DATAID")
	}

	if target.Slot >= types.UInt8(datastore_constants.NumRatingSlot) {
		return nil, nex.NewError(nex.ResultCodes.DataStore.InvalidArgument, "Invalid rating slot")
	}

	transaction, err := manager.BeginTransaction()
	if err != nil {
		// TODO - Send more specific errors?
		return nil, nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
	}

	// * Does nothing once the transaction has been committed successfully
	defer transaction.Rollback(context.Background())

	targets := types.List[datastore_types.DataStoreRatingTarget]{target}

	// * Lock the slot until the end to prevent multiple ratings from the same user
	// * in a short timeframe getting past the rating locks
	errCode := database.LockRatingSlotsByDataStoreRatingTargets(transaction, targets)
	if errCode != nil {
		return nil, errCode
	}

	objectInfos, errCode := database.GetDataStoreObjectsAllInfoLatest(transaction, types.List[types.UInt64]{target.DataID})
	if errCode != nil {
		return nil, errCode
	}

	objectInfo, ok := objectInfos[target.DataID]
	if !ok {
		return nil, nex.NewError(nex.ResultCodes.DataStore.NotFound, "Object not found")
	}

	if !objectInfo.Uploaded || !objectInfo.ExpireTime.Standard().After(time.Now().UTC()) {
		return nil, nex.NewError(nex.ResultCodes.DataStore.NotFound, "Object not uploaded or expired")
	}

	if objectInfo.Status != datastore_constants.DataStatusNone && objectInfo.Status != datastore_constants.DataStatusPending && objectInfo.Status != datastore_constants.DataStatusRejected {
		return nil, nex.NewError(nex.ResultCodes.DataStore.NotFound, "Object has an unknown status")
	}

	var ownerFriendPIDs []uint64
	if manager.GetUserFriendPIDsMulti != nil && objectInfo.OwnerID != connection.PID() && (objectInfo.Permission.Permission == datastore_constants.PermissionFriend || objectInfo.Permission.Permission == datastore_constants.PermissionSpecifiedFriend) {
		ownerFriendPIDs = manager.GetUserFriendPIDsMulti([]uint64{uint64(objectInfo.OwnerID)})[uint64(objectInfo.OwnerID)]
	}

	errCode = manager.VerifyObjectAccessPermission(connection.PID(), objectInfo.MetaInfo(), objectInfo.AccessPassword, rateParam.AccessPassword, ownerFriendPIDs)
	if errCode != nil {
		return nil, errCode
	}

	// * The owner of an object can always view their objects, but normal users cannot
	if objectInfo.Status != datastore_constants.DataStatusNone && objectInfo.OwnerID != connection.PID() {
		return nil, nex.NewError(nex.ResultCodes.DataStore.UnderReviewing, "Object is under review")
	}

	ratingIndex := slices.IndexFunc(objectInfo.RatingSettings, func(ratingSettings datastore_types.DataStoreRatingInitParamWithSlot) bool {
		return types.UInt8(ratingSettings.Slot) == target.Slot
	})

	// * A slot which was never initialized is set up from the post param first
	initializedDataIDs := types.NewList[types.UInt64]()
	initializedSlots := types.NewList[datastore_types.DataStoreRatingInitParamWithSlot]()

	if ratingIndex == -1 {
		ratingInitParamIndex := slices.IndexFunc(postParam.RatingInitParams, func(ratingInitParam datastore_types.DataStoreRatingInitParamWithSlot) bool {
			return int(ratingInitParam.Slot) == int(target.Slot)
		})

		if ratingInitParamIndex != -1 {
			ratingInitParam := postParam.RatingInitParams[ratingInitParamIndex]

			errCode := database.ValidateRatingInitParam(ratingInitParam)
			if errCode != nil {
				return nil, errCode
			}

			rating := datastore_types.NewDataStoreRatingInfoWithSlot()
			rating.Slot = ratingInitParam.Slot
			rating.Rating.TotalValue = ratingInitParam.Param.InitialValue
			rating.Rating.InitialValue = ratingInitParam.Param.InitialValue

			objectInfo.Ratings = append(objectInfo.Ratings, rating)
			objectInfo.RatingSettings = append(objectInfo.RatingSettings, ratingInitParam)

			initializedDataIDs = append(initializedDataIDs, target.DataID)
			initializedSlots = append(initializedSlots, ratingInitParam)

			ratingIndex = len(objectInfo.RatingSettings) - 1
		}
	}

	if ratingIndex == -1 {
		return nil, nex.NewError(nex.ResultCodes.DataStore.InvalidArgument, "Rating slot not found")
	}

	ratingSettings := objectInfo.RatingSettings[ratingIndex].Param
	rating := objectInfo.Ratings[ratingIndex].Rating

	// * The unknown flags 0x01, 0x02 and 0x20 make the slot impossible to rate.
	// * 0x01 crashes on official servers, while 0x02 and 0x20 are just refused
	// TODO - Move these unknown flags to nex-protocols-go

	if ratingSettings.Flag.HasFlag(0x01) {
		return nil, nex.NewError(nex.ResultCodes.PythonCore.Exception, "Rating slot uses flag 0x01")
	}

	if ratingSettings.Flag.HasFlag(0x02) || ratingSettings.Flag.HasFlag(0x20) {
		return nil, nex.NewError(nex.ResultCodes.DataStore.InvalidArgument, "Rating slot uses flag 0x02 or 0x20")
	}

	modifiable := ratingSettings.Flag.HasFlag(datastore_constants.RatingFlagModifiable)
	roundMinus := ratingSettings.Flag.HasFlag(datastore_constants.RatingFlagRoundMinus)
	disableSelfRating := ratingSettings.Flag.HasFlag(datastore_constants.RatingFlagDisableSelfRating)

	useMinimum := ratingSettings.InternalFlag.HasFlag(datastore_constants.RatingInternalFlagUseRangeMin)
	useMaximum := ratingSettings.InternalFlag.HasFlag(datastore_constants.RatingInternalFlagUseRangeMax)

	value := rateParam.RatingValue

	if useMinimum && value < ratingSettings.RangeMin {
		return nil, nex.NewError(nex.ResultCodes.DataStore.InvalidArgument, "Rating value is below the slot minimum")
	}

	if useMaximum && value > ratingSettings.RangeMax {
		return nil, nex.NewError(nex.ResultCodes.DataStore.InvalidArgument, "Rating value is above the slot maximum")
	}

	if disableSelfRating && objectInfo.OwnerID == connection.PID() {
		return nil, nex.NewError(nex.ResultCodes.DataStore.OperationNotAllowed, "Tried to rate own object on a slot with self rating disabled")
	}

	ratingLogs, errCode := database.GetUserRatingLogsByDataStoreRatingTargets(transaction, targets, connection.PID())
	if errCode != nil {
		return nil, errCode
	}

	ratingLog := ratingLogs[target.DataID][target.Slot]
	if ratingSettings.LockType != datastore_constants.RatingLockNone && !ratingLog.LockExpirationTime.IsNever() && time.Now().UTC().Before(ratingLog.LockExpirationTime.Standard()) {
		return nil, nex.NewError(nex.ResultCodes.DataStore.OperationNotAllowed, "Rating slot is locked for the caller")
	}

	replacesRating := modifiable && bool(ratingLog.IsRated)
	change := int64(value)
	if replacesRating {
		// * This is what the real server does, and yes it leads to weird results with negative rating values
		change -= int64(ratingLog.RatingValue)
	}

	// * Going past an SInt64 throws an exception official servers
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

	errCode = database.InsertObjectRatingSlotsByDataIDs(transaction, initializedDataIDs, initializedSlots)
	if errCode != nil {
		return nil, errCode
	}

	errCode = database.RateObjectSlotsByDataStoreRatingTargets(transaction, connection.PID(), targets, types.List[datastore_types.DataStoreRatingInfo]{rating}, types.List[datastore_types.DataStoreRatingLog]{ratingLog})
	if errCode != nil {
		return nil, errCode
	}

	if err := transaction.Commit(context.Background()); err != nil {
		// TODO - Send more specific errors?
		return nil, nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
	}

	// TODO - Create a log here manually, or continue to manually create logs at runtime?

	var pRating datastore_types.DataStoreRatingInfo

	if fetchRatings {
		pRating = rating
	}

	rmcResponseStream := nex.NewByteStreamOut(endpoint.LibraryVersions(), endpoint.ByteStreamSettings())

	pRating.WriteTo(rmcResponseStream)

	rmcResponseBody := rmcResponseStream.Bytes()

	rmcResponse := nex.NewRMCSuccess(endpoint, rmcResponseBody)
	rmcResponse.ProtocolID = datastore.ProtocolID
	rmcResponse.MethodID = datastore.MethodRateObjectWithPosting
	rmcResponse.CallID = callID

	return rmcResponse, nil
}
