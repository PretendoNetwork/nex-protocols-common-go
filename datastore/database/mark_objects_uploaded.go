package database

import (
	"context"
	"slices"

	"github.com/PretendoNetwork/nex-go/v2"
	"github.com/PretendoNetwork/nex-go/v2/types"
	common_globals "github.com/PretendoNetwork/nex-protocols-common-go/v2/globals"
	"github.com/jackc/pgx/v5"
)

// MarkObjectsUploaded marks the initial version of each object as completed
func MarkObjectsUploaded(database common_globals.Database, dataIDs types.List[types.UInt64]) *nex.Error {
	dataIDs = slices.Clone(dataIDs)

	slices.Sort(dataIDs)

	dataIDs = slices.Compact(dataIDs)

	result, err := database.Exec(context.Background(), `UPDATE datastore.object_versions SET completed = true WHERE data_id = ANY(@data_ids::numeric[]) AND version = 1`, pgx.StrictNamedArgs{
		"data_ids": dataIDs,
	})
	if err != nil {
		// TODO - Send more specific errors?
		return nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
	}

	if result.RowsAffected() != int64(len(dataIDs)) {
		return nex.NewError(nex.ResultCodes.DataStore.NotFound, "Object not found")
	}

	return nil
}
