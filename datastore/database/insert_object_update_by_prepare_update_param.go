package database

import (
	"context"

	"github.com/PretendoNetwork/nex-go/v2"
	"github.com/PretendoNetwork/nex-go/v2/types"
	common_globals "github.com/PretendoNetwork/nex-protocols-common-go/v2/globals"
	datastore_types "github.com/PretendoNetwork/nex-protocols-go/v2/datastore/types"
	"github.com/jackc/pgx/v5"
)

// InsertObjectUpdateByPrepareUpdateParam creates a new pending object update
func InsertObjectUpdateByPrepareUpdateParam(transaction common_globals.Database, preparer types.PID, updateParam datastore_types.DataStorePrepareUpdateParam, currentData datastore_types.DataStoreMetaInfo) (types.UInt32, *nex.Error) {
	// * Unlike when creating an object, updating it has no size limit for some reason
	var version types.UInt32

	// * The next version is always sequential even if older versions aren't
	// * completed yet. Assumes the object is already locked
	err := transaction.QueryRow(context.Background(), `
		INSERT INTO datastore.object_versions (
			data_id,
			version,
			size,
			extra_data,
			preparer
		)
		SELECT
			data_id,
			MAX(version) + 1,
			@size,
			@extra_data,
			@preparer
		FROM datastore.object_versions
		WHERE data_id = @data_id
		GROUP BY data_id
		RETURNING version
	`, pgx.StrictNamedArgs{
		"data_id":    currentData.DataID,
		"size":       updateParam.Size,
		"extra_data": updateParam.ExtraData,
		"preparer":   preparer,
	}).Scan(&version)

	if err != nil {
		// TODO - Send more specific errors?
		return 0, nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
	}

	return version, nil
}
