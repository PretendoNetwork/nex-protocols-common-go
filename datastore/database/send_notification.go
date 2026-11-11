package database

import (
	"context"
	"fmt"

	"github.com/PretendoNetwork/nex-go/v2"
	"github.com/PretendoNetwork/nex-go/v2/types"
	common_globals "github.com/PretendoNetwork/nex-protocols-common-go/v2/globals"
	"github.com/jackc/pgx/v5"
)

func SendNotification(database common_globals.Database, manager *common_globals.DataStoreManager, dataID uint64, recipientID, senderPID types.PID) *nex.Error {
	var notificationID uint64

	err := database.QueryRow(context.Background(), `INSERT INTO datastore.notifications (
		data_id,
		recipient_id,
		sender_pid
	) VALUES (
		@data_id,
		@recipient_id,
		@sender_pid
	)
	ON CONFLICT (recipient_id, data_id) DO UPDATE SET
		id = nextval('datastore.notification_id_seq'),
		read = false,
		sender_pid = EXCLUDED.sender_pid,
		creation_date = (CURRENT_TIMESTAMP AT TIME ZONE 'UTC'),
		read_date = NULL
	RETURNING id`,
		pgx.StrictNamedArgs{
			"data_id":      dataID,
			"recipient_id": recipientID,
			"sender_pid":   senderPID,
		}).Scan(&notificationID)

	if err != nil {
		// TODO - Send more specific errors?
		return nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
	}

	key := fmt.Sprintf("%s/notifications/%020d.bin", manager.S3.KeyBase, recipientID)
	data := fmt.Sprintf("%d,%d,%d", notificationID, recipientID, manager.NotifyTimestamp)
	err = manager.S3.Manager.PutObject(manager.S3.Bucket, key, data)
	if err != nil {
		common_globals.Logger.Error(err.Error())
		return nex.NewError(nex.ResultCodes.DataStore.Unknown, "Failed to put notifier")
	}

	return nil
}
