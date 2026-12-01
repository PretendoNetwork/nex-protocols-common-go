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

func (commonProtocol *CommonProtocol) resetRating(err error, packet nex.PacketInterface, callID uint32, target datastore_types.DataStoreRatingTarget, updatePassword types.UInt64) (*nex.RMCMessage, *nex.Error) {
	if err != nil {
		common_globals.Logger.Error(err.Error())
		return nil, nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
	}

	manager := commonProtocol.manager
	connection := packet.Sender()
	endpoint := connection.Endpoint()

	if target.DataID == types.UInt64(datastore_constants.InvalidDataID) {
		return nil, nex.NewError(nex.ResultCodes.DataStore.NotFound, "Tried to reset rating using INVALID_DATAID")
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

	metaInfo, objectUpdatePassword, errCode := database.GetUpdateObjectInfoByDataID(transaction, target.DataID)
	if errCode != nil {
		return nil, errCode
	}

	var ownerFriendPIDs []uint64
	if manager.GetUserFriendPIDsMulti != nil && metaInfo.OwnerID != connection.PID() && (metaInfo.DelPermission.Permission == datastore_constants.PermissionFriend || metaInfo.DelPermission.Permission == datastore_constants.PermissionSpecifiedFriend) {
		ownerFriendPIDs = manager.GetUserFriendPIDsMulti([]uint64{uint64(metaInfo.OwnerID)})[uint64(metaInfo.OwnerID)]
	}

	errCode = manager.VerifyObjectUpdatePermission(connection.PID(), metaInfo, objectUpdatePassword, updatePassword, ownerFriendPIDs)
	if errCode != nil {
		return nil, errCode
	}

	// * The owner of an object can always view their objects, but normal users cannot
	if metaInfo.Status != datastore_constants.DataStatusNone && metaInfo.OwnerID != connection.PID() {
		return nil, nex.NewError(nex.ResultCodes.DataStore.UnderReviewing, "Object is under review")
	}

	errCode = database.DeleteObjectRatingsBySlot(transaction, target.DataID, target.Slot)
	if errCode != nil {
		return nil, errCode
	}

	if err := transaction.Commit(context.Background()); err != nil {
		// TODO - Send more specific errors?
		return nil, nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
	}

	rmcResponse := nex.NewRMCSuccess(endpoint, nil)
	rmcResponse.ProtocolID = datastore.ProtocolID
	rmcResponse.MethodID = datastore.MethodResetRating
	rmcResponse.CallID = callID

	return rmcResponse, nil
}
