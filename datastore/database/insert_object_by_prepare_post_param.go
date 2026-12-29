package database

import (
	"context"
	"math/rand/v2"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/PretendoNetwork/nex-go/v2"
	"github.com/PretendoNetwork/nex-go/v2/types"
	common_globals "github.com/PretendoNetwork/nex-protocols-common-go/v2/globals"
	datastore_constants "github.com/PretendoNetwork/nex-protocols-go/v2/datastore/constants"
	datastore_types "github.com/PretendoNetwork/nex-protocols-go/v2/datastore/types"
	"github.com/jackc/pgx/v5"
)

// InsertObjectByPreparePostParam inserts a new object into the database
// and initializes all of its settings
func InsertObjectByPreparePostParam(database common_globals.Database, manager *common_globals.DataStoreManager, ownerPID types.PID, param datastore_types.DataStorePreparePostParam) (uint64, *nex.Error) {
	// * Max size is 10MiB.
	// * Does not seem to be a constant in DataStore, so just inline it for now?
	if param.Size > 0xA00000 {
		return 0, nex.NewError(nex.ResultCodes.DataStore.InvalidArgument, "Tried to upload object larger than 10MiB")
	}

	if utf8.RuneCountInString(string(param.Name)) > datastore_constants.MaxNameLength {
		return 0, nex.NewError(nex.ResultCodes.DataStore.InvalidArgument, "Tried to upload object with a name longer than MAX_NAME_LENGTH")
	}

	if param.DataType == types.UInt16(datastore_constants.InvalidDataType) {
		return 0, nex.NewError(nex.ResultCodes.DataStore.InvalidArgument, "Tried to upload object with invalid DataType")
	}

	if len(param.MetaBinary) > datastore_constants.MaxMetaBinSize {
		return 0, nex.NewError(nex.ResultCodes.DataStore.InvalidArgument, "Tried to upload object with a MetaBinary larger than MAX_META_BIN_SIZE")
	}

	if param.Permission.Permission > datastore_constants.PermissionSpecifiedFriend {
		return 0, nex.NewError(nex.ResultCodes.DataStore.InvalidArgument, "Tried to upload object with invalid access permission")
	}

	// TODO - Pokemon Bank does not validate this, was this added in a later NEX version? Keeping this around just in case, makes no sense to have this constant and not use it?
	/*
		if len(param.Permission.RecipientIDs) > datastore_constants.DatastorePermissionRecipientIDsMax {
			return 0, nex.NewError(nex.ResultCodes.DataStore.InvalidArgument, "Tried to upload object with more than DATASTORE_PERMISSION_RECIPIENT_IDS_MAX access recipient IDs")
		}
	*/

	if param.Permission.Permission != datastore_constants.PermissionSpecified && param.Permission.Permission != datastore_constants.PermissionSpecifiedFriend && len(param.Permission.RecipientIDs) != 0 {
		return 0, nex.NewError(nex.ResultCodes.DataStore.InvalidArgument, "Tried to upload object with access recipient IDs on a permission which does not use them")
	}

	if param.DelPermission.Permission > datastore_constants.PermissionSpecifiedFriend {
		return 0, nex.NewError(nex.ResultCodes.DataStore.InvalidArgument, "Tried to upload object with invalid update permission")
	}

	// TODO - Pokemon Bank does not validate this, was this added in a later NEX version? Keeping this around just in case, makes no sense to have this constant and not use it?
	/*
		if len(param.DelPermission.RecipientIDs) > datastore_constants.DatastorePermissionRecipientIDsMax {
			return 0, nex.NewError(nex.ResultCodes.DataStore.InvalidArgument, "Tried to upload object with more than DATASTORE_PERMISSION_RECIPIENT_IDS_MAX update recipient IDs")
		}
	*/

	if param.DelPermission.Permission != datastore_constants.PermissionSpecified && param.DelPermission.Permission != datastore_constants.PermissionSpecifiedFriend && len(param.DelPermission.RecipientIDs) != 0 {
		return 0, nex.NewError(nex.ResultCodes.DataStore.InvalidArgument, "Tried to upload object with update recipient IDs on a permission which does not use them")
	}

	if len(param.Tags) > int(datastore_constants.NumTagSlot) {
		return 0, nex.NewError(nex.ResultCodes.DataStore.InvalidArgument, "Tried to upload object with more than NUM_TAG_SLOT tags")
	}

	seenTags := make([]string, 0)
	for _, tag := range param.Tags {
		if utf8.RuneCountInString(string(tag)) > datastore_constants.MaxTagLength {
			return 0, nex.NewError(nex.ResultCodes.DataStore.InvalidArgument, "Tried to upload object with a tag longer than MAX_TAG_LENGTH")
		}

		if strings.ContainsFunc(string(tag), unicode.IsControl) {
			return 0, nex.NewError(nex.ResultCodes.DataStore.InvalidArgument, "Tried to upload object with a tag containing control characters")
		}

		if slices.Contains(seenTags, string(tag)) {
			return 0, nex.NewError(nex.ResultCodes.DataStore.InvalidArgument, "Tried to upload object with duplicate tags")
		}

		seenTags = append(seenTags, string(tag))
	}

	// * Does not seem to be a constant in DataStore, so just inline it for now?
	// * A period of 0 is valid and just immediately expires the object
	if param.Period > 365 {
		return 0, nex.NewError(nex.ResultCodes.DataStore.InvalidArgument, "Tried to upload object with invalid expiration days")
	}

	if len(param.RatingInitParams) > int(datastore_constants.NumRatingSlot) {
		return 0, nex.NewError(nex.ResultCodes.DataStore.InvalidArgument, "Tried to upload object with more than NUM_RATING_SLOT RatingInitParams")
	}

	seenRatingSlots := make([]int8, 0)
	for _, ratingInitParam := range param.RatingInitParams {
		errCode := ValidateRatingInitParam(ratingInitParam)
		if errCode != nil {
			return 0, errCode
		}

		if slices.Contains(seenRatingSlots, int8(ratingInitParam.Slot)) {
			return 0, nex.NewError(nex.ResultCodes.DataStore.OperationNotAllowed, "Tried to upload object with duplicate rating slot")
		}

		seenRatingSlots = append(seenRatingSlots, int8(ratingInitParam.Slot))
	}

	// * Slot IDs can only be between 0-15, and 0xFFFF. Despite it calling 0xFFFF
	// * "invalid", this actually indicates that the object does not use persistence
	if param.PersistenceInitParam.PersistenceSlotID > types.UInt16(datastore_constants.NumPersistenceSlot-1) &&
		param.PersistenceInitParam.PersistenceSlotID != types.UInt16(datastore_constants.InvalidPersistenceSlotID) {
		return 0, nex.NewError(nex.ResultCodes.DataStore.InvalidArgument, "Tried to upload object with an invalid persistence slot ID")
	}

	if err := manager.ValidateExtraData(param.ExtraData); err != nil {
		return 0, err
	}

	knownFlags := datastore_constants.DataFlagNeedReview | datastore_constants.DataFlagPeriodFromLastReferred | datastore_constants.DataFlagUseReadLock | datastore_constants.DataFlagUseNotificationOnPost | datastore_constants.DataFlagUseNotificationOnUpdate | datastore_constants.DataFlagNotUseFileServer | datastore_constants.DataFlagNeedCompletion

	// TODO - It IS possible this is wrong. This was checked on Pokemon Bank, which customizes DataStore, so "unknown flags" COULD be valid flags we don't understand in Bank. Need to check on a stock server
	if !manager.AllowUnknownObjectFlags && param.Flag&^knownFlags != 0 {
		return 0, nex.NewError(nex.ResultCodes.DataStore.InvalidArgument, "Tried to upload object with unknown flags")
	}

	needsReview := param.Flag.HasFlag(datastore_constants.DataFlagNeedReview)
	updateExpirationOnReference := param.Flag.HasFlag(datastore_constants.DataFlagPeriodFromLastReferred)
	useReadLock := param.Flag.HasFlag(datastore_constants.DataFlagUseReadLock)
	notifyAccessRecipientsOnCreation := param.Flag.HasFlag(datastore_constants.DataFlagUseNotificationOnPost)
	notifyAccessRecipientsOnUpdate := param.Flag.HasFlag(datastore_constants.DataFlagUseNotificationOnUpdate)
	notUseFileServer := param.Flag.HasFlag(datastore_constants.DataFlagNotUseFileServer)
	needUploadCompletion := param.Flag.HasFlag(datastore_constants.DataFlagNeedCompletion)

	status := datastore_constants.DataStatusNone
	if needsReview {
		status = datastore_constants.DataStatusPending
	}

	// * Objects which use the file server are never available until the
	// * upload has been completed. However objects which do not use the
	// * file server can be made available immediately, unless the flag
	// * DATA_FLAG_NEED_COMPLETION is set
	uploadCompleted := notUseFileServer && !needUploadCompletion

	// * These are always generated by the server.
	// * Only the object owner can request them.
	// * Using an objects password will bypass
	// * certain permission checks, do not give
	// * these out freely
	accessPassword := rand.Uint64()
	updatePassword := rand.Uint64()

	// * Persistent objects are set to never expire
	expirationDate := time.Now().UTC().Add(time.Duration(param.Period) * 24 * time.Hour)
	if param.PersistenceInitParam.PersistenceSlotID != types.UInt16(datastore_constants.InvalidPersistenceSlotID) {
		expirationDate = types.NewPermanentDateTime().Standard()
	}

	// * Flatten everything so Postgres can insert it all in one query
	ratingSlots := make([]types.Int8, 0, len(param.RatingInitParams))
	ratingFlags := make([]datastore_constants.RatingFlag, 0, len(param.RatingInitParams))
	ratingInternalFlags := make([]datastore_constants.RatingInternalFlag, 0, len(param.RatingInitParams))
	ratingMinimumValues := make([]types.Int32, 0, len(param.RatingInitParams))
	ratingMaximumValues := make([]types.Int32, 0, len(param.RatingInitParams))
	ratingInitialValues := make([]types.Int64, 0, len(param.RatingInitParams))
	ratingLockTypes := make([]datastore_constants.RatingLockType, 0, len(param.RatingInitParams))
	ratingLockPeriodDurations := make([]datastore_constants.RatingLockPeriodDay, 0, len(param.RatingInitParams))
	ratingLockPeriodHours := make([]types.Int8, 0, len(param.RatingInitParams))

	for _, ratingInitParam := range param.RatingInitParams {
		ratingSlots = append(ratingSlots, ratingInitParam.Slot)
		ratingFlags = append(ratingFlags, ratingInitParam.Param.Flag)
		ratingInternalFlags = append(ratingInternalFlags, ratingInitParam.Param.InternalFlag)
		ratingMinimumValues = append(ratingMinimumValues, ratingInitParam.Param.RangeMin)
		ratingMaximumValues = append(ratingMaximumValues, ratingInitParam.Param.RangeMax)
		ratingInitialValues = append(ratingInitialValues, ratingInitParam.Param.InitialValue)
		ratingLockTypes = append(ratingLockTypes, ratingInitParam.Param.LockType)
		ratingLockPeriodDurations = append(ratingLockPeriodDurations, ratingInitParam.Param.PeriodDuration)
		ratingLockPeriodHours = append(ratingLockPeriodHours, ratingInitParam.Param.PeriodHour)
	}

	var dataID uint64

	// * The object, its first version and its rating slots are inserted
	// * together. An empty MetaBinary is stored as NULL so that GetSpecificMeta
	// * can tell it apart from a MetaBinary that was later updated to have a
	// * size of 0
	// TODO - Ugly ass hacks man, we need to change the DB schema
	err := database.QueryRow(context.Background(), `WITH object AS (
		INSERT INTO datastore.objects (
			owner,
			name,
			data_type,
			meta_binary,
			access_permission,
			access_permission_recipients,
			update_permission,
			update_permission_recipients,
			raw_flags,
			expiration_days,
			refer_data_id,
			tags,
			persistence_slot_id,
			needs_review,
			update_expiration_on_reference,
			use_read_lock,
			notify_access_recipients_on_creation,
			notify_access_recipients_on_update,
			not_use_file_server,
			need_upload_completion,
			status,
			access_password,
			update_password,
			expiration_date
		) VALUES (
			@owner,
			@name,
			@data_type,
			NULLIF(@meta_binary, ''::bytea),
			@access_permission,
			@access_permission_recipients,
			@update_permission,
			@update_permission_recipients,
			@raw_flags,
			@expiration_days,
			@refer_data_id,
			ARRAY(SELECT tag FROM unnest(@tags::text[]) AS tag ORDER BY tag COLLATE "C"),
			@persistence_slot_id,
			@needs_review,
			@update_expiration_on_reference,
			@use_read_lock,
			@notify_access_recipients_on_creation,
			@notify_access_recipients_on_update,
			@not_use_file_server,
			@need_upload_completion,
			@status,
			@access_password,
			@update_password,
			@expiration_date
		) RETURNING data_id
	), ratings AS (
		INSERT INTO datastore.rating_slots (
			data_id,
			slot,
			raw_flags,
			raw_internal_flags,
			minimum_value,
			maximum_value,
			initial_value,
			total_value,
			lock_type,
			lock_period_duration,
			lock_period_hour,
			allow_multiple_ratings,
			round_negatives,
			disable_self_rating,
			use_minimum,
			use_maximum
		)
		SELECT
			object.data_id,
			r.slot,
			r.raw_flags,
			r.raw_internal_flags,
			r.minimum_value,
			r.maximum_value,
			r.initial_value,
			r.initial_value,
			r.lock_type,
			r.lock_period_duration,
			r.lock_period_hour,
			(r.raw_flags & @rating_flag_modifiable) != 0,
			(r.raw_flags & @rating_flag_round_minus) != 0,
			(r.raw_flags & @rating_flag_disable_self_rating) != 0,
			(r.raw_internal_flags & @rating_internal_flag_use_range_min) != 0,
			(r.raw_internal_flags & @rating_internal_flag_use_range_max) != 0
		FROM object, unnest(
			@rating_slots::smallint[],
			@rating_raw_flags::smallint[],
			@rating_raw_internal_flags::smallint[],
			@rating_minimum_values::numeric[],
			@rating_maximum_values::numeric[],
			@rating_initial_values::numeric[],
			@rating_lock_types::smallint[],
			@rating_lock_period_durations::int[],
			@rating_lock_period_hours::smallint[]
		) AS r(slot, raw_flags, raw_internal_flags, minimum_value, maximum_value, initial_value, lock_type, lock_period_duration, lock_period_hour)
	)
	INSERT INTO datastore.object_versions (
		data_id,
		version,
		size,
		extra_data,
		preparer,
		completed
	)
	SELECT data_id, 1, @size, @extra_data, @owner, @completed FROM object
	RETURNING data_id`,
		pgx.StrictNamedArgs{
			"owner":                                ownerPID,
			"name":                                 param.Name,
			"data_type":                            param.DataType,
			"meta_binary":                          param.MetaBinary,
			"access_permission":                    param.Permission.Permission,
			"access_permission_recipients":         param.Permission.RecipientIDs,
			"update_permission":                    param.DelPermission.Permission,
			"update_permission_recipients":         param.DelPermission.RecipientIDs,
			"raw_flags":                            param.Flag,
			"expiration_days":                      param.Period,
			"refer_data_id":                        param.ReferDataID,
			"tags":                                 param.Tags,
			"persistence_slot_id":                  param.PersistenceInitParam.PersistenceSlotID,
			"needs_review":                         needsReview,
			"update_expiration_on_reference":       updateExpirationOnReference,
			"use_read_lock":                        useReadLock,
			"notify_access_recipients_on_creation": notifyAccessRecipientsOnCreation,
			"notify_access_recipients_on_update":   notifyAccessRecipientsOnUpdate,
			"not_use_file_server":                  notUseFileServer,
			"need_upload_completion":               needUploadCompletion,
			"status":                               status,
			"access_password":                      accessPassword,
			"update_password":                      updatePassword,
			"expiration_date":                      expirationDate,
			"size":                                 param.Size,
			"extra_data":                           param.ExtraData,
			"completed":                            uploadCompleted,
			"rating_slots":                         ratingSlots,
			"rating_raw_flags":                     ratingFlags,
			"rating_raw_internal_flags":            ratingInternalFlags,
			"rating_minimum_values":                ratingMinimumValues,
			"rating_maximum_values":                ratingMaximumValues,
			"rating_initial_values":                ratingInitialValues,
			"rating_lock_types":                    ratingLockTypes,
			"rating_lock_period_durations":         ratingLockPeriodDurations,
			"rating_lock_period_hours":             ratingLockPeriodHours,
			"rating_flag_modifiable":               datastore_constants.RatingFlagModifiable,
			"rating_flag_round_minus":              datastore_constants.RatingFlagRoundMinus,
			"rating_flag_disable_self_rating":      datastore_constants.RatingFlagDisableSelfRating,
			"rating_internal_flag_use_range_min":   datastore_constants.RatingInternalFlagUseRangeMin,
			"rating_internal_flag_use_range_max":   datastore_constants.RatingInternalFlagUseRangeMax,
		}).Scan(&dataID)

	if err != nil {
		// TODO - Send more specific errors?
		return 0, nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
	}

	return dataID, nil
}
