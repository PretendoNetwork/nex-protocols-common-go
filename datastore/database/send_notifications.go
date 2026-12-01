package database

import (
	"context"
	"fmt"

	"github.com/PretendoNetwork/nex-go/v2"
	"github.com/PretendoNetwork/nex-go/v2/types"
	common_globals "github.com/PretendoNetwork/nex-protocols-common-go/v2/globals"
	"github.com/jackc/pgx/v5"
)

// SendNotifications creates notifications for the objects recipients
func SendNotifications(database common_globals.Database, manager *common_globals.DataStoreManager, recipientIDs map[types.UInt64]types.List[types.PID], senderPID types.PID) *nex.Error {
	// * Flatten everything so Postgres can insert it all in one query
	notificationDataIDs := types.NewList[types.UInt64]()
	notificationRecipientIDs := types.NewList[types.PID]()

	for dataID, dataIDRecipientIDs := range recipientIDs {
		for _, recipientID := range dataIDRecipientIDs {
			notificationDataIDs = append(notificationDataIDs, dataID)
			notificationRecipientIDs = append(notificationRecipientIDs, recipientID)
		}
	}

	if len(notificationDataIDs) == 0 {
		return nil
	}

	// * This can technically result in a user getting multiple notifications
	// * at once, but it only returns the latest one which is what we actually need
	rows, err := database.Query(context.Background(), `
		WITH notifications AS (
			INSERT INTO datastore.notifications (
				data_id,
				recipient_id,
				sender_pid
			)
			SELECT DISTINCT n.data_id, n.recipient_id, @sender_pid::numeric
			FROM unnest(@data_ids::numeric[], @recipient_ids::numeric[]) AS n(data_id, recipient_id)
			ON CONFLICT (recipient_id, data_id) DO UPDATE SET
				id = nextval('datastore.notification_id_seq'),
				read = false,
				sender_pid = EXCLUDED.sender_pid,
				creation_date = (CURRENT_TIMESTAMP AT TIME ZONE 'UTC'),
				read_date = NULL
			RETURNING id, recipient_id
		)
		SELECT recipient_id, MAX(id)
		FROM notifications
		GROUP BY recipient_id
		ORDER BY recipient_id
	`, pgx.StrictNamedArgs{
		"data_ids":      notificationDataIDs,
		"recipient_ids": notificationRecipientIDs,
		"sender_pid":    senderPID,
	})
	if err != nil {
		// TODO - Send more specific errors?
		return nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
	}

	defer rows.Close()

	notifiedRecipientIDs := types.NewList[types.PID]()
	notificationIDs := types.NewList[types.UInt64]()

	for rows.Next() {
		var recipientID types.PID
		var notificationID types.UInt64

		if err := rows.Scan(&recipientID, &notificationID); err != nil {
			// TODO - Send more specific errors?
			return nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
		}

		notifiedRecipientIDs = append(notifiedRecipientIDs, recipientID)
		notificationIDs = append(notificationIDs, notificationID)
	}

	if err := rows.Err(); err != nil {
		// TODO - Send more specific errors?
		return nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
	}

	for i, recipientID := range notifiedRecipientIDs {
		key := fmt.Sprintf("%s/notifications/%020d.bin", manager.S3.KeyBase, recipientID)
		data := fmt.Sprintf("%d,%d,%d", notificationIDs[i], recipientID, manager.NotifyTimestamp)
		err := manager.S3.Manager.PutObject(manager.S3.Bucket, key, data)
		if err != nil {
			common_globals.Logger.Error(err.Error())
			return nex.NewError(nex.ResultCodes.DataStore.Unknown, "change_error")
		}
	}

	return nil
}
