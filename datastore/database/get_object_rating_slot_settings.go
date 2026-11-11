package database

import (
	"context"

	"github.com/PretendoNetwork/nex-go/v2"
	"github.com/PretendoNetwork/nex-go/v2/types"
	common_globals "github.com/PretendoNetwork/nex-protocols-common-go/v2/globals"
	datastore_types "github.com/PretendoNetwork/nex-protocols-go/v2/datastore/types"
	"github.com/jackc/pgx/v5"
)

// TODO - This is mostly a hack for right now, abusing an existing struct
func GetObjectRatingSlotSettings(database common_globals.Database, dataID types.UInt64, slot types.UInt8) (datastore_types.DataStoreRatingInitParam, *nex.Error) {
	var ratingSettings datastore_types.DataStoreRatingInitParam

	err := database.QueryRow(context.Background(), `
		SELECT
			raw_flags,
			raw_internal_flags,
			lock_type,
			initial_value,
			minimum_value,
			maximum_value,
			lock_period_hour,
			lock_period_duration
		FROM datastore.rating_slots
		WHERE data_id=@data_id AND slot=@slot
	`, pgx.StrictNamedArgs{
		"data_id": dataID,
		"slot":    slot,
	}).Scan(
		&ratingSettings.Flag,
		&ratingSettings.InternalFlag,
		&ratingSettings.LockType,
		&ratingSettings.InitialValue,
		&ratingSettings.RangeMin,
		&ratingSettings.RangeMax,
		&ratingSettings.PeriodHour,
		&ratingSettings.PeriodDuration,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return ratingSettings, nex.NewError(nex.ResultCodes.DataStore.InvalidArgument, err.Error())
		}

		// TODO - Send more specific errors?
		return ratingSettings, nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
	}

	return ratingSettings, nil
}
