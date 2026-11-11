package database

import (
	"context"
	"errors"
	"time"

	"github.com/PretendoNetwork/nex-go/v2"
	"github.com/PretendoNetwork/nex-go/v2/types"
	common_globals "github.com/PretendoNetwork/nex-protocols-common-go/v2/globals"
	datastore_constants "github.com/PretendoNetwork/nex-protocols-go/v2/datastore/constants"
	datastore_types "github.com/PretendoNetwork/nex-protocols-go/v2/datastore/types"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func rateObjectSlotInTransaction(database common_globals.Database, manager *common_globals.DataStoreManager, dataID types.UInt64, slot types.UInt8, pid types.PID, value types.Int32, settings datastore_types.DataStoreRatingInitParam) *nex.Error {
	// * Lock until the transaction ends
	_, err := database.Exec(context.Background(), `
		SELECT 1
		FROM datastore.rating_slots
		WHERE data_id = @data_id AND slot = @slot
		FOR UPDATE
	`, pgx.StrictNamedArgs{
		"data_id": dataID,
		"slot":    slot,
	})
	if err != nil {
		// TODO - Send more specific errors?
		return nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
	}

	// * Check this after the slot is locked otherwise multiple ratings from
	// * the same user at one time could both get past the lock
	if settings.LockType != datastore_constants.RatingLockNone {
		ratingLog, errCode := GetUserRatingLog(database, dataID, slot, pid)
		if errCode != nil {
			return errCode
		}

		if !ratingLog.LockExpirationTime.IsNever() && time.Now().UTC().Before(ratingLog.LockExpirationTime.Standard()) {
			return nex.NewError(nex.ResultCodes.DataStore.OperationNotAllowed, "change_error")
		}
	}

	_, err = database.Exec(context.Background(), `
		WITH
			previous AS (
				SELECT h.value
				FROM datastore.rating_history h
				JOIN datastore.rating_slots rs ON rs.data_id = h.data_id AND rs.slot = h.slot
				WHERE h.data_id = @data_id AND h.slot = @slot AND h.pid = @pid AND NOT h.removed AND rs.allow_multiple_ratings
				ORDER BY h.id DESC
				LIMIT 1
			),
			rated_slot AS (
				UPDATE datastore.rating_slots rs
				SET
					total_value = CASE
						WHEN rs.round_negatives THEN GREATEST(rs.total_value - COALESCE((SELECT value FROM previous), 0) + @value, 0)
						ELSE rs.total_value - COALESCE((SELECT value FROM previous), 0) + @value
					END,
					rating_count = rs.rating_count + CASE WHEN EXISTS (SELECT 1 FROM previous) THEN 0 ELSE 1 END
				WHERE rs.data_id = @data_id AND rs.slot = @slot
				RETURNING rs.data_id, rs.slot
			),
			history AS (
				INSERT INTO datastore.rating_history (
					data_id,
					slot,
					pid,
					value
				)
				SELECT data_id, slot, @pid, @value FROM rated_slot
			)
		INSERT INTO datastore.rating_logs (
			data_id,
			slot,
			pid,
			value
		)
		SELECT data_id, slot, @pid, @value FROM rated_slot
		ON CONFLICT (data_id, slot, pid) DO UPDATE SET
			value = EXCLUDED.value,
			updated_at = (CURRENT_TIMESTAMP AT TIME ZONE 'UTC')
	`, pgx.StrictNamedArgs{
		"data_id": dataID,
		"slot":    slot,
		"pid":     pid,
		"value":   value,
	})

	if err != nil {
		// * 23514 is check_violation
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23514" {
			return nex.NewError(nex.ResultCodes.PythonCore.Exception, "Rating would overflow past max int64")
		}

		// TODO - Send more specific errors?
		return nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
	}

	if settings.LockType != datastore_constants.RatingLockNone {
		return LockUserRatings(database, manager, dataID, slot, pid, settings)
	}

	return nil
}
