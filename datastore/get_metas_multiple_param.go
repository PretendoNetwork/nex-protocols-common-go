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

func (commonProtocol *CommonProtocol) getMetasMultipleParam(err error, packet nex.PacketInterface, callID uint32, params types.List[datastore_types.DataStoreGetMetaParam]) (*nex.RMCMessage, *nex.Error) {
	if err != nil {
		common_globals.Logger.Error(err.Error())
		return nil, nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
	}

	if len(params) > datastore_constants.BatchProcessingCapacity {
		return nil, nex.NewError(nex.ResultCodes.DataStore.OverCapacity, "Tried to get metas with more than BATCH_PROCESSING_CAPACITY params")
	}

	manager := commonProtocol.manager
	connection := packet.Sender()
	endpoint := connection.Endpoint()

	// * The persistence target is used whenever it has a slot, even if it has no ownerId
	persistenceTargets := types.NewList[datastore_types.DataStorePersistenceTarget]()
	for _, param := range params {
		if param.PersistenceTarget.PersistenceSlotID != types.UInt16(datastore_constants.InvalidPersistenceSlotID) {
			persistenceTargets = append(persistenceTargets, param.PersistenceTarget)
		}
	}

	persistedObjectDataIDs, errCode := database.GetObjectDataIDsByPersistenceTargets(manager.Database, persistenceTargets)
	if errCode != nil {
		return nil, errCode
	}

	targetDataIDs := types.NewList[types.UInt64]()
	for _, param := range params {
		if param.PersistenceTarget.PersistenceSlotID != types.UInt16(datastore_constants.InvalidPersistenceSlotID) {
			targetDataIDs = append(targetDataIDs, persistedObjectDataIDs[0])
			persistedObjectDataIDs = persistedObjectDataIDs[1:]
		} else {
			targetDataIDs = append(targetDataIDs, param.DataID)
		}
	}

	objectInfos, errCode := database.GetDataStoreObjectsAllInfoLatest(manager.Database, targetDataIDs)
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
	pMetaInfo := types.NewList[datastore_types.DataStoreMetaInfo]()
	pResults := types.NewList[types.QResult]()

	for i, dataID := range targetDataIDs {
		param := params[i]

		objectInfo, ok := objectInfos[dataID]
		if !ok {
			pMetaInfo = append(pMetaInfo, datastore_types.NewDataStoreMetaInfo())
			pResults = append(pResults, types.NewQResultError(nex.ResultCodes.DataStore.NotFound))
			continue
		}

		if !objectInfo.Uploaded || !objectInfo.ExpireTime.Standard().After(now) {
			pMetaInfo = append(pMetaInfo, datastore_types.NewDataStoreMetaInfo())
			pResults = append(pResults, types.NewQResultError(nex.ResultCodes.DataStore.NotFound))
			continue
		}

		if objectInfo.Status != datastore_constants.DataStatusNone && objectInfo.Status != datastore_constants.DataStatusPending && objectInfo.Status != datastore_constants.DataStatusRejected {
			pMetaInfo = append(pMetaInfo, datastore_types.NewDataStoreMetaInfo())
			pResults = append(pResults, types.NewQResultError(nex.ResultCodes.DataStore.NotFound))
			continue
		}

		errCode := manager.VerifyObjectAccessPermission(connection.PID(), objectInfo.MetaInfo(), objectInfo.AccessPassword, param.AccessPassword, ownerFriendPIDs[uint64(objectInfo.OwnerID)])
		if errCode != nil {
			pMetaInfo = append(pMetaInfo, datastore_types.NewDataStoreMetaInfo())
			pResults = append(pResults, types.NewQResult(errCode.ResultCode))
			continue
		}

		// * The owner of an object can always view their objects, but normal users cannot
		if objectInfo.Status != datastore_constants.DataStatusNone && objectInfo.OwnerID != connection.PID() {
			pMetaInfo = append(pMetaInfo, datastore_types.NewDataStoreMetaInfo())
			pResults = append(pResults, types.NewQResultError(nex.ResultCodes.DataStore.UnderReviewing))
			continue
		}

		pMetaInfo = append(pMetaInfo, objectInfo.MetaInfoWithResultOption(param.ResultOption))
		pResults = append(pResults, types.NewQResultSuccess(nex.ResultCodes.DataStore.Unknown))
	}

	rmcResponseStream := nex.NewByteStreamOut(endpoint.LibraryVersions(), endpoint.ByteStreamSettings())

	pMetaInfo.WriteTo(rmcResponseStream)
	pResults.WriteTo(rmcResponseStream)

	rmcResponseBody := rmcResponseStream.Bytes()

	rmcResponse := nex.NewRMCSuccess(endpoint, rmcResponseBody)
	rmcResponse.ProtocolID = datastore.ProtocolID
	rmcResponse.MethodID = datastore.MethodGetMetasMultipleParam
	rmcResponse.CallID = callID

	return rmcResponse, nil
}
