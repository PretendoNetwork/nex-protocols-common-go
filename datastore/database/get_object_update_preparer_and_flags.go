package database

import (
	"context"

	"github.com/PretendoNetwork/nex-go/v2"
	"github.com/PretendoNetwork/nex-go/v2/types"
	common_globals "github.com/PretendoNetwork/nex-protocols-common-go/v2/globals"
	datastore_constants "github.com/PretendoNetwork/nex-protocols-go/v2/datastore/constants"
	"github.com/jackc/pgx/v5"
)

// GetObjectUpdatePreparerAndFlags returns the user who prepared the object update for
// the given version, along with the flags used. The object is locked until the transaction ends
func GetObjectUpdatePreparerAndFlags(database common_globals.Database, dataID types.UInt64, version types.UInt32) (types.PID, datastore_constants.DataFlag, *nex.Error) {
	var preparer types.PID
	var flags datastore_constants.DataFlag

	err := database.QueryRow(context.Background(), `
		SELECT v.preparer, o.raw_flags
		FROM datastore.object_versions v
		JOIN datastore.objects o ON o.data_id = v.data_id
		WHERE v.data_id = @data_id AND v.version = @version AND v.version > 1 AND o.deleted = false
		FOR UPDATE OF o
	`, pgx.StrictNamedArgs{
		"data_id": dataID,
		"version": version,
	}).Scan(&preparer, &flags)

	if err != nil {
		if err == pgx.ErrNoRows {
			return preparer, flags, nex.NewError(nex.ResultCodes.DataStore.NotFound, err.Error())
		}

		// TODO - Send more specific errors?
		return preparer, flags, nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
	}

	return preparer, flags, nil
}
