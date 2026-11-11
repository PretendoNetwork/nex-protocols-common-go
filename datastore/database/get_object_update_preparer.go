package database

import (
	"context"

	"github.com/PretendoNetwork/nex-go/v2"
	"github.com/PretendoNetwork/nex-go/v2/types"
	common_globals "github.com/PretendoNetwork/nex-protocols-common-go/v2/globals"
	"github.com/jackc/pgx/v5"
)

func GetObjectUpdatePreparer(database common_globals.Database, dataID types.UInt64, version types.UInt32) (types.PID, *nex.Error) {
	var preparer types.PID

	err := database.QueryRow(context.Background(), `
		SELECT v.preparer
		FROM datastore.object_versions v
		JOIN datastore.objects o ON o.data_id = v.data_id
		WHERE v.data_id = @data_id AND v.version = @version AND v.version > 1 AND o.deleted = false
	`, pgx.StrictNamedArgs{
		"data_id": dataID,
		"version": version,
	}).Scan(&preparer)

	if err != nil {
		if err == pgx.ErrNoRows {
			return preparer, nex.NewError(nex.ResultCodes.DataStore.NotFound, err.Error())
		}

		// TODO - Send more specific errors?
		return preparer, nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
	}

	return preparer, nil
}
