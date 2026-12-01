package database

import (
	"context"
	"time"

	"github.com/PretendoNetwork/nex-go/v2"
	"github.com/PretendoNetwork/nex-go/v2/types"
	common_globals "github.com/PretendoNetwork/nex-protocols-common-go/v2/globals"
	datastore_types "github.com/PretendoNetwork/nex-protocols-go/v2/datastore/types"
	"github.com/jackc/pgx/v5"
)

// RateObjectSlotsByDataStoreRatingTargets rates the given slots with the given values
func RateObjectSlotsByDataStoreRatingTargets(database common_globals.Database, pid types.PID, targets types.List[datastore_types.DataStoreRatingTarget], ratingInfos types.List[datastore_types.DataStoreRatingInfo], ratingLogs types.List[datastore_types.DataStoreRatingLog]) *nex.Error {
	if len(targets) == 0 {
		return nil
	}

	dataIDs := make([]types.UInt64, 0, len(targets))
	slots := make([]types.UInt8, 0, len(targets))
	values := make([]types.Int32, 0, len(targets))
	totalValues := make([]types.Int64, 0, len(targets))
	ratingCounts := make([]types.UInt32, 0, len(targets))
	lockedUntils := make([]*time.Time, 0, len(targets))

	for i, target := range targets {
		dataIDs = append(dataIDs, target.DataID)
		slots = append(slots, target.Slot)
		values = append(values, ratingLogs[i].RatingValue)
		totalValues = append(totalValues, ratingInfos[i].TotalValue)
		ratingCounts = append(ratingCounts, ratingInfos[i].Count)

		if ratingLogs[i].LockExpirationTime.IsNever() {
			lockedUntils = append(lockedUntils, nil)
		} else {
			lockedUntil := ratingLogs[i].LockExpirationTime.Standard()
			lockedUntils = append(lockedUntils, &lockedUntil)
		}
	}

	_, err := database.Exec(context.Background(), `
		WITH
			ratings AS (
				SELECT *
				FROM unnest(
					@data_ids::numeric[],
					@slots::smallint[],
					@values::int[],
					@total_values::numeric[],
					@rating_counts::numeric[],
					@locked_untils::timestamp[]
				) WITH ORDINALITY AS r(data_id, slot, value, total_value, rating_count, locked_until, position)
			),
			latest AS (
				SELECT DISTINCT ON (data_id, slot) *
				FROM ratings
				ORDER BY data_id, slot, position DESC
			),
			rated_slots AS (
				UPDATE datastore.rating_slots rs
				SET
					total_value = l.total_value,
					rating_count = l.rating_count
				FROM latest l
				WHERE rs.data_id = l.data_id AND rs.slot = l.slot
			),
			history AS (
				INSERT INTO datastore.rating_history (
					data_id,
					slot,
					pid,
					value
				)
				SELECT data_id, slot, @pid, value
				FROM ratings
				ORDER BY position
			)
		INSERT INTO datastore.rating_logs (
			data_id,
			slot,
			pid,
			value,
			locked_until
		)
		SELECT data_id, slot, @pid, value, locked_until
		FROM latest
		ON CONFLICT (data_id, slot, pid) DO UPDATE SET
			value = EXCLUDED.value,
			locked_until = COALESCE(EXCLUDED.locked_until, datastore.rating_logs.locked_until),
			updated_at = (CURRENT_TIMESTAMP AT TIME ZONE 'UTC')
	`, pgx.StrictNamedArgs{
		"pid":           pid,
		"data_ids":      dataIDs,
		"slots":         slots,
		"values":        values,
		"total_values":  totalValues,
		"rating_counts": ratingCounts,
		"locked_untils": lockedUntils,
	})
	if err != nil {
		// TODO - Send more specific errors?
		return nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
	}

	return nil
}
