package datastore

import (
	nex "github.com/PretendoNetwork/nex-go/v2"
	"github.com/PretendoNetwork/nex-go/v2/types"
	"github.com/PretendoNetwork/nex-protocols-common-go/v2/datastore/database"
	common_globals "github.com/PretendoNetwork/nex-protocols-common-go/v2/globals"
	datastore "github.com/PretendoNetwork/nex-protocols-go/v2/datastore"
	datastore_constants "github.com/PretendoNetwork/nex-protocols-go/v2/datastore/constants"
	datastore_types "github.com/PretendoNetwork/nex-protocols-go/v2/datastore/types"
)

func (commonProtocol *CommonProtocol) touchObject(err error, packet nex.PacketInterface, callID uint32, param datastore_types.DataStoreTouchObjectParam) (*nex.RMCMessage, *nex.Error) {
	if err != nil {
		common_globals.Logger.Error(err.Error())
		return nil, nex.NewError(nex.ResultCodes.DataStore.Unknown, "change_error")
	}

	manager := commonProtocol.manager

	if manager.S3 == nil {
		return nil, nex.NewError(nex.ResultCodes.DataStore.Unknown, "S3 config not set")
	}

	connection := packet.Sender()
	endpoint := connection.Endpoint()

	// * All this does is simulate PrepareGetObject/V1.
	// * Likely used by objects which do not use the
	// * file server so they can increase their expiration
	// * and reference data, since  PrepareGetObject/V1
	// * does not work for objects not in the file server
	// TODO - Add rollback for when error occurs

	if param.DataID == types.UInt64(datastore_constants.InvalidDataID) {
		return nil, nex.NewError(nex.ResultCodes.DataStore.NotFound, "change_error")
	}

	metaInfo, accessPassword, errCode := database.GetAccessObjectInfoByDataID(manager.Database, param.DataID)
	if errCode != nil {
		return nil, errCode
	}

	var ownerFriendPIDs []uint64
	if manager.GetUserFriendPIDsMulti != nil && metaInfo.OwnerID != connection.PID() && (metaInfo.Permission.Permission == datastore_constants.PermissionFriend || metaInfo.Permission.Permission == datastore_constants.PermissionSpecifiedFriend) {
		ownerFriendPIDs = manager.GetUserFriendPIDsMulti([]uint64{uint64(metaInfo.OwnerID)})[uint64(metaInfo.OwnerID)]
	}

	errCode = manager.VerifyObjectAccessPermission(connection.PID(), metaInfo, accessPassword, param.AccessPassword, ownerFriendPIDs)
	if errCode != nil {
		return nil, errCode
	}

	// * The owner of an object can always view their objects, but normal users cannot
	if metaInfo.Status != datastore_constants.DataStatusNone && metaInfo.OwnerID != connection.PID() {
		return nil, nex.NewError(nex.ResultCodes.DataStore.UnderReviewing, "change_error")
	}

	errCode = database.UpdateObjectLock(manager.Database, metaInfo.DataID, param.LockID)
	if errCode != nil {
		return nil, errCode
	}

	errCode = database.UpdateObjectReferenceData(manager.Database, metaInfo.DataID)
	if errCode != nil {
		return nil, errCode
	}

	rmcResponse := nex.NewRMCSuccess(endpoint, nil)
	rmcResponse.ProtocolID = datastore.ProtocolID
	rmcResponse.MethodID = datastore.MethodTouchObject
	rmcResponse.CallID = callID

	return rmcResponse, nil
}
