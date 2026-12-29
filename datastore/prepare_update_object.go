package datastore

import (
	"context"
	"fmt"
	"math"
	"time"

	"github.com/PretendoNetwork/nex-go/v2"
	"github.com/PretendoNetwork/nex-go/v2/types"
	"github.com/PretendoNetwork/nex-protocols-common-go/v2/datastore/database"
	common_globals "github.com/PretendoNetwork/nex-protocols-common-go/v2/globals"
	datastore "github.com/PretendoNetwork/nex-protocols-go/v2/datastore"
	datastore_constants "github.com/PretendoNetwork/nex-protocols-go/v2/datastore/constants"
	datastore_types "github.com/PretendoNetwork/nex-protocols-go/v2/datastore/types"
)

func (commonProtocol *CommonProtocol) prepareUpdateObject(err error, packet nex.PacketInterface, callID uint32, param datastore_types.DataStorePrepareUpdateParam) (*nex.RMCMessage, *nex.Error) {
	if err != nil {
		common_globals.Logger.Error(err.Error())
		return nil, nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
	}

	manager := commonProtocol.manager

	if manager.S3 == nil {
		return nil, nex.NewError(nex.ResultCodes.DataStore.Unknown, "S3 config not set")
	}

	connection := packet.Sender()
	endpoint := connection.Endpoint()

	// TODO - Add rollback for when error occurs

	if param.DataID == types.UInt64(datastore_constants.InvalidDataID) {
		return nil, nex.NewError(nex.ResultCodes.DataStore.NotFound, "Tried to update object using INVALID_DATAID")
	}

	transaction, err := manager.BeginTransaction()
	if err != nil {
		// TODO - Send more specific errors?
		return nil, nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
	}

	// * Does nothing once the transaction has been committed successfully
	defer transaction.Rollback(context.Background())

	metaInfo, updatePassword, errCode := database.GetUpdateObjectInfoByDataID(transaction, param.DataID)
	if errCode != nil {
		return nil, errCode
	}

	// TODO - Move this to VerifyObjectUpdatePermission?
	// * Objects in the DataID range 900,000-999,999 belong to the system, and a
	// * normal client is not allowed to touch them
	// * https://nintendo.wiki/wiki/Nintendo_Network/NEX/Protocols/DataStoreProtocol#Object_Data_ID
	if metaInfo.DataID < 1000000 {
		// * Unsure if this is the correct error, but it feels right
		return nil, nex.NewError(nex.ResultCodes.DataStore.OperationNotAllowed, "Tried to update a system object")
	}

	var ownerFriendPIDs []uint64
	if manager.GetUserFriendPIDsMulti != nil && metaInfo.OwnerID != connection.PID() && (metaInfo.DelPermission.Permission == datastore_constants.PermissionFriend || metaInfo.DelPermission.Permission == datastore_constants.PermissionSpecifiedFriend) {
		ownerFriendPIDs = manager.GetUserFriendPIDsMulti([]uint64{uint64(metaInfo.OwnerID)})[uint64(metaInfo.OwnerID)]
	}

	errCode = manager.VerifyObjectUpdatePermission(connection.PID(), metaInfo, updatePassword, param.UpdatePassword, ownerFriendPIDs)
	if errCode != nil {
		return nil, errCode
	}

	// * If the object is pending or rejected, only the owner can interact with it
	if metaInfo.OwnerID != connection.PID() && (metaInfo.Status == datastore_constants.DataStatusPending || metaInfo.Status == datastore_constants.DataStatusRejected) {
		return nil, nex.NewError(nex.ResultCodes.DataStore.UnderReviewing, "Object is under review")
	}

	if metaInfo.Flag.HasFlag(datastore_constants.DataFlagNotUseFileServer) {
		return nil, nex.NewError(nex.ResultCodes.DataStore.OperationNotAllowed, "PrepareUpdateObject cannot be used with DataFlagNotUseFileServer")
	}

	newVersion, errCode := database.InsertObjectUpdateByPrepareUpdateParam(transaction, connection.PID(), param, metaInfo)
	if errCode != nil {
		return nil, errCode
	}

	// * NEX 3.0.0 bumped versions from uint16 to uint32.
	// * Older clients can't handle larger numbers
	if endpoint.LibraryVersions().DataStore.Major < 3 {
		if newVersion > math.MaxUint16 {
			// * OverCapacity is definitely not the correct error here, but it sounds nice
			return nil, nex.NewError(nex.ResultCodes.DataStore.OverCapacity, "Object new version greater than MaxUint16")
		}
	}

	if err := transaction.Commit(context.Background()); err != nil {
		// TODO - Send more specific errors?
		return nil, nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
	}

	// * Format "DataID_Version"
	key := fmt.Sprintf("objects/%020d_%010d.bin", param.DataID, newVersion)
	postData, err := manager.S3.PresignPost(key, time.Minute*15)
	if err != nil {
		common_globals.Logger.Error(err.Error())
		return nil, nex.NewError(nex.ResultCodes.DataStore.Unknown, "Failed to sign post request")
	}

	pReqPostInfo := datastore_types.NewDataStoreReqUpdateInfo()

	pReqPostInfo.Version = newVersion
	pReqPostInfo.URL = types.NewString(postData.URL.String())
	pReqPostInfo.RequestHeaders = types.NewList[datastore_types.DataStoreKeyValue]()
	pReqPostInfo.FormFields = types.NewList[datastore_types.DataStoreKeyValue]()
	pReqPostInfo.RootCACert = types.NewBuffer(postData.RootCACert)

	for key, value := range postData.RequestHeaders {
		header := datastore_types.NewDataStoreKeyValue()
		header.Key = types.NewString(key)
		header.Value = types.NewString(value)

		pReqPostInfo.RequestHeaders = append(pReqPostInfo.RequestHeaders, header)
	}

	for key, value := range postData.FormData {
		field := datastore_types.NewDataStoreKeyValue()
		field.Key = types.NewString(key)
		field.Value = types.NewString(value)

		pReqPostInfo.FormFields = append(pReqPostInfo.FormFields, field)
	}

	rmcResponseStream := nex.NewByteStreamOut(endpoint.LibraryVersions(), endpoint.ByteStreamSettings())

	pReqPostInfo.WriteTo(rmcResponseStream)

	rmcResponseBody := rmcResponseStream.Bytes()

	rmcResponse := nex.NewRMCSuccess(endpoint, rmcResponseBody)
	rmcResponse.ProtocolID = datastore.ProtocolID
	rmcResponse.MethodID = datastore.MethodPrepareUpdateObject
	rmcResponse.CallID = callID

	return rmcResponse, nil
}
