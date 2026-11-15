package database

import (
	"github.com/PretendoNetwork/nex-go/v2"
	"github.com/PretendoNetwork/nex-go/v2/types"
	database_types "github.com/PretendoNetwork/nex-protocols-common-go/v2/datastore/database/types"
	common_globals "github.com/PretendoNetwork/nex-protocols-common-go/v2/globals"
	datastore_constants "github.com/PretendoNetwork/nex-protocols-go/v2/datastore/constants"
)

func sendObjectNotifications(database common_globals.Database, manager *common_globals.DataStoreManager, objectInfos map[types.UInt64]database_types.DataStoreObjectAllInfoLatest, flag datastore_constants.DataFlag, senderPID types.PID) *nex.Error {
	objectsToNotify := make(map[types.UInt64]database_types.DataStoreObjectAllInfoLatest, len(objectInfos))

	for dataID, objectInfo := range objectInfos {
		if objectInfo.Flag.HasFlag(flag) {
			objectsToNotify[dataID] = objectInfo
		}
	}

	if len(objectsToNotify) == 0 {
		return nil
	}

	recipientIDs, errCode := manager.GetNotificationRecipients(objectsToNotify)
	if errCode != nil {
		common_globals.Logger.Errorf("Error getting notification recipients: %s", errCode.Error())
		return errCode
	}

	if errCode := SendNotifications(database, manager, recipientIDs, senderPID); errCode != nil {
		common_globals.Logger.Errorf("Error sending notifications: %s", errCode.Error())
		return errCode
	}

	return nil
}
