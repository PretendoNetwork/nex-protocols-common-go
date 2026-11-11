package database

import (
	"context"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/PretendoNetwork/nex-go/v2"
	common_globals "github.com/PretendoNetwork/nex-protocols-common-go/v2/globals"
	datastore_constants "github.com/PretendoNetwork/nex-protocols-go/v2/datastore/constants"
	datastore_types "github.com/PretendoNetwork/nex-protocols-go/v2/datastore/types"
	"github.com/jackc/pgx/v5"
)

func UpdateObjectMetadataV1(database common_globals.Database, currentData datastore_types.DataStoreMetaInfo, newData datastore_types.DataStoreChangeMetaParamV1) *nex.Error {
	// * Do nothing if nothing to update
	if newData.ModifiesFlag == datastore_constants.ModificationFlagNone {
		return nil
	}

	// * Normally V1 just ignores flags for fields it doesn't support, but for
	// * some reason the real servers explictly rejects this one
	if newData.ModifiesFlag.HasFlag(datastore_constants.ModificationFlagDataType) {
		return nex.NewError(nex.ResultCodes.DataStore.InvalidArgument, "Tried to update an object using MODIFICATION_FLAG_DATA_TYPE with V1")
	}

	modifyName := newData.ModifiesFlag.HasFlag(datastore_constants.ModificationFlagName)
	modifyAccessPermission := newData.ModifiesFlag.HasFlag(datastore_constants.ModificationFlagAccessPermission)
	modifyUpdatePermission := newData.ModifiesFlag.HasFlag(datastore_constants.ModificationFlagUpdatePermission)
	modifyPeriod := newData.ModifiesFlag.HasFlag(datastore_constants.ModificationFlagPeriod)
	modifyMetaBinary := newData.ModifiesFlag.HasFlag(datastore_constants.ModificationFlagMetaBinary)
	modifyTags := newData.ModifiesFlag.HasFlag(datastore_constants.ModificationFlagTags)
	modifyUpdatedTime := newData.ModifiesFlag.HasFlag(datastore_constants.ModificationFlagUpdatedTime)

	if modifyName {
		if utf8.RuneCountInString(string(newData.Name)) > datastore_constants.MaxNameLength {
			return nex.NewError(nex.ResultCodes.DataStore.InvalidArgument, "Tried to update object with a name which is too long")
		}
	}

	if modifyAccessPermission {
		if newData.Permission.Permission > datastore_constants.PermissionSpecifiedFriend {
			return nex.NewError(nex.ResultCodes.DataStore.InvalidArgument, "Tried to update object with invalid access permission")
		}

		// TODO - Pokemon Bank does not validate this, was this added in a later NEX version? Keeping this around just in case, makes no sense to have this constant and not use it?
		/*
			if len(newData.Permission.RecipientIDs) > datastore_constants.DatastorePermissionRecipientIDsMax {
				return nex.NewError(nex.ResultCodes.DataStore.InvalidArgument, "Tried to update object with too many access recipient IDs")
			}
		*/

		if newData.Permission.Permission != datastore_constants.PermissionSpecified && newData.Permission.Permission != datastore_constants.PermissionSpecifiedFriend && len(newData.Permission.RecipientIDs) != 0 {
			return nex.NewError(nex.ResultCodes.DataStore.InvalidArgument, "Tried to update object with access recipient IDs on a permission which does not use them")
		}
	}

	if modifyUpdatePermission {
		if newData.DelPermission.Permission > datastore_constants.PermissionSpecifiedFriend {
			return nex.NewError(nex.ResultCodes.DataStore.InvalidArgument, "Tried to update object with invalid update permission")
		}

		// TODO - Pokemon Bank does not validate this, was this added in a later NEX version? Keeping this around just in case, makes no sense to have this constant and not use it?
		/*
			if len(newData.DelPermission.RecipientIDs) > datastore_constants.DatastorePermissionRecipientIDsMax {
				return nex.NewError(nex.ResultCodes.DataStore.InvalidArgument, "Tried to update object with too many update recipient IDs")
			}
		*/

		if newData.DelPermission.Permission != datastore_constants.PermissionSpecified && newData.DelPermission.Permission != datastore_constants.PermissionSpecifiedFriend && len(newData.DelPermission.RecipientIDs) != 0 {
			return nex.NewError(nex.ResultCodes.DataStore.InvalidArgument, "Tried to update object with update recipient IDs on a permission which does not use them")
		}
	}

	if modifyPeriod {
		// * Does not seem to be a constant in DataStore, so just inline it for now?
		// * A period of 0 is valid and just immediately expires the object
		if newData.Period > 365 {
			return nex.NewError(nex.ResultCodes.DataStore.InvalidArgument, "Tried to update object with invalid expiration days")
		}
	}

	if modifyMetaBinary {
		if len(newData.MetaBinary) > datastore_constants.MaxMetaBinSize {
			return nex.NewError(nex.ResultCodes.DataStore.InvalidArgument, "Tried to update object with a MetaBinary which is too long")
		}
	}

	if modifyTags {
		if len(newData.Tags) > int(datastore_constants.NumTagSlot) {
			return nex.NewError(nex.ResultCodes.DataStore.InvalidArgument, "Tried to update object with too many tags")
		}

		seenTags := make([]string, 0)
		for _, tag := range newData.Tags {
			if utf8.RuneCountInString(string(tag)) > datastore_constants.MaxTagLength {
				return nex.NewError(nex.ResultCodes.DataStore.InvalidArgument, "Tried to update object with a tag which is too long")
			}

			if strings.ContainsFunc(string(tag), unicode.IsControl) {
				return nex.NewError(nex.ResultCodes.DataStore.InvalidArgument, "Tried to update object with a tag containing control characters")
			}

			if slices.Contains(seenTags, string(tag)) {
				return nex.NewError(nex.ResultCodes.DataStore.InvalidArgument, "Tried to update object with duplicate tags")
			}

			seenTags = append(seenTags, string(tag))
		}
	}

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
