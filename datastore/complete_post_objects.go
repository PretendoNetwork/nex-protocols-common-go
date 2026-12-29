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
)

func (commonProtocol *CommonProtocol) completePostObjects(err error, packet nex.PacketInterface, callID uint32, dataIDs types.List[types.UInt64]) (*nex.RMCMessage, *nex.Error) {
	if err != nil {
		common_globals.Logger.Error(err.Error())
		return nil, nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
	}

	if len(dataIDs) > datastore_constants.BatchProcessingCapacity {
		return nil, nex.NewError(nex.ResultCodes.DataStore.OverCapacity, "Tried to complete more than BATCH_PROCESSING_CAPACITY objects")
	}

	manager := commonProtocol.manager
	connection := packet.Sender()
	endpoint := connection.Endpoint()

	// * If anything fails, roll it all back
	transaction, err := manager.BeginTransaction()
	if err != nil {
		// TODO - Send more specific errors?
		return nil, nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
	}

	// * Does nothing once the transaction has been committed successfully
	defer transaction.Rollback(context.Background())

	errCode := database.LockObjectsByDataIDs(transaction, dataIDs)
	if errCode != nil {
		return nil, errCode
	}

	objectInfos, errCode := database.GetDataStoreObjectsAllInfoLatest(transaction, dataIDs)
	if errCode != nil {
		return nil, errCode
	}

	// * Simulates marking an object as uploaded to check for
	// * marking a duplicate ID
	seenIDs := make([]types.UInt64, 0, len(dataIDs))

	for _, dataID := range dataIDs {
		objectInfo, ok := objectInfos[dataID]
		if !ok {
			return nil, nex.NewError(nex.ResultCodes.DataStore.NotFound, "Object not found")
		}

		// * If 3 hours pass and the upload was not completed, object
		// * is removed. Simulating this removal by just bailing
		if time.Now().UTC().Sub(objectInfo.CreatedTime.Standard()) >= 3*time.Hour {
			return nil, nex.NewError(nex.ResultCodes.DataStore.NotFound, "Tried to complete object more than 3 hours after it was prepared")
		}

		if objectInfo.OwnerID != connection.PID() {
			return nil, nex.NewError(nex.ResultCodes.DataStore.PermissionDenied, "Tried to complete another users object")
		}

		if objectInfo.Uploaded || slices.Contains(seenIDs, dataID) {
			return nil, nex.NewError(nex.ResultCodes.DataStore.OperationNotAllowed, "Object has already been completed, or was given more than once")
		}

		seenIDs = append(seenIDs, dataID)
	}

	// * Note: The official servers do not seem to validate this against S3.
	// *       Because of this, we do not either. But it might be something
	// *       to add later if it becomes a problem

	if errCode := database.MarkObjectsUploaded(transaction, dataIDs); errCode != nil {
		return nil, errCode
	}

	if errCode := database.SendPostNotifications(transaction, manager, objectInfos, connection.PID()); errCode != nil {
		return nil, errCode
	}

	if err := transaction.Commit(context.Background()); err != nil {
		// TODO - Send more specific errors?
		return nil, nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
	}

	rmcResponse := nex.NewRMCSuccess(endpoint, nil)
	rmcResponse.ProtocolID = datastore.ProtocolID
	rmcResponse.MethodID = datastore.MethodCompletePostObjects
	rmcResponse.CallID = callID

	if commonProtocol.OnAfterCompletePostObjects != nil {
		go commonProtocol.OnAfterCompletePostObjects(packet, dataIDs)
	}

	return rmcResponse, nil
}
