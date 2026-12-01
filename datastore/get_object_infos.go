package datastore

import (
	"fmt"
	"slices"
	"time"

	nex "github.com/PretendoNetwork/nex-go/v2"
	"github.com/PretendoNetwork/nex-go/v2/types"
	"github.com/PretendoNetwork/nex-protocols-common-go/v2/datastore/database"
	common_globals "github.com/PretendoNetwork/nex-protocols-common-go/v2/globals"
	datastore "github.com/PretendoNetwork/nex-protocols-go/v2/datastore"
	datastore_constants "github.com/PretendoNetwork/nex-protocols-go/v2/datastore/constants"
	datastore_types "github.com/PretendoNetwork/nex-protocols-go/v2/datastore/types"
)

func (commonProtocol *CommonProtocol) getObjectInfos(err error, packet nex.PacketInterface, callID uint32, dataIDs types.List[types.UInt64]) (*nex.RMCMessage, *nex.Error) {
	if err != nil {
		common_globals.Logger.Error(err.Error())
		return nil, nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
	}

	if len(dataIDs) > datastore_constants.BatchProcessingCapacity {
		return nil, nex.NewError(nex.ResultCodes.DataStore.OverCapacity, "Tried to get more than BATCH_PROCESSING_CAPACITY objects infos")
	}

	manager := commonProtocol.manager

	if manager.S3 == nil {
		return nil, nex.NewError(nex.ResultCodes.DataStore.Unknown, "S3 config not set")
	}

	connection := packet.Sender()
	endpoint := connection.Endpoint()

	objectInfos, errCode := database.GetDataStoreObjectsAllInfoLatest(manager.Database, dataIDs)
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
	referredDataIDs := types.NewList[types.UInt64]()
	pInfos := types.NewList[datastore_types.DataStoreReqGetInfo]()
	pResults := types.NewList[types.QResult]()
	invalidReqGetInfo := datastore_types.NewDataStoreReqGetInfo() // * Quick hack to get a zeroed struct

	for _, dataID := range dataIDs {
		objectInfo, ok := objectInfos[dataID]
		if !ok {
			pInfos = append(pInfos, invalidReqGetInfo)
			pResults = append(pResults, types.NewQResultError(nex.ResultCodes.DataStore.NotFound))
			continue
		}

		if !objectInfo.Uploaded || !objectInfo.ExpireTime.Standard().After(now) {
			pInfos = append(pInfos, invalidReqGetInfo)
			pResults = append(pResults, types.NewQResultError(nex.ResultCodes.DataStore.NotFound))
			continue
		}

		if objectInfo.Status != datastore_constants.DataStatusNone && objectInfo.Status != datastore_constants.DataStatusPending && objectInfo.Status != datastore_constants.DataStatusRejected {
			pInfos = append(pInfos, invalidReqGetInfo)
			pResults = append(pResults, types.NewQResultError(nex.ResultCodes.DataStore.NotFound))
			continue
		}

		errCode := manager.VerifyObjectAccessPermission(connection.PID(), objectInfo.MetaInfo(), objectInfo.AccessPassword, 0, ownerFriendPIDs[uint64(objectInfo.OwnerID)])
		if errCode != nil {
			pInfos = append(pInfos, invalidReqGetInfo)
			pResults = append(pResults, types.NewQResult(errCode.ResultCode))
			continue
		}

		if objectInfo.Status != datastore_constants.DataStatusNone && objectInfo.OwnerID != connection.PID() {
			pInfos = append(pInfos, invalidReqGetInfo)
			pResults = append(pResults, types.NewQResultError(nex.ResultCodes.DataStore.UnderReviewing))
			continue
		}

		// TODO - Check param.LockID. See InsertObjectByPreparePostParam for notes on read locks

		if objectInfo.Flag.HasFlag(datastore_constants.DataFlagNotUseFileServer) {
			pInfos = append(pInfos, invalidReqGetInfo)
			pResults = append(pResults, types.NewQResultError(nex.ResultCodes.DataStore.OperationNotAllowed))
			continue
		}

		key := fmt.Sprintf("objects/%020d_%010d.bin", objectInfo.DataID, objectInfo.Version)
		getData, err := manager.S3.PresignGet(key, time.Minute*15)
		if err != nil {
			pInfos = append(pInfos, invalidReqGetInfo)
			pResults = append(pResults, types.NewQResultError(nex.ResultCodes.DataStore.Unknown))
			continue
		}

		pReqGetInfo := datastore_types.NewDataStoreReqGetInfo()

		pReqGetInfo.URL = types.NewString(getData.URL.String())
		pReqGetInfo.RequestHeaders = types.NewList[datastore_types.DataStoreKeyValue]()
		pReqGetInfo.Size = objectInfo.Size
		pReqGetInfo.RootCACert = types.NewBuffer(getData.RootCACert)
		pReqGetInfo.DataID = objectInfo.DataID

		for key, value := range getData.RequestHeaders {
			header := datastore_types.NewDataStoreKeyValue()
			header.Key = types.NewString(key)
			header.Value = types.NewString(value)

			pReqGetInfo.RequestHeaders = append(pReqGetInfo.RequestHeaders, header)
		}

		pInfos = append(pInfos, pReqGetInfo)
		pResults = append(pResults, types.NewQResultSuccess(nex.ResultCodes.DataStore.Unknown))
		referredDataIDs = append(referredDataIDs, objectInfo.DataID)
	}

	if errCode := database.UpdateObjectsReferenceDataByDataIDs(manager.Database, referredDataIDs); errCode != nil {
		return nil, errCode
	}

	rmcResponseStream := nex.NewByteStreamOut(endpoint.LibraryVersions(), endpoint.ByteStreamSettings())

	pInfos.WriteTo(rmcResponseStream)
	pResults.WriteTo(rmcResponseStream)

	rmcResponseBody := rmcResponseStream.Bytes()

	rmcResponse := nex.NewRMCSuccess(endpoint, rmcResponseBody)
	rmcResponse.ProtocolID = datastore.ProtocolID
	rmcResponse.MethodID = datastore.MethodGetObjectInfos
	rmcResponse.CallID = callID

	return rmcResponse, nil
}
