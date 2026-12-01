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

// GetUserRatingLog returns a users rating log for the given slot on the given object
func GetUserRatingLog(database common_globals.Database, dataID types.UInt64, slot types.UInt8, pid types.PID) (datastore_types.DataStoreRatingLog, *nex.Error) {
	var ratingLog datastore_types.DataStoreRatingLog
	var ratingValue pgtype.Int8
	var lockedUntil pgtype.Timestamp

	ratingLog.PID = pid
	ratingLog.RatingValue = -1 // * Default value for when a rating does not exist

	err := database.QueryRow(context.Background(), `
		SELECT
			value,
			locked_until
		FROM datastore.rating_logs
		WHERE data_id = @data_id AND slot = @slot AND pid = @pid
	`, pgx.StrictNamedArgs{
		"data_id": dataID,
		"slot":    slot,
		"pid":     pid,
	}).Scan(&ratingValue, &lockedUntil)
	if err != nil {
		if err == pgx.ErrNoRows {
			// * This is valid, not everyone has ratings stored
			return ratingLog, nil
		}

		// TODO - Send more specific errors?
		return ratingLog, nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
	}

	if ratingValue.Valid {
		ratingLog.IsRated = true
		ratingLog.RatingValue = types.NewInt32(int32(ratingValue.Int64))

		if lockedUntil.Valid {
			ratingLog.LockExpirationTime.FromTimestamp(lockedUntil.Time.UTC())
		}
	}

	return ratingLog, nil
}
