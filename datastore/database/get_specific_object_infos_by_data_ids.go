package database

import (
	"context"

	"github.com/PretendoNetwork/nex-go/v2"
	"github.com/PretendoNetwork/nex-go/v2/types"
	database_types "github.com/PretendoNetwork/nex-protocols-common-go/v2/datastore/database/types"
	common_globals "github.com/PretendoNetwork/nex-protocols-common-go/v2/globals"
	"github.com/jackc/pgx/v5"
)

// * Exists because GetSpecificMeta(V1) ignores stuff like deletion state,
// * access permissions, expiration, etc. so we need a dedicated function.
// * Only populates what those RMCs needs since it's bespoke

// GetSpecificObjectInfosByDataIDs returns the metadata for the latest versions of each object
// as used by GetSpecificMeta(V1). Exists because GetSpecificMeta(V1) ignores stuff like deletion
// state, access permissions, expiration, etc. so we need a dedicated function. Only populates
// what those RMCs needs since it's bespoke
func GetSpecificObjectInfosByDataIDs(database common_globals.Database, dataIDs types.List[types.UInt64]) ([]database_types.DataStoreObjectAllInfoLatest, *nex.Error) {
	objectInfos := make([]database_types.DataStoreObjectAllInfoLatest, 0, len(dataIDs))

	if len(dataIDs) == 0 {
		return objectInfos, nil
	}

	rows, err := database.Query(context.Background(), `
		SELECT
			o.data_id,
			o.owner,
			v.size,
			o.data_type,
			o.meta_binary,
			o.meta_binary IS NULL,
			o.raw_flags,
			v.version
		FROM datastore.objects o
		JOIN datastore.object_versions v ON v.data_id = o.data_id AND v.version = COALESCE((SELECT MAX(version) FROM datastore.object_versions WHERE data_id = o.data_id AND completed = true), 1)
		WHERE o.data_id = ANY(@data_ids::numeric[])
		ORDER BY o.data_id
	`, pgx.StrictNamedArgs{
		"data_ids": dataIDs,
	})
	if err != nil {
		// TODO - Send more specific errors?
		return nil, nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
	}

	defer rows.Close()

	for rows.Next() {
		var objectInfo database_types.DataStoreObjectAllInfoLatest

		err := rows.Scan(
			&objectInfo.DataID,
			&objectInfo.OwnerID,
			&objectInfo.Size,
			&objectInfo.DataType,
			&objectInfo.MetaBinary,
			&objectInfo.MetaBinaryIsNull,
			&objectInfo.Flag,
			&objectInfo.Version,
		)
		if err != nil {
			// TODO - Send more specific errors?
			return nil, nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
		}

		objectInfos = append(objectInfos, objectInfo)
	}

	if err := rows.Err(); err != nil {
		// TODO - Send more specific errors?
		return nil, nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
	}

	return objectInfos, nil
}
