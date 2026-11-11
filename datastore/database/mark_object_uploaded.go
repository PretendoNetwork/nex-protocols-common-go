package database

import (
	"context"

	"github.com/PretendoNetwork/nex-go/v2"
	"github.com/PretendoNetwork/nex-go/v2/types"
	common_globals "github.com/PretendoNetwork/nex-protocols-common-go/v2/globals"
	"github.com/jackc/pgx/v5"
)

func MarkObjectUploaded(database common_globals.Database, dataID types.UInt64) *nex.Error {
	result, err := database.Exec(context.Background(), `UPDATE datastore.object_versions SET completed = true WHERE data_id=@data_id AND version = 1`, pgx.StrictNamedArgs{
		"data_id": dataID,
	})
	if err != nil {
		// TODO - Send more specific errors?
		return nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
	}

	if result.RowsAffected() == 0 {
		return nex.NewError(nex.ResultCodes.DataStore.NotFound, "change_error")
	}

	return nil
}
