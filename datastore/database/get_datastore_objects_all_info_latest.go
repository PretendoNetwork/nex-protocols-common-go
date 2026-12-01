package database

import (
	"context"

	"github.com/PretendoNetwork/nex-go/v2"
	"github.com/PretendoNetwork/nex-go/v2/types"
	database_types "github.com/PretendoNetwork/nex-protocols-common-go/v2/datastore/database/types"
	common_globals "github.com/PretendoNetwork/nex-protocols-common-go/v2/globals"
	datastore_constants "github.com/PretendoNetwork/nex-protocols-go/v2/datastore/constants"
	datastore_types "github.com/PretendoNetwork/nex-protocols-go/v2/datastore/types"
	"github.com/jackc/pgx/v5"
)

// GetDataStoreObjectsAllInfoLatest returns all metadata, including internal, for the
// latest version of the objects
func GetDataStoreObjectsAllInfoLatest(database common_globals.Database, dataIDs types.List[types.UInt64]) (map[types.UInt64]database_types.DataStoreObjectAllInfoLatest, *nex.Error) {
	objectInfos := make(map[types.UInt64]database_types.DataStoreObjectAllInfoLatest, len(dataIDs))

	if len(dataIDs) == 0 {
		return objectInfos, nil
	}

	// * Each entry can potentially return up to 16 rows for itself
	// * since each row is a different rating slot. Kinda hacky maybe
	// * but it means single query
	rows, err := database.Query(context.Background(), `
		SELECT
			o.data_id,
			o.owner,
			o.name,
			o.data_type,
			o.meta_binary,
			o.meta_binary IS NULL,
			o.access_permission,
			o.access_permission_recipients,
			o.update_permission,
			o.update_permission_recipients,
			o.raw_flags,
			o.expiration_days,
			o.refer_data_id,
			o.tags,
			COALESCE(o.lock_id, 0),
			o.status,
			o.access_password,
			o.update_password,
			o.reference_count,
			o.creation_date,
			o.update_date,
			o.true_update_date,
			o.last_reference_date,
			o.expiration_date,
			COALESCE(s.slot, @invalid_persistence_slot_id),
			v.version,
			v.size,
			v.extra_data,
			v.preparer,
			v.completed,
			v.creation_date,
			r.slot IS NOT NULL AS has_rating_slot,
			COALESCE(r.slot, 0),
			COALESCE(r.total_value, 0),
			COALESCE(r.rating_count, 0),
			COALESCE(r.initial_value, 0),
			COALESCE(r.raw_flags, 0),
			COALESCE(r.raw_internal_flags, 0),
			COALESCE(r.lock_type, 0),
			COALESCE(r.minimum_value, 0),
			COALESCE(r.maximum_value, 0),
			COALESCE(r.lock_period_hour, 0),
			COALESCE(r.lock_period_duration, 0)
		FROM datastore.objects o
		JOIN datastore.object_versions v ON v.data_id = o.data_id AND v.version = COALESCE((SELECT MAX(version) FROM datastore.object_versions WHERE data_id = o.data_id AND completed = true), 1)
		LEFT JOIN datastore.persistence_slots s ON s.data_id = o.data_id
		LEFT JOIN datastore.rating_slots r ON r.data_id = o.data_id
		WHERE o.data_id = ANY(@data_ids::numeric[]) AND o.deleted = false
		ORDER BY o.data_id, r.slot
	`, pgx.StrictNamedArgs{
		"data_ids":                    dataIDs,
		"invalid_persistence_slot_id": datastore_constants.InvalidPersistenceSlotID,
	})
	if err != nil {
		// TODO - Send more specific errors?
		return objectInfos, nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
	}

	defer rows.Close()

	for rows.Next() {
		var objectInfo database_types.DataStoreObjectAllInfoLatest
		var hasRatingSlot bool
		rating := datastore_types.NewDataStoreRatingInfoWithSlot()
		ratingSettings := datastore_types.NewDataStoreRatingInitParamWithSlot()

		err := rows.Scan(
			&objectInfo.DataID,
			&objectInfo.OwnerID,
			&objectInfo.Name,
			&objectInfo.DataType,
			&objectInfo.MetaBinary,
			&objectInfo.MetaBinaryIsNull,
			&objectInfo.Permission.Permission,
			&objectInfo.Permission.RecipientIDs,
			&objectInfo.DelPermission.Permission,
			&objectInfo.DelPermission.RecipientIDs,
			&objectInfo.Flag,
			&objectInfo.Period,
			&objectInfo.ReferDataID,
			&objectInfo.Tags,
			&objectInfo.LockID,
			&objectInfo.Status,
			&objectInfo.AccessPassword,
			&objectInfo.UpdatePassword,
			&objectInfo.ReferredCnt,
			&objectInfo.CreatedTime,
			&objectInfo.UpdatedTime,
			&objectInfo.TrueUpdatedTime,
			&objectInfo.ReferredTime,
			&objectInfo.ExpireTime,
			&objectInfo.PersistenceSlotID,
			&objectInfo.Version,
			&objectInfo.Size,
			&objectInfo.ExtraData,
			&objectInfo.Preparer,
			&objectInfo.Uploaded,
			&objectInfo.VersionCreatedTime,
			&hasRatingSlot,
			&rating.Slot,
			&rating.Rating.TotalValue,
			&rating.Rating.Count,
			&rating.Rating.InitialValue,
			&ratingSettings.Param.Flag,
			&ratingSettings.Param.InternalFlag,
			&ratingSettings.Param.LockType,
			&ratingSettings.Param.RangeMin,
			&ratingSettings.Param.RangeMax,
			&ratingSettings.Param.PeriodHour,
			&ratingSettings.Param.PeriodDuration,
		)
		if err != nil {
			// TODO - Send more specific errors?
			return objectInfos, nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
		}

		// * Only the first row is used for metadata, every other
		// * other row is ratings, so pull it back out if needed
		if current, ok := objectInfos[objectInfo.DataID]; ok {
			objectInfo = current
		} else {
			objectInfo.Ratings = types.NewList[datastore_types.DataStoreRatingInfoWithSlot]()
			objectInfo.RatingSettings = types.NewList[datastore_types.DataStoreRatingInitParamWithSlot]()
		}

		if hasRatingSlot {
			ratingSettings.Slot = rating.Slot
			ratingSettings.Param.InitialValue = rating.Rating.InitialValue

			objectInfo.Ratings = append(objectInfo.Ratings, rating)
			objectInfo.RatingSettings = append(objectInfo.RatingSettings, ratingSettings)
		}

		objectInfos[objectInfo.DataID] = objectInfo
	}

	if err := rows.Err(); err != nil {
		// TODO - Send more specific errors?
		return objectInfos, nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
	}

	return objectInfos, nil
}
