package database

import (
	"context"

	"github.com/PretendoNetwork/nex-go/v2"
	common_globals "github.com/PretendoNetwork/nex-protocols-common-go/v2/globals"
	datastore_constants "github.com/PretendoNetwork/nex-protocols-go/v2/datastore/constants"
	datastore_types "github.com/PretendoNetwork/nex-protocols-go/v2/datastore/types"
	"github.com/jackc/pgx/v5"
)

func insertObjectRatingSlot(database common_globals.Database, dataID uint64, ratingInitParam datastore_types.DataStoreRatingInitParamWithSlot) *nex.Error {
	allowMultipleRatings := ratingInitParam.Param.Flag.HasFlag(datastore_constants.RatingFlagModifiable)
	roundNegatives := ratingInitParam.Param.Flag.HasFlag(datastore_constants.RatingFlagRoundMinus)
	disableSelfRating := ratingInitParam.Param.Flag.HasFlag(datastore_constants.RatingFlagDisableSelfRating)

	useMinimum := ratingInitParam.Param.InternalFlag.HasFlag(datastore_constants.RatingInternalFlagUseRangeMin)
	useMaximum := ratingInitParam.Param.InternalFlag.HasFlag(datastore_constants.RatingInternalFlagUseRangeMax)

	_, err := database.Exec(context.Background(), `INSERT INTO datastore.rating_slots (
		data_id,
		slot,
		raw_flags,
		raw_internal_flags,
		minimum_value,
		maximum_value,
		initial_value,
		total_value,
		lock_type,
		lock_period_duration,
		lock_period_hour,
		allow_multiple_ratings,
		round_negatives,
		disable_self_rating,
		use_minimum,
		use_maximum
	) VALUES (
		@data_id,
		@slot,
		@raw_flags,
		@raw_internal_flags,
		@minimum_value,
		@maximum_value,
		@initial_value,
		@initial_value,
		@lock_type,
		@lock_period_duration,
		@lock_period_hour,
		@allow_multiple_ratings,
		@round_negatives,
		@disable_self_rating,
		@use_minimum,
		@use_maximum
	) ON CONFLICT (data_id, slot) DO NOTHING`,
		pgx.StrictNamedArgs{
			"data_id":                dataID,
			"slot":                   ratingInitParam.Slot,
			"raw_flags":              ratingInitParam.Param.Flag,
			"raw_internal_flags":     ratingInitParam.Param.InternalFlag,
			"minimum_value":          ratingInitParam.Param.RangeMin,
			"maximum_value":          ratingInitParam.Param.RangeMax,
			"initial_value":          ratingInitParam.Param.InitialValue,
			"lock_type":              ratingInitParam.Param.LockType,
			"lock_period_duration":   ratingInitParam.Param.PeriodDuration,
			"lock_period_hour":       ratingInitParam.Param.PeriodHour,
			"allow_multiple_ratings": allowMultipleRatings,
			"round_negatives":        roundNegatives,
			"disable_self_rating":    disableSelfRating,
			"use_minimum":            useMinimum,
			"use_maximum":            useMaximum,
		})

	if err != nil {
		// TODO - Send more specific errors?
		return nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
	}

	return nil
}
