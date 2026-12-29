package datastore

import (
	"context"
	"fmt"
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

func (commonProtocol *CommonProtocol) changeMetasV1(err error, packet nex.PacketInterface, callID uint32, dataIDs types.List[types.UInt64], params types.List[datastore_types.DataStoreChangeMetaParamV1], transactional types.Bool) (*nex.RMCMessage, *nex.Error) {
	if err != nil {
		common_globals.Logger.Error(err.Error())
		return nil, nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
	}

	for _, param := range params {
		if common_globals.HasSurrogatePair(param.Name) || common_globals.HasSurrogatePair(param.Tags...) {
			return nil, nex.NewError(nex.ResultCodes.PythonCore.ConversionError, "Tried to update object with a name or tag containing a surrogate pair")
		}
	}

	manager := commonProtocol.manager
	connection := packet.Sender()
	endpoint := connection.Endpoint()

	if len(dataIDs) > datastore_constants.BatchProcessingCapacity || len(params) > datastore_constants.BatchProcessingCapacity {
		return nil, nex.NewError(nex.ResultCodes.DataStore.OverCapacity, "Tried to update more than BATCH_PROCESSING_CAPACITY objects metas")
	}

	// * A request is only valid if it's either many DataIDs with one param,
	// * or no DataIDs with many params
	useDataIDList := len(dataIDs) != 0
	if (useDataIDList && len(params) != 1) || (!useDataIDList && len(params) == 0) {
		return nil, nex.NewError(nex.ResultCodes.DataStore.InvalidArgument, "Tried to update objects with a DataID list and not exactly one param, or with no params")
	}

	transaction, err := manager.BeginTransaction()
	if err != nil {
		// TODO - Send more specific errors?
		return nil, nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
	}

	// * Does nothing once the transaction has been committed successfully
	defer transaction.Rollback(context.Background())

	// * V1 has no persistence target
	targetDataIDs := dataIDs
	if !useDataIDList {
		for _, param := range params {
			targetDataIDs = append(targetDataIDs, param.DataID)
		}
	}

	// * Lock the objects until the end so that multiple calls dont overwrite each other
	errCode := database.LockObjectsByDataIDs(transaction, targetDataIDs)
	if errCode != nil {
		return nil, errCode
	}

	objectInfos, errCode := database.GetDataStoreObjectsAllInfoLatest(transaction, targetDataIDs)
	if errCode != nil {
		return nil, errCode
	}

	ownerPIDs := make([]uint64, 0, len(objectInfos))
	for _, objectInfo := range objectInfos {
		if objectInfo.DelPermission.Permission == datastore_constants.PermissionFriend || objectInfo.DelPermission.Permission == datastore_constants.PermissionSpecifiedFriend {
			if !slices.Contains(ownerPIDs, uint64(objectInfo.OwnerID)) {
				ownerPIDs = append(ownerPIDs, uint64(objectInfo.OwnerID))
			}
		}
	}

	ownerFriendPIDs := make(map[uint64][]uint64)
	if len(ownerPIDs) != 0 && manager.GetUserFriendPIDsMulti != nil {
		ownerFriendPIDs = manager.GetUserFriendPIDsMulti(ownerPIDs)
	}

	// * Simulate object updates in memory first before committing to save
	// * on queries
	now := time.Now().UTC()
	modificationFlags := make(map[types.UInt64]datastore_constants.ModificationFlag)
	pResults := types.NewList[types.QResult]()

	var batchError *nex.Error

	for i, dataID := range targetDataIDs {
		if bool(transactional) && batchError != nil {
			break
		}

		var param datastore_types.DataStoreChangeMetaParamV1
		if len(params) == 1 {
			param = params[0]
		} else {
			param = params[i]
		}

		objectInfo, ok := objectInfos[dataID]
		if !ok {
			batchError = nex.NewError(nex.ResultCodes.DataStore.NotFound, fmt.Sprintf("Object %d not found", dataID))
			pResults = append(pResults, types.NewQResultError(batchError.ResultCode))
			continue
		}

		if !objectInfo.Uploaded || !objectInfo.ExpireTime.Standard().After(now) {
			batchError = nex.NewError(nex.ResultCodes.DataStore.NotFound, fmt.Sprintf("Object %d not uploaded or expired", dataID))
			pResults = append(pResults, types.NewQResultError(batchError.ResultCode))
			continue
		}

		if objectInfo.Status != datastore_constants.DataStatusNone && objectInfo.Status != datastore_constants.DataStatusPending && objectInfo.Status != datastore_constants.DataStatusRejected {
			batchError = nex.NewError(nex.ResultCodes.DataStore.NotFound, fmt.Sprintf("Object %d has an unknown status", dataID))
			pResults = append(pResults, types.NewQResultError(batchError.ResultCode))
			continue
		}

		// TODO - Move this to VerifyObjectUpdatePermission?
		// * Objects in the DataID range 900,000-999,999 belong to the system, and a
		// * normal client is not allowed to touch them
		// * https://nintendo.wiki/wiki/Nintendo_Network/NEX/Protocols/DataStoreProtocol#Object_Data_ID
		if objectInfo.DataID < 1000000 {
			// * Unsure if this is the correct error, but it feels right
			batchError = nex.NewError(nex.ResultCodes.DataStore.OperationNotAllowed, fmt.Sprintf("Tried to update system object %d", dataID))
			pResults = append(pResults, types.NewQResultError(batchError.ResultCode))
			continue
		}

		errCode := manager.VerifyObjectUpdatePermission(connection.PID(), objectInfo.MetaInfo(), objectInfo.UpdatePassword, param.UpdatePassword, ownerFriendPIDs[uint64(objectInfo.OwnerID)])
		if errCode != nil {
			batchError = nex.NewError(errCode.ResultCode, fmt.Sprintf("Object %d: %s", dataID, errCode.Message))
			pResults = append(pResults, types.NewQResultError(batchError.ResultCode))
			continue
		}

		// * If the object is pending or rejected, only the owner can interact with it
		if objectInfo.OwnerID != connection.PID() && (objectInfo.Status == datastore_constants.DataStatusPending || objectInfo.Status == datastore_constants.DataStatusRejected) {
			batchError = nex.NewError(nex.ResultCodes.DataStore.UnderReviewing, fmt.Sprintf("Object %d is under review", dataID))
			pResults = append(pResults, types.NewQResultError(batchError.ResultCode))
			continue
		}

		errCode = database.ValidateChangeMetaParamV1(objectInfo.MetaInfo(), param)
		if errCode != nil {
			batchError = nex.NewError(errCode.ResultCode, fmt.Sprintf("Object %d: %s", dataID, errCode.Message))
			pResults = append(pResults, types.NewQResultError(batchError.ResultCode))
			continue
		}

		if param.ModifiesFlag == datastore_constants.ModificationFlagNone {
			pResults = append(pResults, types.NewQResultSuccess(nex.ResultCodes.DataStore.Unknown))
			continue
		}

		if param.ModifiesFlag.HasFlag(datastore_constants.ModificationFlagName) {
			objectInfo.Name = param.Name
		}

		if param.ModifiesFlag.HasFlag(datastore_constants.ModificationFlagAccessPermission) {
			objectInfo.Permission = param.Permission
		}

		if param.ModifiesFlag.HasFlag(datastore_constants.ModificationFlagUpdatePermission) {
			objectInfo.DelPermission = param.DelPermission
		}

		if param.ModifiesFlag.HasFlag(datastore_constants.ModificationFlagPeriod) {
			objectInfo.Period = param.Period
		}

		if param.ModifiesFlag.HasFlag(datastore_constants.ModificationFlagMetaBinary) {
			objectInfo.MetaBinary = param.MetaBinary
			objectInfo.MetaBinaryIsNull = false
		}

		if param.ModifiesFlag.HasFlag(datastore_constants.ModificationFlagTags) {
			objectInfo.Tags = param.Tags
		}

		if !objectInfo.ExpireTime.IsPermanentDateTime() {
			period := time.Duration(objectInfo.Period) * 24 * time.Hour

			if param.ModifiesFlag.HasFlag(datastore_constants.ModificationFlagUpdatedTime) {
				objectInfo.ExpireTime.FromTimestamp(now.Add(period))
			} else if param.ModifiesFlag.HasFlag(datastore_constants.ModificationFlagPeriod) {
				objectInfo.ExpireTime.FromTimestamp(objectInfo.UpdatedTime.Standard().Add(period))
			}
		}

		if param.ModifiesFlag.HasFlag(datastore_constants.ModificationFlagUpdatedTime) {
			objectInfo.UpdatedTime.FromTimestamp(now)
		}

		objectInfos[dataID] = objectInfo

		// * These flags are never written by the V1 clients because they don't have
		// * fields for them, so just force them to be added here so they get written
		// * during the commit phase
		modificationFlags[dataID] |= param.ModifiesFlag &^ (datastore_constants.ModificationFlagReferredCount | datastore_constants.ModificationFlagStatus)

		pResults = append(pResults, types.NewQResultSuccess(nex.ResultCodes.DataStore.Unknown))
	}

	if bool(transactional) && batchError != nil {
		return nil, batchError
	}

	if errCode := database.UpdateObjectsMetadataByModificationFlags(transaction, objectInfos, modificationFlags, now); errCode != nil {
		return nil, errCode
	}

	if err := transaction.Commit(context.Background()); err != nil {
		// TODO - Send more specific errors?
		return nil, nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
	}

	if transactional {
		pResults = types.NewList[types.QResult]()
	}

	rmcResponseStream := nex.NewByteStreamOut(endpoint.LibraryVersions(), endpoint.ByteStreamSettings())

	pResults.WriteTo(rmcResponseStream)

	rmcResponseBody := rmcResponseStream.Bytes()

	rmcResponse := nex.NewRMCSuccess(endpoint, rmcResponseBody)
	rmcResponse.ProtocolID = datastore.ProtocolID
	rmcResponse.MethodID = datastore.MethodChangeMetasV1
	rmcResponse.CallID = callID

	return rmcResponse, nil
}
