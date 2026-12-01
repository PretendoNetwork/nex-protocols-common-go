package database

import (
	"context"

	"github.com/PretendoNetwork/nex-go/v2"
	"github.com/PretendoNetwork/nex-go/v2/types"
	common_globals "github.com/PretendoNetwork/nex-protocols-common-go/v2/globals"
	"github.com/jackc/pgx/v5"
)

// LockRatingSlotsByDataIDs locks all of the objects rating slots until the transaction ends
func LockRatingSlotsByDataIDs(database common_globals.Database, dataIDs types.List[types.UInt64]) *nex.Error {
	_, err := database.Exec(context.Background(), `
		SELECT 1
		FROM datastore.rating_slots
		WHERE data_id = ANY(@data_ids::numeric[])
		ORDER BY data_id, slot
		FOR UPDATE
	`, pgx.StrictNamedArgs{
		"data_ids": dataIDs,
	})
	if err != nil {
		// TODO - Send more specific errors?
		return nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
	}

	return nil
}
