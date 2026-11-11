package database

import (
	"context"

	"github.com/PretendoNetwork/nex-go/v2"
	"github.com/PretendoNetwork/nex-go/v2/types"
	common_globals "github.com/PretendoNetwork/nex-protocols-common-go/v2/globals"
	"github.com/jackc/pgx/v5"
)

func deleteObjectRatingsInTransaction(database common_globals.Database, dataID types.UInt64) *nex.Error {
	errCode := LockRatingSlotsByDataIDs(database, types.List[types.UInt64]{dataID})
	if errCode != nil {
		return errCode
	}

	_, err := database.Exec(context.Background(), `
		WITH
			logs AS (
				DELETE FROM datastore.rating_logs WHERE data_id=@data_id
			),
			history AS (
				UPDATE datastore.rating_history SET removed = true WHERE data_id=@data_id AND NOT removed
			)
		UPDATE datastore.rating_slots
		SET total_value = initial_value, rating_count = 0
		WHERE data_id=@data_id
	`, pgx.StrictNamedArgs{
		"data_id": dataID,
	})
	if err != nil {
		// TODO - Send more specific errors?
		return nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
	}

	// TODO - Do we care about result.RowsAffected() here?

	return nil
}
