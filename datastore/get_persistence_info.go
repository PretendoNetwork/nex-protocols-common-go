package datastore

import (
	"github.com/PretendoNetwork/nex-go/v2"
	"github.com/PretendoNetwork/nex-go/v2/types"
	"github.com/PretendoNetwork/nex-protocols-common-go/v2/datastore/database"
	common_globals "github.com/PretendoNetwork/nex-protocols-common-go/v2/globals"
	datastore "github.com/PretendoNetwork/nex-protocols-go/v2/datastore"
	datastore_constants "github.com/PretendoNetwork/nex-protocols-go/v2/datastore/constants"
	datastore_types "github.com/PretendoNetwork/nex-protocols-go/v2/datastore/types"
)

func (commonProtocol *CommonProtocol) getPersistenceInfo(err error, packet nex.PacketInterface, callID uint32, ownerID types.PID, persistenceSlotID types.UInt16) (*nex.RMCMessage, *nex.Error) {
	if err != nil {
		common_globals.Logger.Error(err.Error())
		return nil, nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
	}

	manager := commonProtocol.manager
	connection := packet.Sender()
	endpoint := connection.Endpoint()

	if ownerID == 0 {
		ownerID = connection.PID()
	}

	if persistenceSlotID >= types.UInt16(datastore_constants.NumPersistenceSlot) {
		return nil, nex.NewError(nex.ResultCodes.DataStore.InvalidArgument, "Invalid persistence slot ID")
	}

	// * Why Nintendo didn't just use this directly, we may never know
	persistenceTarget := datastore_types.NewDataStorePersistenceTarget()
	persistenceTarget.OwnerID = ownerID
	persistenceTarget.PersistenceSlotID = persistenceSlotID

	metaInfo, accessPassword, _, errCode := database.GetAccessObjectInfoAndVersionByPersistenceTarget(manager.Database, persistenceTarget)
	if errCode != nil {
		return nil, errCode
	}

	// * Anyone with access permissions can view this, but they don't allow a password to be sent
	var ownerFriendPIDs []uint64
	if manager.GetUserFriendPIDsMulti != nil && metaInfo.OwnerID != connection.PID() && (metaInfo.Permission.Permission == datastore_constants.PermissionFriend || metaInfo.Permission.Permission == datastore_constants.PermissionSpecifiedFriend) {
		ownerFriendPIDs = manager.GetUserFriendPIDsMulti([]uint64{uint64(metaInfo.OwnerID)})[uint64(metaInfo.OwnerID)]
	}

	errCode = manager.VerifyObjectAccessPermission(connection.PID(), metaInfo, accessPassword, 0, ownerFriendPIDs)
	if errCode != nil {
		return nil, errCode
	}

	// * The owner of an object can always view their objects, but normal users cannot
	if metaInfo.Status != datastore_constants.DataStatusNone && metaInfo.OwnerID != connection.PID() {
		return nil, nex.NewError(nex.ResultCodes.DataStore.UnderReviewing, "Object is under review")
	}

	pPersistenceInfo := datastore_types.NewDataStorePersistenceInfo()
	pPersistenceInfo.OwnerID = ownerID
	pPersistenceInfo.PersistenceSlotID = persistenceSlotID
	pPersistenceInfo.DataID = metaInfo.DataID

	rmcResponseStream := nex.NewByteStreamOut(endpoint.LibraryVersions(), endpoint.ByteStreamSettings())

	pPersistenceInfo.WriteTo(rmcResponseStream)

	rmcResponseBody := rmcResponseStream.Bytes()

	rmcResponse := nex.NewRMCSuccess(endpoint, rmcResponseBody)
	rmcResponse.ProtocolID = datastore.ProtocolID
	rmcResponse.MethodID = datastore.MethodGetPersistenceInfo
	rmcResponse.CallID = callID

	return rmcResponse, nil
}
