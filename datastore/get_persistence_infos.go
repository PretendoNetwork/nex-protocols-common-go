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

func (commonProtocol *CommonProtocol) getPersistenceInfos(err error, packet nex.PacketInterface, callID uint32, ownerID types.PID, persistenceSlotIDs types.List[types.UInt16]) (*nex.RMCMessage, *nex.Error) {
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

	if len(persistenceSlotIDs) == 0 {
		for slot := 0; slot < int(datastore_constants.NumPersistenceSlot); slot++ {
			persistenceSlotIDs = append(persistenceSlotIDs, types.UInt16(slot))
		}
	}

	for _, persistenceSlotID := range persistenceSlotIDs {
		if persistenceSlotID >= types.UInt16(datastore_constants.NumPersistenceSlot) {
			return nil, nex.NewError(nex.ResultCodes.DataStore.InvalidArgument, "Invalid persistence slot ID")
		}
	}

	// * Why Nintendo didn't just use this directly, we may never know
	persistenceTargets := types.NewList[datastore_types.DataStorePersistenceTarget]()
	for _, persistenceSlotID := range persistenceSlotIDs {
		persistenceTarget := datastore_types.NewDataStorePersistenceTarget()
		persistenceTarget.OwnerID = ownerID
		persistenceTarget.PersistenceSlotID = persistenceSlotID

		persistenceTargets = append(persistenceTargets, persistenceTarget)
	}

	persistedObjectDataIDs, errCode := database.GetObjectDataIDsByPersistenceTargets(manager.Database, persistenceTargets)
	if errCode != nil {
		return nil, errCode
	}

	objectInfos, errCode := database.GetDataStoreObjectsAllInfoLatest(manager.Database, persistedObjectDataIDs)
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
	pPersistenceInfo := types.NewList[datastore_types.DataStorePersistenceInfo]()
	pResults := types.NewList[types.QResult]()

	for i, dataID := range persistedObjectDataIDs {
		// * Failures still return the owner/slot requested
		persistenceInfo := datastore_types.NewDataStorePersistenceInfo()
		persistenceInfo.OwnerID = ownerID
		persistenceInfo.PersistenceSlotID = persistenceSlotIDs[i]

		objectInfo, ok := objectInfos[dataID]
		if !ok {
			pPersistenceInfo = append(pPersistenceInfo, persistenceInfo)
			pResults = append(pResults, types.NewQResultError(nex.ResultCodes.DataStore.NotFound))
			continue
		}

		if !objectInfo.Uploaded || !objectInfo.ExpireTime.Standard().After(now) {
			pPersistenceInfo = append(pPersistenceInfo, persistenceInfo)
			pResults = append(pResults, types.NewQResultError(nex.ResultCodes.DataStore.NotFound))
			continue
		}

		if objectInfo.Status != datastore_constants.DataStatusNone && objectInfo.Status != datastore_constants.DataStatusPending && objectInfo.Status != datastore_constants.DataStatusRejected {
			pPersistenceInfo = append(pPersistenceInfo, persistenceInfo)
			pResults = append(pResults, types.NewQResultError(nex.ResultCodes.DataStore.NotFound))
			continue
		}

		// * Anyone with access permissions can view this, but they don't allow a password to be sent
		errCode := manager.VerifyObjectAccessPermission(connection.PID(), objectInfo.MetaInfo(), objectInfo.AccessPassword, 0, ownerFriendPIDs[uint64(objectInfo.OwnerID)])
		if errCode != nil {
			pPersistenceInfo = append(pPersistenceInfo, persistenceInfo)
			pResults = append(pResults, types.NewQResult(errCode.ResultCode))
			continue
		}

		// * The owner of an object can always view their objects, but normal users cannot
		if objectInfo.Status != datastore_constants.DataStatusNone && objectInfo.OwnerID != connection.PID() {
			pPersistenceInfo = append(pPersistenceInfo, persistenceInfo)
			pResults = append(pResults, types.NewQResultError(nex.ResultCodes.DataStore.UnderReviewing))
			continue
		}

		persistenceInfo.DataID = objectInfo.DataID

		pPersistenceInfo = append(pPersistenceInfo, persistenceInfo)
		pResults = append(pResults, types.NewQResultSuccess(nex.ResultCodes.DataStore.Unknown))
	}

	rmcResponseStream := nex.NewByteStreamOut(endpoint.LibraryVersions(), endpoint.ByteStreamSettings())

	pPersistenceInfo.WriteTo(rmcResponseStream)
	pResults.WriteTo(rmcResponseStream)

	rmcResponseBody := rmcResponseStream.Bytes()

	rmcResponse := nex.NewRMCSuccess(endpoint, rmcResponseBody)
	rmcResponse.ProtocolID = datastore.ProtocolID
	rmcResponse.MethodID = datastore.MethodGetPersistenceInfos
	rmcResponse.CallID = callID

	return rmcResponse, nil
}
