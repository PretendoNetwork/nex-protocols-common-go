package database

import (
	"github.com/PretendoNetwork/nex-go/v2"
	"github.com/PretendoNetwork/nex-go/v2/types"
	database_types "github.com/PretendoNetwork/nex-protocols-common-go/v2/datastore/database/types"
	common_globals "github.com/PretendoNetwork/nex-protocols-common-go/v2/globals"
	datastore_constants "github.com/PretendoNetwork/nex-protocols-go/v2/datastore/constants"
)

// SendUpdateNotifications sends update notifications to the objects recipients if
// the object uses DATA_FLAG_USE_NOTIFICATION_ON_UPDATE
func SendUpdateNotifications(database common_globals.Database, manager *common_globals.DataStoreManager, objectInfos map[types.UInt64]database_types.DataStoreObjectAllInfoLatest, senderPID types.PID) *nex.Error {
	return sendObjectNotifications(database, manager, objectInfos, datastore_constants.DataFlagUseNotificationOnUpdate, senderPID)
}
