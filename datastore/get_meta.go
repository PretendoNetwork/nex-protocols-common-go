package datastore

import (
	"time"

	"github.com/PretendoNetwork/nex-go/v2"
	"github.com/PretendoNetwork/nex-go/v2/types"
	"github.com/PretendoNetwork/nex-protocols-common-go/v2/datastore/database"
	common_globals "github.com/PretendoNetwork/nex-protocols-common-go/v2/globals"
	datastore "github.com/PretendoNetwork/nex-protocols-go/v2/datastore"
	datastore_constants "github.com/PretendoNetwork/nex-protocols-go/v2/datastore/constants"
	datastore_types "github.com/PretendoNetwork/nex-protocols-go/v2/datastore/types"
)

func (commonProtocol *CommonProtocol) getMeta(err error, packet nex.PacketInterface, callID uint32, param datastore_types.DataStoreGetMetaParam) (*nex.RMCMessage, *nex.Error) {
	if err != nil {
		common_globals.Logger.Error(err.Error())
		return nil, nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
	}

	manager := commonProtocol.manager
	connection := packet.Sender()
	endpoint := connection.Endpoint()

	// * The persistence target is used whenever it has a slot, even if it has no ownerId
	dataID := param.DataID
	if param.PersistenceTarget.PersistenceSlotID != types.UInt16(datastore_constants.InvalidPersistenceSlotID) {
		persistedObjectDataIDs, errCode := database.GetObjectDataIDsByPersistenceTargets(manager.Database, types.List[datastore_types.DataStorePersistenceTarget]{param.PersistenceTarget})
		if errCode != nil {
			return nil, errCode
		}

		dataID = persistedObjectDataIDs[0]
	}

	if dataID == types.UInt64(datastore_constants.InvalidDataID) {
		return nil, nex.NewError(nex.ResultCodes.DataStore.NotFound, "Tried to get meta using INVALID_DATAID, or of an empty persistence slot")
	}

	objectInfos, errCode := database.GetDataStoreObjectsAllInfoLatest(manager.Database, types.List[types.UInt64]{dataID})
	if errCode != nil {
		return nil, errCode
	}

	objectInfo, ok := objectInfos[dataID]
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

	errCode = manager.VerifyObjectAccessPermission(connection.PID(), objectInfo.MetaInfo(), objectInfo.AccessPassword, param.AccessPassword, ownerFriendPIDs)
	if errCode != nil {
		return nil, errCode
	}

	// TODO - Move this to VerifyObjectAccessPermission?
	// * The owner of an object can always view their objects, but normal users cannot
	if objectInfo.Status != datastore_constants.DataStatusNone && objectInfo.OwnerID != connection.PID() {
		return nil, nex.NewError(nex.ResultCodes.DataStore.UnderReviewing, "Object is under review")
	}

	pMetaInfo := objectInfo.MetaInfoWithResultOption(param.ResultOption)

	rmcResponseStream := nex.NewByteStreamOut(endpoint.LibraryVersions(), endpoint.ByteStreamSettings())

	pMetaInfo.WriteTo(rmcResponseStream)

	rmcResponseBody := rmcResponseStream.Bytes()

	rmcResponse := nex.NewRMCSuccess(endpoint, rmcResponseBody)
	rmcResponse.ProtocolID = datastore.ProtocolID
	rmcResponse.MethodID = datastore.MethodGetMeta
	rmcResponse.CallID = callID

	if commonProtocol.OnAfterGetMeta != nil {
		go commonProtocol.OnAfterGetMeta(packet, param)
	}

	return rmcResponse, nil
}
