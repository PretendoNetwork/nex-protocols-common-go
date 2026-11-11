package database

import (
	"context"

	"github.com/PretendoNetwork/nex-go/v2"
	"github.com/PretendoNetwork/nex-go/v2/types"
	common_globals "github.com/PretendoNetwork/nex-protocols-common-go/v2/globals"
	datastore_types "github.com/PretendoNetwork/nex-protocols-go/v2/datastore/types"
	"github.com/jackc/pgx/v5"
)

// * GetSpecificObjectInfoByDataID is only used by GetSpecificMeta(V1).
// * Has a dedicated function because those methods ignore things like
// * deletion state, access permissions, expiration, etc.
func GetSpecificObjectInfoByDataID(database common_globals.Database, dataID types.UInt64) (datastore_types.DataStoreMetaInfo, uint32, bool, *nex.Error) {
	var metaInfo datastore_types.DataStoreMetaInfo
	var version uint32
	var metaBinaryIsNull bool // * Currently the only way to check if the MetaBinary is empty when posted or not

	err := database.QueryRow(context.Background(), `
		SELECT
			o.data_id,
			owner,
			v.size,
			data_type,
			meta_binary,
			meta_binary IS NULL,
			raw_flags,
			v.version
		FROM datastore.objects o
		JOIN datastore.object_versions v ON v.data_id = o.data_id AND v.version = COALESCE((SELECT MAX(version) FROM datastore.object_versions WHERE data_id = o.data_id AND completed = true), 1)
		WHERE o.data_id=@data_id
	`, pgx.StrictNamedArgs{
		"data_id": dataID,
	}).Scan(
		&metaInfo.DataID,
		&metaInfo.OwnerID,
		&metaInfo.Size,
		&metaInfo.DataType,
		&metaInfo.MetaBinary,
		&metaBinaryIsNull,
		&metaInfo.Flag,
		&version,
	)

	if err != nil {
		if err == pgx.ErrNoRows {
			return metaInfo, version, metaBinaryIsNull, nex.NewError(nex.ResultCodes.DataStore.NotFound, err.Error())
		}

		// TODO - Send more specific errors?
		return metaInfo, version, metaBinaryIsNull, nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
	}

	return metaInfo, version, metaBinaryIsNull, nil
}
