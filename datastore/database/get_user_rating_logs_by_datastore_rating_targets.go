package database

import (
	"context"

	"github.com/PretendoNetwork/nex-go/v2"
	"github.com/PretendoNetwork/nex-go/v2/types"
	common_globals "github.com/PretendoNetwork/nex-protocols-common-go/v2/globals"
	datastore_types "github.com/PretendoNetwork/nex-protocols-go/v2/datastore/types"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// GetUserRatingLogsByDataStoreRatingTargets returns all the target rating logs
// for the given user
func GetUserRatingLogsByDataStoreRatingTargets(database common_globals.Database, targets types.List[datastore_types.DataStoreRatingTarget], pid types.PID) (map[types.UInt64]map[types.UInt8]datastore_types.DataStoreRatingLog, *nex.Error) {
	ratingLogs := make(map[types.UInt64]map[types.UInt8]datastore_types.DataStoreRatingLog)
	dataIDs := make([]types.UInt64, 0, len(targets))
	slots := make([]types.UInt8, 0, len(targets))

	for _, target := range targets {
		if _, ok := ratingLogs[target.DataID]; !ok {
			ratingLogs[target.DataID] = make(map[types.UInt8]datastore_types.DataStoreRatingLog)
		}

		ratingLog := datastore_types.NewDataStoreRatingLog()
		ratingLog.PID = pid
		ratingLog.RatingValue = -1 // * Default value for when a rating does not exist

		ratingLogs[target.DataID][target.Slot] = ratingLog

		dataIDs = append(dataIDs, target.DataID)
		slots = append(slots, target.Slot)
	}

	if len(targets) == 0 {
		return ratingLogs, nil
	}

	rows, err := database.Query(context.Background(), `
		SELECT
			data_id,
			slot,
			value,
			locked_until
		FROM datastore.rating_logs
		WHERE pid = @pid AND (data_id, slot) IN (SELECT * FROM unnest(@data_ids::numeric[], @slots::smallint[]))
	`, pgx.StrictNamedArgs{
		"pid":      pid,
		"data_ids": dataIDs,
		"slots":    slots,
	})
	if err != nil {
		// TODO - Send more specific errors?
		return ratingLogs, nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
	}

	defer rows.Close()

	for rows.Next() {
		var dataID types.UInt64
		var slot types.UInt8
		var ratingValue pgtype.Int8
		var lockedUntil pgtype.Timestamp

		err := rows.Scan(&dataID, &slot, &ratingValue, &lockedUntil)
		if err != nil {
			// TODO - Send more specific errors?
			return ratingLogs, nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
		}

		ratingLog := ratingLogs[dataID][slot]

		if ratingValue.Valid {
			ratingLog.IsRated = true
			ratingLog.RatingValue = types.NewInt32(int32(ratingValue.Int64))

			if lockedUntil.Valid {
				ratingLog.LockExpirationTime.FromTimestamp(lockedUntil.Time.UTC())
			}
		}

		ratingLogs[dataID][slot] = ratingLog
	}

	if err := rows.Err(); err != nil {
		// TODO - Send more specific errors?
		return ratingLogs, nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
	}

	return ratingLogs, nil
}
