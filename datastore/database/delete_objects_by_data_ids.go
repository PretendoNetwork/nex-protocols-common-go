package database

import (
	"context"

	"github.com/PretendoNetwork/nex-go/v2"
	"github.com/PretendoNetwork/nex-go/v2/types"
	common_globals "github.com/PretendoNetwork/nex-protocols-common-go/v2/globals"
	"github.com/jackc/pgx/v5"
)

// DeleteObjectsByDataIDs marks the given objects as deleted
func DeleteObjectsByDataIDs(database common_globals.Database, dataIDs types.List[types.UInt64]) *nex.Error {
	if len(dataIDs) == 0 {
		return nil
	}

	_, err := database.Exec(context.Background(), `UPDATE datastore.objects SET deleted = TRUE WHERE data_id = ANY(@data_ids::numeric[])`, pgx.StrictNamedArgs{
		"data_ids": dataIDs,
	})
	if err != nil {
		// TODO - Send more specific errors?
		return nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
	}

	return nil
}
