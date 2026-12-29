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

func (commonProtocol *CommonProtocol) getRatingWithLog(err error, packet nex.PacketInterface, callID uint32, target datastore_types.DataStoreRatingTarget, accessPassword types.UInt64) (*nex.RMCMessage, *nex.Error) {
	if err != nil {
		common_globals.Logger.Error(err.Error())
		return nil, nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
	}

	manager := commonProtocol.manager
	connection := packet.Sender()
	endpoint := connection.Endpoint()

	if target.DataID == types.UInt64(datastore_constants.InvalidDataID) {
		return nil, nex.NewError(nex.ResultCodes.DataStore.NotFound, "Tried to get rating using INVALID_DATAID")
	}

	if target.Slot >= types.UInt8(datastore_constants.NumRatingSlot) {
		return nil, nex.NewError(nex.ResultCodes.DataStore.InvalidArgument, "Invalid rating slot")
	}

	objectInfos, errCode := database.GetDataStoreObjectsAllInfoLatest(manager.Database, types.List[types.UInt64]{target.DataID})
	if errCode != nil {
		return nil, errCode
	}

	objectInfo, ok := objectInfos[target.DataID]
	if !ok || !objectInfo.Uploaded || !objectInfo.ExpireTime.Standard().After(time.Now().UTC()) {
		return nil, nex.NewError(nex.ResultCodes.DataStore.NotFound, "Object not found, not uploaded, or expired")
	}

	if objectInfo.Status != datastore_constants.DataStatusNone && objectInfo.Status != datastore_constants.DataStatusPending && objectInfo.Status != datastore_constants.DataStatusRejected {
		return nil, nex.NewError(nex.ResultCodes.DataStore.NotFound, "Object has an unknown status")
	}

	var ownerFriendPIDs []uint64
	if manager.GetUserFriendPIDsMulti != nil && objectInfo.OwnerID != connection.PID() && (objectInfo.Permission.Permission == datastore_constants.PermissionFriend || objectInfo.Permission.Permission == datastore_constants.PermissionSpecifiedFriend) {
		ownerFriendPIDs = manager.GetUserFriendPIDsMulti([]uint64{uint64(objectInfo.OwnerID)})[uint64(objectInfo.OwnerID)]
	}

	errCode = manager.VerifyObjectAccessPermission(connection.PID(), objectInfo.MetaInfo(), objectInfo.AccessPassword, accessPassword, ownerFriendPIDs)
	if errCode != nil {
		return nil, errCode
	}

	// * The owner of an object can always view their objects, but normal users cannot
	if objectInfo.Status != datastore_constants.DataStatusNone && objectInfo.OwnerID != connection.PID() {
		return nil, nex.NewError(nex.ResultCodes.DataStore.UnderReviewing, "Object is under review")
	}

	ratingIndex := slices.IndexFunc(objectInfo.Ratings, func(rating datastore_types.DataStoreRatingInfoWithSlot) bool {
		return rating.Slot == types.Int8(target.Slot)
	})

	if ratingIndex == -1 {
		return nil, nex.NewError(nex.ResultCodes.DataStore.InvalidArgument, "Rating slot not found")
	}

	// TODO - Refactor out this hack. We store decoded flags in Postgres, stop manually parsing them again here
	// * A slot only creates a rating log if it is modifiable or uses any lock type.
	// * The unknown flags 0x01 and 0x02 also create logs, but make the slot impossible
	// * to rate
	// TODO - Move these unknown flags to nex-protocols-go
	ratingSettings := objectInfo.RatingSettings[ratingIndex].Param
	flags := ratingSettings.Flag
	if !flags.HasFlag(0x01) && !flags.HasFlag(0x02) && !flags.HasFlag(datastore_constants.RatingFlagModifiable) && ratingSettings.LockType == datastore_constants.RatingLockNone {
		return nil, nex.NewError(nex.ResultCodes.DataStore.OperationNotAllowed, "Rating slot doesn't track rating logs")
	}

	pRatingLog, errCode := database.GetUserRatingLog(manager.Database, target.DataID, target.Slot, connection.PID())
	if errCode != nil {
		return nil, errCode
	}

	rmcResponseStream := nex.NewByteStreamOut(endpoint.LibraryVersions(), endpoint.ByteStreamSettings())

	objectInfo.Ratings[ratingIndex].Rating.WriteTo(rmcResponseStream)
	pRatingLog.WriteTo(rmcResponseStream)

	rmcResponseBody := rmcResponseStream.Bytes()

	rmcResponse := nex.NewRMCSuccess(endpoint, rmcResponseBody)
	rmcResponse.ProtocolID = datastore.ProtocolID
	rmcResponse.MethodID = datastore.MethodGetRatingWithLog
	rmcResponse.CallID = callID

	return rmcResponse, nil
}
