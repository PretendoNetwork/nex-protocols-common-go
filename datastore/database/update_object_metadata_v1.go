package database

import (
	"context"
	"time"

	"github.com/PretendoNetwork/nex-go/v2"
	common_globals "github.com/PretendoNetwork/nex-protocols-common-go/v2/globals"
	datastore_constants "github.com/PretendoNetwork/nex-protocols-go/v2/datastore/constants"
	datastore_types "github.com/PretendoNetwork/nex-protocols-go/v2/datastore/types"
	"github.com/jackc/pgx/v5"
)

// UpdateObjectMetadataV1 updates the objects metadata
func UpdateObjectMetadataV1(database common_globals.Database, currentData datastore_types.DataStoreMetaInfo, newData datastore_types.DataStoreChangeMetaParamV1) *nex.Error {
	if errCode := ValidateChangeMetaParamV1(currentData, newData); errCode != nil {
		return errCode
	}

	// * Do nothing if nothing to update
	if newData.ModifiesFlag == datastore_constants.ModificationFlagNone {
		return nil
	}

	modifyName := newData.ModifiesFlag.HasFlag(datastore_constants.ModificationFlagName)
	modifyAccessPermission := newData.ModifiesFlag.HasFlag(datastore_constants.ModificationFlagAccessPermission)
	modifyUpdatePermission := newData.ModifiesFlag.HasFlag(datastore_constants.ModificationFlagUpdatePermission)
	modifyPeriod := newData.ModifiesFlag.HasFlag(datastore_constants.ModificationFlagPeriod)
	modifyMetaBinary := newData.ModifiesFlag.HasFlag(datastore_constants.ModificationFlagMetaBinary)
	modifyTags := newData.ModifiesFlag.HasFlag(datastore_constants.ModificationFlagTags)
	modifyUpdatedTime := newData.ModifiesFlag.HasFlag(datastore_constants.ModificationFlagUpdatedTime)

	// * This happens regardless of if DATA_FLAG_PERIOD_FROM_LAST_REFERRED
	// * is set or not. DATA_FLAG_PERIOD_FROM_LAST_REFERRED seems to only
	// * apply to PrepareGetObject (and related) and TouchObject
	day := 24 * time.Hour
	now := time.Now().UTC()

	// * Persisted objects don't get their expiration updated
	modifyExpirationDate := false
	var expirationDate time.Time

	if !currentData.ExpireTime.IsPermanentDateTime() {
		if modifyUpdatedTime && modifyPeriod {
			modifyExpirationDate = true
			expirationDate = now.Add(time.Duration(newData.Period) * day)
		} else if modifyUpdatedTime {
			modifyExpirationDate = true
			expirationDate = now.Add(time.Duration(currentData.Period) * day)
		} else if modifyPeriod {
			modifyExpirationDate = true
			expirationDate = currentData.UpdatedTime.Standard().UTC().Add(time.Duration(newData.Period) * day)
		}
	}

	_, err := database.Exec(context.Background(), `
		UPDATE datastore.objects SET
			true_update_date = @now,
			name = CASE WHEN @modify_name THEN @name ELSE name END,
			access_permission = CASE WHEN @modify_access_permission THEN @access_permission ELSE access_permission END,
			access_permission_recipients = CASE WHEN @modify_access_permission THEN @access_permission_recipients ELSE access_permission_recipients END,
			update_permission = CASE WHEN @modify_update_permission THEN @update_permission ELSE update_permission END,
			update_permission_recipients = CASE WHEN @modify_update_permission THEN @update_permission_recipients ELSE update_permission_recipients END,
			expiration_days = CASE WHEN @modify_period THEN @expiration_days ELSE expiration_days END,
			meta_binary = CASE WHEN @modify_meta_binary THEN @meta_binary ELSE meta_binary END,
			tags = CASE WHEN @modify_tags THEN ARRAY(SELECT tag FROM unnest(@tags::text[]) AS tag ORDER BY tag COLLATE "C") ELSE tags END,
			update_date = CASE WHEN @modify_updated_time THEN @now ELSE update_date END,
			expiration_date = CASE WHEN @modify_expiration_date THEN @expiration_date ELSE expiration_date END
		WHERE data_id = @data_id
	`, pgx.StrictNamedArgs{
		"data_id":                      currentData.DataID,
		"now":                          now,
		"modify_name":                  modifyName,
		"name":                         newData.Name,
		"modify_access_permission":     modifyAccessPermission,
		"access_permission":            newData.Permission.Permission,
		"access_permission_recipients": newData.Permission.RecipientIDs,
		"modify_update_permission":     modifyUpdatePermission,
		"update_permission":            newData.DelPermission.Permission,
		"update_permission_recipients": newData.DelPermission.RecipientIDs,
		"modify_period":                modifyPeriod,
		"expiration_days":              newData.Period,
		"modify_meta_binary":           modifyMetaBinary,
		"meta_binary":                  newData.MetaBinary,
		"modify_tags":                  modifyTags,
		"tags":                         newData.Tags,
		"modify_updated_time":          modifyUpdatedTime,
		"modify_expiration_date":       modifyExpirationDate,
		"expiration_date":              expirationDate,
	})
	if err != nil {
		return nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
	}

	return nil
}
