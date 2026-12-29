package database

import (
	"context"
	"time"

	"github.com/PretendoNetwork/nex-go/v2"
	"github.com/PretendoNetwork/nex-go/v2/types"
	database_types "github.com/PretendoNetwork/nex-protocols-common-go/v2/datastore/database/types"
	common_globals "github.com/PretendoNetwork/nex-protocols-common-go/v2/globals"
	datastore_constants "github.com/PretendoNetwork/nex-protocols-go/v2/datastore/constants"
	"github.com/jackc/pgx/v5"
)

// UpdateObjectsMetadataByModificationFlags updates each of the objects metadatas.
// Only the fields set by modificationFlags are updated
func UpdateObjectsMetadataByModificationFlags(database common_globals.Database, objectInfos map[types.UInt64]database_types.DataStoreObjectAllInfoLatest, modificationFlags map[types.UInt64]datastore_constants.ModificationFlag, now time.Time) *nex.Error {
	if len(modificationFlags) == 0 {
		return nil
	}

	dataIDs := types.NewList[types.UInt64]()
	modifiesFlags := make([]datastore_constants.ModificationFlag, 0, len(modificationFlags))
	names := types.NewList[types.String]()
	accessPermissions := make([]datastore_constants.Permission, 0, len(modificationFlags))
	updatePermissions := make([]datastore_constants.Permission, 0, len(modificationFlags))
	expirationDays := types.NewList[types.UInt16]()
	metaBinaries := types.NewList[types.QBuffer]()
	dataTypes := types.NewList[types.UInt16]()
	referenceCounts := types.NewList[types.UInt32]()
	statuses := make([]datastore_constants.DataStatus, 0, len(modificationFlags))

	// * Postgres cant handle "jagged" multidimensional arrays, every
	// * dimension must have the same number of elements. So we have to
	// * flatten all of these down into a 1D slice first. The "counts"
	// * slices are used to track offsets into the 1D slices
	accessRecipientIDs := types.NewList[types.PID]()
	accessRecipientCounts := make([]int, 0, len(modificationFlags))
	updateRecipientIDs := types.NewList[types.PID]()
	updateRecipientCounts := make([]int, 0, len(modificationFlags))
	tags := types.NewList[types.String]()
	tagCounts := make([]int, 0, len(modificationFlags))

	for dataID, modifiesFlag := range modificationFlags {
		objectInfo := objectInfos[dataID]

		dataIDs = append(dataIDs, dataID)
		modifiesFlags = append(modifiesFlags, modifiesFlag)
		names = append(names, objectInfo.Name)
		accessPermissions = append(accessPermissions, objectInfo.Permission.Permission)
		updatePermissions = append(updatePermissions, objectInfo.DelPermission.Permission)
		expirationDays = append(expirationDays, objectInfo.Period)
		metaBinaries = append(metaBinaries, objectInfo.MetaBinary)
		dataTypes = append(dataTypes, objectInfo.DataType)
		referenceCounts = append(referenceCounts, objectInfo.ReferredCnt)
		statuses = append(statuses, objectInfo.Status)

		accessRecipientIDs = append(accessRecipientIDs, objectInfo.Permission.RecipientIDs...)
		accessRecipientCounts = append(accessRecipientCounts, len(objectInfo.Permission.RecipientIDs))
		updateRecipientIDs = append(updateRecipientIDs, objectInfo.DelPermission.RecipientIDs...)
		updateRecipientCounts = append(updateRecipientCounts, len(objectInfo.DelPermission.RecipientIDs))
		tags = append(tags, objectInfo.Tags...)
		tagCounts = append(tagCounts, len(objectInfo.Tags))
	}

	_, err := database.Exec(context.Background(), `
		WITH changes AS (
			SELECT
				c.*,
				-- Use the counts slices to pull out the offsets of the objects data in the 1D slices
				SUM(c.access_recipient_count) OVER (ORDER BY c.position) - c.access_recipient_count + 1 AS access_recipient_offset_start,
				SUM(c.access_recipient_count) OVER (ORDER BY c.position) AS access_recipient_offset_end,
				SUM(c.update_recipient_count) OVER (ORDER BY c.position) - c.update_recipient_count + 1 AS update_recipient_offset_start,
				SUM(c.update_recipient_count) OVER (ORDER BY c.position) AS update_recipient_offset_end,
				SUM(c.tag_count) OVER (ORDER BY c.position) - c.tag_count + 1 AS tag_offset_start,
				SUM(c.tag_count) OVER (ORDER BY c.position) AS tag_offset_end
			FROM unnest(
				@data_ids::numeric[],
				@modifies_flags::bigint[],
				@names::text[],
				@access_permissions::smallint[],
				@access_recipient_counts::int[],
				@update_permissions::smallint[],
				@update_recipient_counts::int[],
				@expiration_days::int[],
				@meta_binaries::bytea[],
				@tag_counts::int[],
				@data_types::int[],
				@reference_counts::numeric[],
				@statuses::smallint[]
			) WITH ORDINALITY AS c(
				data_id,
				modifies_flag,
				name,
				access_permission,
				access_recipient_count,
				update_permission,
				update_recipient_count,
				expiration_days,
				meta_binary,
				tag_count,
				data_type,
				reference_count,
				status,
				position
			)
		)
		UPDATE datastore.objects o SET
			true_update_date = @now,
			name = CASE WHEN (c.modifies_flag & @modification_flag_name) != 0 THEN c.name ELSE o.name END,
			access_permission = CASE WHEN (c.modifies_flag & @modification_flag_access_permission) != 0 THEN c.access_permission ELSE o.access_permission END,
			access_permission_recipients = CASE WHEN (c.modifies_flag & @modification_flag_access_permission) != 0 THEN (@access_recipient_ids::numeric[])[c.access_recipient_offset_start : c.access_recipient_offset_end] ELSE o.access_permission_recipients END,
			update_permission = CASE WHEN (c.modifies_flag & @modification_flag_update_permission) != 0 THEN c.update_permission ELSE o.update_permission END,
			update_permission_recipients = CASE WHEN (c.modifies_flag & @modification_flag_update_permission) != 0 THEN (@update_recipient_ids::numeric[])[c.update_recipient_offset_start : c.update_recipient_offset_end] ELSE o.update_permission_recipients END,
			expiration_days = CASE WHEN (c.modifies_flag & @modification_flag_period) != 0 THEN c.expiration_days ELSE o.expiration_days END,
			meta_binary = CASE WHEN (c.modifies_flag & @modification_flag_meta_binary) != 0 THEN c.meta_binary ELSE o.meta_binary END,
			tags = CASE WHEN (c.modifies_flag & @modification_flag_tags) != 0 THEN ARRAY(SELECT tag FROM unnest((@tags::text[])[c.tag_offset_start : c.tag_offset_end]) AS tag ORDER BY tag COLLATE "C") ELSE o.tags END,
			update_date = CASE WHEN (c.modifies_flag & @modification_flag_updated_time) != 0 THEN @now ELSE o.update_date END,
			data_type = CASE WHEN (c.modifies_flag & @modification_flag_data_type) != 0 THEN c.data_type ELSE o.data_type END,
			reference_count = CASE WHEN (c.modifies_flag & @modification_flag_referred_count) != 0 THEN c.reference_count ELSE o.reference_count END,
			status = CASE WHEN (c.modifies_flag & @modification_flag_status) != 0 THEN c.status ELSE o.status END,
			-- This happens regardless of if DATA_FLAG_PERIOD_FROM_LAST_REFERRED
			-- is set or not. DATA_FLAG_PERIOD_FROM_LAST_REFERRED seems to only
			-- apply to PrepareGetObject (and related) and TouchObject.
			-- Persisted objects don't get their expiration updated
			expiration_date = CASE
				WHEN o.expiration_date = @permanent_datetime THEN o.expiration_date
				WHEN (c.modifies_flag & @modification_flag_updated_time) != 0 THEN @now + (c.expiration_days * INTERVAL '1 day')
				WHEN (c.modifies_flag & @modification_flag_period) != 0 THEN o.update_date + (c.expiration_days * INTERVAL '1 day')
				ELSE o.expiration_date
			END
		FROM changes c
		WHERE o.data_id = c.data_id
	`, pgx.StrictNamedArgs{
		"now":                                 now,
		"data_ids":                            dataIDs,
		"modifies_flags":                      modifiesFlags,
		"names":                               names,
		"access_permissions":                  accessPermissions,
		"access_recipient_ids":                accessRecipientIDs,
		"access_recipient_counts":             accessRecipientCounts,
		"update_permissions":                  updatePermissions,
		"update_recipient_ids":                updateRecipientIDs,
		"update_recipient_counts":             updateRecipientCounts,
		"expiration_days":                     expirationDays,
		"meta_binaries":                       metaBinaries,
		"tags":                                tags,
		"tag_counts":                          tagCounts,
		"data_types":                          dataTypes,
		"reference_counts":                    referenceCounts,
		"statuses":                            statuses,
		"permanent_datetime":                  types.NewPermanentDateTime(),
		"modification_flag_name":              datastore_constants.ModificationFlagName,
		"modification_flag_access_permission": datastore_constants.ModificationFlagAccessPermission,
		"modification_flag_update_permission": datastore_constants.ModificationFlagUpdatePermission,
		"modification_flag_period":            datastore_constants.ModificationFlagPeriod,
		"modification_flag_meta_binary":       datastore_constants.ModificationFlagMetaBinary,
		"modification_flag_tags":              datastore_constants.ModificationFlagTags,
		"modification_flag_updated_time":      datastore_constants.ModificationFlagUpdatedTime,
		"modification_flag_data_type":         datastore_constants.ModificationFlagDataType,
		"modification_flag_referred_count":    datastore_constants.ModificationFlagReferredCount,
		"modification_flag_status":            datastore_constants.ModificationFlagStatus,
	})
	if err != nil {
		// TODO - Send more specific errors?
		return nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
	}

	return nil
}
