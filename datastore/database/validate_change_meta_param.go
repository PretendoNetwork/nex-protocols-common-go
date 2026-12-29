package database

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/PretendoNetwork/nex-go/v2"
	"github.com/PretendoNetwork/nex-go/v2/types"
	common_globals "github.com/PretendoNetwork/nex-protocols-common-go/v2/globals"
	datastore_constants "github.com/PretendoNetwork/nex-protocols-go/v2/datastore/constants"
	datastore_types "github.com/PretendoNetwork/nex-protocols-go/v2/datastore/types"
)

// ValidateChangeMetaParam ensures the DataStoreChangeMetaParam is valid for the DataStoreMetaInfo
func ValidateChangeMetaParam(manager *common_globals.DataStoreManager, currentData datastore_types.DataStoreMetaInfo, newData datastore_types.DataStoreChangeMetaParam) *nex.Error {
	// * Do nothing if nothing to update, besides the comparison
	if newData.ModifiesFlag == datastore_constants.ModificationFlagNone {
		return compareObjectMetas(currentData, newData.CompareParam)
	}

	modifyName := newData.ModifiesFlag.HasFlag(datastore_constants.ModificationFlagName)
	modifyAccessPermission := newData.ModifiesFlag.HasFlag(datastore_constants.ModificationFlagAccessPermission)
	modifyUpdatePermission := newData.ModifiesFlag.HasFlag(datastore_constants.ModificationFlagUpdatePermission)
	modifyPeriod := newData.ModifiesFlag.HasFlag(datastore_constants.ModificationFlagPeriod)
	modifyMetaBinary := newData.ModifiesFlag.HasFlag(datastore_constants.ModificationFlagMetaBinary)
	modifyTags := newData.ModifiesFlag.HasFlag(datastore_constants.ModificationFlagTags)
	modifyDataType := newData.ModifiesFlag.HasFlag(datastore_constants.ModificationFlagDataType)
	modifyStatus := newData.ModifiesFlag.HasFlag(datastore_constants.ModificationFlagStatus)

	if modifyName {
		if utf8.RuneCountInString(string(newData.Name)) > datastore_constants.MaxNameLength {
			return nex.NewError(nex.ResultCodes.DataStore.InvalidArgument, "Tried to update object with a name longer than MAX_NAME_LENGTH")
		}
	}

	if modifyAccessPermission {
		if newData.Permission.Permission > datastore_constants.PermissionSpecifiedFriend {
			return nex.NewError(nex.ResultCodes.DataStore.InvalidArgument, "Tried to update object with invalid access permission")
		}

		// TODO - Pokemon Bank does not validate this, was this added in a later NEX version? Keeping this around just in case, makes no sense to have this constant and not use it?
		/*
			if len(newData.Permission.RecipientIDs) > datastore_constants.DatastorePermissionRecipientIDsMax {
				return nex.NewError(nex.ResultCodes.DataStore.InvalidArgument, "Tried to update object with more than DATASTORE_PERMISSION_RECIPIENT_IDS_MAX access recipient IDs")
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
				return nex.NewError(nex.ResultCodes.DataStore.InvalidArgument, "Tried to update object with more than DATASTORE_PERMISSION_RECIPIENT_IDS_MAX update recipient IDs")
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
			return nex.NewError(nex.ResultCodes.DataStore.InvalidArgument, "Tried to update object with a MetaBinary larger than MAX_META_BIN_SIZE")
		}
	}

	if modifyTags {
		if len(newData.Tags) > int(datastore_constants.NumTagSlot) {
			return nex.NewError(nex.ResultCodes.DataStore.InvalidArgument, "Tried to update object with more than NUM_TAG_SLOT tags")
		}

		seenTags := make([]string, 0)
		for _, tag := range newData.Tags {
			if utf8.RuneCountInString(string(tag)) > datastore_constants.MaxTagLength {
				return nex.NewError(nex.ResultCodes.DataStore.InvalidArgument, "Tried to update object with a tag longer than MAX_TAG_LENGTH")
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

	if modifyDataType {
		if newData.DataType == types.UInt16(datastore_constants.InvalidDataType) {
			return nex.NewError(nex.ResultCodes.DataStore.InvalidArgument, "Tried to update object with invalid DataType")
		}
	}

	if modifyStatus {
		// * Statuses 1, 3 and 4 seem to exist but have no known names.
		// * Servers accept them, but no client (not even the owner) can
		// * ever interact with the objects again when set
		if newData.Status > datastore_constants.DataStatusRejected {
			return nex.NewError(nex.ResultCodes.DataStore.InvalidArgument, "Tried to update object with an unknown status")
		}

		// * Unofficial behaviour, but I see no reason to implement
		// * unless we know a client needs it. Allowing the status
		// * to be updated would mean owners could bypass review checks
		// * by setting the status to DataStatusNone
		if !manager.AllowUnsafeObjectStatusUpdates && currentData.Status != datastore_constants.DataStatusNone {
			return nex.NewError(nex.ResultCodes.DataStore.Unknown, "Tried to update the status of an object which is not DataStatusNone")
		}
	}

	// * Only compare after the new values are check for validity
	if errCode := compareObjectMetas(currentData, newData.CompareParam); errCode != nil {
		return errCode
	}

	return nil
}
