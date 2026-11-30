package datastore

import (
	"context"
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

func (commonProtocol *CommonProtocol) changeMetas(err error, packet nex.PacketInterface, callID uint32, dataIDs types.List[types.UInt64], params types.List[datastore_types.DataStoreChangeMetaParam], transactional types.Bool) (*nex.RMCMessage, *nex.Error) {
	if err != nil {
		common_globals.Logger.Error(err.Error())
		return nil, nex.NewError(nex.ResultCodes.DataStore.Unknown, "change_error")
	}

	for _, param := range params {
		if common_globals.HasSurrogatePair(param.Name) || common_globals.HasSurrogatePair(param.Tags...) {
			return nil, nex.NewError(nex.ResultCodes.PythonCore.ConversionError, "change_error")
		}
	}

	manager := commonProtocol.manager
	connection := packet.Sender()
	endpoint := connection.Endpoint()

	if len(dataIDs) > datastore_constants.BatchProcessingCapacity || len(params) > datastore_constants.BatchProcessingCapacity {
		return nil, nex.NewError(nex.ResultCodes.DataStore.OverCapacity, "change_error")
	}

	// * A request is only valid if it's either many DataIDs with one param,
	// * or no DataIDs with many params
	useDataIDList := len(dataIDs) != 0
	if (useDataIDList && len(params) != 1) || (!useDataIDList && len(params) == 0) {
		return nil, nex.NewError(nex.ResultCodes.DataStore.InvalidArgument, "change_error")
	}

	transaction, err := manager.BeginTransaction()
	if err != nil {
		// TODO - Send more specific errors?
		return nil, nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
	}

	// * Does nothing once the transaction has been committed successfully
	defer transaction.Rollback(context.Background())

	targetDataIDs := dataIDs
	if !useDataIDList {
		persistenceTargets := types.NewList[datastore_types.DataStorePersistenceTarget]()
		for _, param := range params {
			if (param.StructureVersion >= 1 || endpoint.LibraryVersions().DataStore.GreaterOrEqual("4.0.0")) && param.PersistenceTarget.PersistenceSlotID != types.UInt16(datastore_constants.InvalidPersistenceSlotID) {
				persistenceTargets = append(persistenceTargets, param.PersistenceTarget)
			}
		}

		persistedObjectDataIDs, errCode := database.GetObjectDataIDsByPersistenceTargets(transaction, persistenceTargets)
		if errCode != nil {
			return nil, errCode
		}

		for _, param := range params {
			if (param.StructureVersion >= 1 || endpoint.LibraryVersions().DataStore.GreaterOrEqual("4.0.0")) && param.PersistenceTarget.PersistenceSlotID != types.UInt16(datastore_constants.InvalidPersistenceSlotID) {
				targetDataIDs = append(targetDataIDs, persistedObjectDataIDs[0])
				persistedObjectDataIDs = persistedObjectDataIDs[1:]
			} else {
				targetDataIDs = append(targetDataIDs, param.DataID)
			}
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

	for i, dataID := range targetDataIDs {
		// * Checking the previous object for errors was just a simpler refactor.
		// * The final object error is checked after the loop because lazy
		if bool(transactional) && len(pResults) != 0 && pResults[len(pResults)-1].IsError() {
			break
		}

		var param datastore_types.DataStoreChangeMetaParam
		if len(params) == 1 {
			param = params[0]
		} else {
			param = params[i]
		}

		objectInfo, ok := objectInfos[dataID]
		if !ok {
			pResults = append(pResults, types.NewQResultError(nex.ResultCodes.DataStore.NotFound))
			continue
		}

		if !objectInfo.Uploaded || !objectInfo.ExpireTime.Standard().After(now) {
			pResults = append(pResults, types.NewQResultError(nex.ResultCodes.DataStore.NotFound))
			continue
		}

		if objectInfo.Status != datastore_constants.DataStatusNone && objectInfo.Status != datastore_constants.DataStatusPending && objectInfo.Status != datastore_constants.DataStatusRejected {
			pResults = append(pResults, types.NewQResultError(nex.ResultCodes.DataStore.NotFound))
			continue
		}

		// TODO - Move this to VerifyObjectUpdatePermission?
		// * Objects in the DataID range 900,000-999,999 belong to the system, and a
		// * normal client is not allowed to touch them
		// * https://nintendo.wiki/wiki/Nintendo_Network/NEX/Protocols/DataStoreProtocol#Object_Data_ID
		if objectInfo.DataID < 1000000 {
			// * Unsure if this is the correct error, but it feels right
			pResults = append(pResults, types.NewQResultError(nex.ResultCodes.DataStore.OperationNotAllowed))
			continue
		}

		errCode := manager.VerifyObjectUpdatePermission(connection.PID(), objectInfo.MetaInfo(), objectInfo.UpdatePassword, param.UpdatePassword, ownerFriendPIDs[uint64(objectInfo.OwnerID)])
		if errCode != nil {
			pResults = append(pResults, types.NewQResult(errCode.ResultCode))
			continue
		}

		// * If the object is pending or rejected, only the owner can interact with it
		if objectInfo.OwnerID != connection.PID() && (objectInfo.Status == datastore_constants.DataStatusPending || objectInfo.Status == datastore_constants.DataStatusRejected) {
			pResults = append(pResults, types.NewQResultError(nex.ResultCodes.DataStore.UnderReviewing))
			continue
		}

		errCode = database.ValidateChangeMetaParam(manager, objectInfo.MetaInfo(), param)
		if errCode != nil {
			pResults = append(pResults, types.NewQResult(errCode.ResultCode))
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

		if param.ModifiesFlag.HasFlag(datastore_constants.ModificationFlagDataType) {
			objectInfo.DataType = param.DataType
		}

		if param.ModifiesFlag.HasFlag(datastore_constants.ModificationFlagReferredCount) {
			objectInfo.ReferredCnt = param.ReferredCnt
		}

		if param.ModifiesFlag.HasFlag(datastore_constants.ModificationFlagStatus) {
			objectInfo.Status = param.Status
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
		modificationFlags[dataID] |= param.ModifiesFlag

		pResults = append(pResults, types.NewQResultSuccess(nex.ResultCodes.DataStore.Unknown))
	}

	// * NOW we check the latest objects error
	if bool(transactional) && len(pResults) != 0 && pResults[len(pResults)-1].IsError() {
		return nil, nex.NewError(uint32(pResults[len(pResults)-1]), "change_error")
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
	rmcResponse.MethodID = datastore.MethodChangeMetas
	rmcResponse.CallID = callID

	return rmcResponse, nil
}
