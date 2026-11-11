package database

import (
	"context"

	"github.com/PretendoNetwork/nex-go/v2"
	"github.com/PretendoNetwork/nex-go/v2/types"
	common_globals "github.com/PretendoNetwork/nex-protocols-common-go/v2/globals"
	datastore_types "github.com/PretendoNetwork/nex-protocols-go/v2/datastore/types"
	"github.com/jackc/pgx/v5"
)

func GetAccessObjectInfoByPersistenceTarget(database common_globals.Database, persistenceTarget datastore_types.DataStorePersistenceTarget) (datastore_types.DataStoreMetaInfo, types.UInt64, *nex.Error) {
	var dataID types.UInt64
	var metaInfo datastore_types.DataStoreMetaInfo // * Only used for error responses
	var accessPassword types.UInt64                // * Only used for error responses

	err := database.QueryRow(context.Background(),
		`SELECT data_id FROM datastore.persistence_slots WHERE pid=@pid AND slot=@slot`,
		pgx.StrictNamedArgs{
			"pid":  persistenceTarget.OwnerID,
			"slot": persistenceTarget.PersistenceSlotID,
		},
	).Scan(&dataID)

	if err != nil {
		if err == pgx.ErrNoRows {
			return metaInfo, accessPassword, nex.NewError(nex.ResultCodes.DataStore.NotFound, err.Error())
		}

		// TODO - Send more specific errors?
		return metaInfo, accessPassword, nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
	}

	return GetAccessObjectInfoByDataID(database, dataID)
}
