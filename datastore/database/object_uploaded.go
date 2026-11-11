package database

import (
	"context"

	"github.com/PretendoNetwork/nex-go/v2"
	"github.com/PretendoNetwork/nex-go/v2/types"
	common_globals "github.com/PretendoNetwork/nex-protocols-common-go/v2/globals"
	"github.com/jackc/pgx/v5"
)

// TODO - Add an optional flag to require DataFlagNeedCompletion being respected. Real servers seem to ignore it. See https://github.com/PretendoNetwork/swapdoodle/pull/1#issuecomment-4292881082 for details
func ObjectUploaded(database common_globals.Database, dataID types.UInt64) (bool, *nex.Error) {
	var uploaded bool

	err := database.QueryRow(context.Background(), `
		SELECT v.completed
		FROM datastore.objects o
		JOIN datastore.object_versions v ON v.data_id = o.data_id AND v.version = 1
		WHERE o.data_id=@data_id AND o.deleted=false
	`, pgx.StrictNamedArgs{
		"data_id": dataID,
	}).Scan(&uploaded)
	if err != nil {
		if err == pgx.ErrNoRows {
			return false, nex.NewError(nex.ResultCodes.DataStore.NotFound, err.Error())
		}

		// TODO - Send more specific errors?
		return false, nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
	}

	return uploaded, nil
}
