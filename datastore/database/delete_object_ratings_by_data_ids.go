package database

import (
	"context"

	"github.com/PretendoNetwork/nex-go/v2"
	"github.com/PretendoNetwork/nex-go/v2/types"
	common_globals "github.com/PretendoNetwork/nex-protocols-common-go/v2/globals"
	"github.com/jackc/pgx/v5"
)

// DeleteObjectRatingsByDataIDs resets every rating slot for each of the objects
func DeleteObjectRatingsByDataIDs(database common_globals.Database, dataIDs types.List[types.UInt64]) *nex.Error {
	if len(dataIDs) == 0 {
		return nil
	}

	_, err := database.Exec(context.Background(), `
		WITH
			logs AS (
				DELETE FROM datastore.rating_logs WHERE data_id = ANY(@data_ids::numeric[])
			),
			history AS (
				UPDATE datastore.rating_history SET removed = true WHERE data_id = ANY(@data_ids::numeric[]) AND NOT removed
			)
		UPDATE datastore.rating_slots
		SET total_value = initial_value, rating_count = 0
		WHERE data_id = ANY(@data_ids::numeric[])
	`, pgx.StrictNamedArgs{
		"data_ids": dataIDs,
	})
	if err != nil {
		// TODO - Send more specific errors?
		return nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
	}

	return nil
}
