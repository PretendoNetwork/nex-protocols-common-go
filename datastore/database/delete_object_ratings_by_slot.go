package database

import (
	"context"

	"github.com/PretendoNetwork/nex-go/v2"
	"github.com/PretendoNetwork/nex-go/v2/types"
	common_globals "github.com/PretendoNetwork/nex-protocols-common-go/v2/globals"
	"github.com/jackc/pgx/v5"
)

// DeleteObjectRatingsBySlot resets a single rating slot for the object
func DeleteObjectRatingsBySlot(database common_globals.Database, dataID types.UInt64, slot types.UInt8) *nex.Error {
	result, err := database.Exec(context.Background(), `
		WITH
			logs AS (
				DELETE FROM datastore.rating_logs WHERE data_id=@data_id AND slot=@slot
			),
			history AS (
				UPDATE datastore.rating_history SET removed = true WHERE data_id=@data_id AND slot=@slot AND NOT removed
			)
		UPDATE datastore.rating_slots
		SET total_value = initial_value, rating_count = 0
		WHERE data_id=@data_id AND slot=@slot
	`, pgx.StrictNamedArgs{
		"data_id": dataID,
		"slot":    slot,
	})
	if err != nil {
		// TODO - Send more specific errors?
		return nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
	}

	if result.RowsAffected() == 0 {
		return nex.NewError(nex.ResultCodes.DataStore.InvalidArgument, "Rating slot not found")
	}

	return nil
}
