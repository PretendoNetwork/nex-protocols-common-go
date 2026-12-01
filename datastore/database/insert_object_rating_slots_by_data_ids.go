package database

import (
	"context"

	"github.com/PretendoNetwork/nex-go/v2"
	"github.com/PretendoNetwork/nex-go/v2/types"
	common_globals "github.com/PretendoNetwork/nex-protocols-common-go/v2/globals"
	datastore_constants "github.com/PretendoNetwork/nex-protocols-go/v2/datastore/constants"
	datastore_types "github.com/PretendoNetwork/nex-protocols-go/v2/datastore/types"
	"github.com/jackc/pgx/v5"
)

// InsertObjectRatingSlotsByDataIDs inserts a rating slot for each of the objects.
// dataIDs and ratingInitParams are pairs (ratingInitParams[0] goes to dataIDs[0])
func InsertObjectRatingSlotsByDataIDs(database common_globals.Database, dataIDs types.List[types.UInt64], ratingInitParams types.List[datastore_types.DataStoreRatingInitParamWithSlot]) *nex.Error {
	if len(dataIDs) == 0 {
		return nil
	}

	slots := make([]types.Int8, 0, len(ratingInitParams))
	flags := make([]datastore_constants.RatingFlag, 0, len(ratingInitParams))
	internalFlags := make([]datastore_constants.RatingInternalFlag, 0, len(ratingInitParams))
	minimumValues := make([]types.Int32, 0, len(ratingInitParams))
	maximumValues := make([]types.Int32, 0, len(ratingInitParams))
	initialValues := make([]types.Int64, 0, len(ratingInitParams))
	lockTypes := make([]datastore_constants.RatingLockType, 0, len(ratingInitParams))
	lockPeriodDurations := make([]datastore_constants.RatingLockPeriodDay, 0, len(ratingInitParams))
	lockPeriodHours := make([]types.Int8, 0, len(ratingInitParams))

	for _, ratingInitParam := range ratingInitParams {
		slots = append(slots, ratingInitParam.Slot)
		flags = append(flags, ratingInitParam.Param.Flag)
		internalFlags = append(internalFlags, ratingInitParam.Param.InternalFlag)
		minimumValues = append(minimumValues, ratingInitParam.Param.RangeMin)
		maximumValues = append(maximumValues, ratingInitParam.Param.RangeMax)
		initialValues = append(initialValues, ratingInitParam.Param.InitialValue)
		lockTypes = append(lockTypes, ratingInitParam.Param.LockType)
		lockPeriodDurations = append(lockPeriodDurations, ratingInitParam.Param.PeriodDuration)
		lockPeriodHours = append(lockPeriodHours, ratingInitParam.Param.PeriodHour)
	}

	_, err := database.Exec(context.Background(), `
		INSERT INTO datastore.rating_slots (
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
		)
		SELECT
			s.data_id,
			s.slot,
			s.raw_flags,
			s.raw_internal_flags,
			s.minimum_value,
			s.maximum_value,
			s.initial_value,
			s.initial_value,
			s.lock_type,
			s.lock_period_duration,
			s.lock_period_hour,
			(s.raw_flags & @rating_flag_modifiable) != 0,
			(s.raw_flags & @rating_flag_round_minus) != 0,
			(s.raw_flags & @rating_flag_disable_self_rating) != 0,
			(s.raw_internal_flags & @rating_internal_flag_use_range_min) != 0,
			(s.raw_internal_flags & @rating_internal_flag_use_range_max) != 0
		FROM unnest(
			@data_ids::numeric[],
			@slots::smallint[],
			@raw_flags::smallint[],
			@raw_internal_flags::smallint[],
			@minimum_values::numeric[],
			@maximum_values::numeric[],
			@initial_values::numeric[],
			@lock_types::smallint[],
			@lock_period_durations::int[],
			@lock_period_hours::smallint[]
		) AS s(data_id, slot, raw_flags, raw_internal_flags, minimum_value, maximum_value, initial_value, lock_type, lock_period_duration, lock_period_hour)
		ORDER BY s.data_id, s.slot
	`, pgx.StrictNamedArgs{
		"data_ids":                           dataIDs,
		"slots":                              slots,
		"raw_flags":                          flags,
		"raw_internal_flags":                 internalFlags,
		"minimum_values":                     minimumValues,
		"maximum_values":                     maximumValues,
		"initial_values":                     initialValues,
		"lock_types":                         lockTypes,
		"lock_period_durations":              lockPeriodDurations,
		"lock_period_hours":                  lockPeriodHours,
		"rating_flag_modifiable":             datastore_constants.RatingFlagModifiable,
		"rating_flag_round_minus":            datastore_constants.RatingFlagRoundMinus,
		"rating_flag_disable_self_rating":    datastore_constants.RatingFlagDisableSelfRating,
		"rating_internal_flag_use_range_min": datastore_constants.RatingInternalFlagUseRangeMin,
		"rating_internal_flag_use_range_max": datastore_constants.RatingInternalFlagUseRangeMax,
	})
	if err != nil {
		// TODO - Send more specific errors?
		return nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
	}

	return nil
}
