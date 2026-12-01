package database

import (
	"context"

	"github.com/PretendoNetwork/nex-go/v2"
	"github.com/PretendoNetwork/nex-go/v2/types"
	common_globals "github.com/PretendoNetwork/nex-protocols-common-go/v2/globals"
	datastore_types "github.com/PretendoNetwork/nex-protocols-go/v2/datastore/types"
	"github.com/jackc/pgx/v5"
)

// GetAccessObjectInfoAndVersionByPersistenceTarget returns all the information needed to check access
// rights for the object (metadata, access password, and latest version number)
func GetAccessObjectInfoAndVersionByPersistenceTarget(database common_globals.Database, persistenceTarget datastore_types.DataStorePersistenceTarget) (datastore_types.DataStoreMetaInfo, types.UInt64, uint32, *nex.Error) {
	var metaInfo datastore_types.DataStoreMetaInfo
	var accessPassword types.UInt64
	var version uint32

	// TODO - This is more specialized than GetDataStoreObjectsAllInfoLatest, but should we just use that instead? The data is nearly identical
	err := database.QueryRow(context.Background(), `
		SELECT
			o.data_id,
			owner,
			v.size,
			name,
			data_type,
			meta_binary,
			access_permission,
			access_permission_recipients,
			update_permission,
			update_permission_recipients,
			o.creation_date,
			update_date,
			expiration_days,
			status,
			reference_count,
			refer_data_id,
			raw_flags,
			last_reference_date,
			expiration_date,
			tags,
			access_password,
			v.version
		FROM datastore.persistence_slots ps
		JOIN datastore.objects o ON o.data_id = ps.data_id
		JOIN datastore.object_versions v ON v.data_id = o.data_id AND v.version = (SELECT MAX(version) FROM datastore.object_versions WHERE data_id = o.data_id AND completed = true)
		WHERE ps.pid=@pid AND ps.slot=@slot AND deleted=false AND expiration_date > (CURRENT_TIMESTAMP AT TIME ZONE 'UTC') AND status NOT IN (1, 3, 4)
		`, pgx.StrictNamedArgs{
		"pid":  persistenceTarget.OwnerID,
		"slot": persistenceTarget.PersistenceSlotID,
	}).Scan(
		&metaInfo.DataID,
		&metaInfo.OwnerID,
		&metaInfo.Size,
		&metaInfo.Name,
		&metaInfo.DataType,
		&metaInfo.MetaBinary,
		&metaInfo.Permission.Permission,
		&metaInfo.Permission.RecipientIDs,
		&metaInfo.DelPermission.Permission,
		&metaInfo.DelPermission.RecipientIDs,
		&metaInfo.CreatedTime,
		&metaInfo.UpdatedTime,
		&metaInfo.Period,
		&metaInfo.Status,
		&metaInfo.ReferredCnt,
		&metaInfo.ReferDataID,
		&metaInfo.Flag,
		&metaInfo.ReferredTime,
		&metaInfo.ExpireTime,
		&metaInfo.Tags,
		&accessPassword,
		&version,
	)

	if err != nil {
		if err == pgx.ErrNoRows {
			return metaInfo, accessPassword, version, nex.NewError(nex.ResultCodes.DataStore.NotFound, err.Error())
		}

		// TODO - Send more specific errors?
		return metaInfo, accessPassword, version, nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
	}

	return metaInfo, accessPassword, version, nil
}
