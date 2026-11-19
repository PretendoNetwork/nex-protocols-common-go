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

func (commonProtocol *CommonProtocol) getMetas(err error, packet nex.PacketInterface, callID uint32, dataIDs types.List[types.UInt64], param datastore_types.DataStoreGetMetaParam) (*nex.RMCMessage, *nex.Error) {
	if err != nil {
		common_globals.Logger.Error(err.Error())
		return nil, nex.NewError(nex.ResultCodes.DataStore.Unknown, "change_error")
	}

	if len(dataIDs) > datastore_constants.BatchProcessingCapacity {
		return nil, nex.NewError(nex.ResultCodes.DataStore.OverCapacity, "change_error")
	}

	manager := commonProtocol.manager
	connection := packet.Sender()
	endpoint := connection.Endpoint()

	// * If param.PersistenceTarget is used then it's shared for all objects
	targetDataIDs := dataIDs
	if param.PersistenceTarget.PersistenceSlotID != types.UInt16(datastore_constants.InvalidPersistenceSlotID) {
		persistedObjectDataIDs, errCode := database.GetObjectDataIDsByPersistenceTargets(manager.Database, types.List[datastore_types.DataStorePersistenceTarget]{param.PersistenceTarget})
		if errCode != nil {
			return nil, errCode
		}

		targetDataIDs = types.NewList[types.UInt64]()
		for range dataIDs {
			targetDataIDs = append(targetDataIDs, persistedObjectDataIDs[0])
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

	for _, dataID := range targetDataIDs {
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

		// * NOTE: IF THE PASSWORD IS SET, THIS WILL NOT WORK FOR MULTIPLE OBJECTS!
		// * THIS SHOULD REALLY ONLY BE CALLED WITHOUT A PASSWORD SET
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

		metaInfo := objectInfo.MetaInfo()

		if !param.ResultOption.HasFlag(datastore_constants.ResultFlagTags) {
			metaInfo.Tags = types.NewList[types.String]()
		}

		if !param.ResultOption.HasFlag(datastore_constants.ResultFlagRatings) {
			metaInfo.Ratings = types.NewList[datastore_types.DataStoreRatingInfoWithSlot]()
		}

		if !param.ResultOption.HasFlag(datastore_constants.ResultFlagMetaBinary) {
			metaInfo.MetaBinary = types.NewQBuffer(nil)
		}

		if !param.ResultOption.HasFlag(datastore_constants.ResultFlagPermittedIDs) {
			metaInfo.Permission.RecipientIDs = types.NewList[types.PID]()
			metaInfo.DelPermission.RecipientIDs = types.NewList[types.PID]()
		}

		pMetaInfo = append(pMetaInfo, metaInfo)
		pResults = append(pResults, types.NewQResultSuccess(nex.ResultCodes.DataStore.Unknown))
	}

	rmcResponseStream := nex.NewByteStreamOut(endpoint.LibraryVersions(), endpoint.ByteStreamSettings())

	pMetaInfo.WriteTo(rmcResponseStream)
	pResults.WriteTo(rmcResponseStream)

	rmcResponseBody := rmcResponseStream.Bytes()

	rmcResponse := nex.NewRMCSuccess(endpoint, rmcResponseBody)
	rmcResponse.ProtocolID = datastore.ProtocolID
	rmcResponse.MethodID = datastore.MethodGetMetas
	rmcResponse.CallID = callID

	return rmcResponse, nil
}
