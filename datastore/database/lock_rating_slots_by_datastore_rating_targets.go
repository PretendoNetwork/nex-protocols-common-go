package database

import (
	"context"

	"github.com/PretendoNetwork/nex-go/v2"
	"github.com/PretendoNetwork/nex-go/v2/types"
	common_globals "github.com/PretendoNetwork/nex-protocols-common-go/v2/globals"
	datastore_types "github.com/PretendoNetwork/nex-protocols-go/v2/datastore/types"
	"github.com/jackc/pgx/v5"
)

// LockRatingSlotsByDataStoreRatingTargets locks all of the objects rating slots until the transaction ends
func LockRatingSlotsByDataStoreRatingTargets(database common_globals.Database, targets types.List[datastore_types.DataStoreRatingTarget]) *nex.Error {
	dataIDs := make([]types.UInt64, 0, len(targets))
	slots := make([]types.UInt8, 0, len(targets))

	for _, target := range targets {
		dataIDs = append(dataIDs, target.DataID)
		slots = append(slots, target.Slot)
	}

	_, err := database.Exec(context.Background(), `
		SELECT 1
		FROM datastore.rating_slots
		WHERE (data_id, slot) IN (SELECT * FROM unnest(@data_ids::numeric[], @slots::smallint[]))
		ORDER BY data_id, slot
		FOR UPDATE
	`, pgx.StrictNamedArgs{
		"data_ids": dataIDs,
		"slots":    slots,
	})
	if err != nil {
		// TODO - Send more specific errors?
		return nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
	}

	return nil
}
