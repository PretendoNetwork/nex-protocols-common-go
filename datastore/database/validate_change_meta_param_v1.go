package database

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/PretendoNetwork/nex-go/v2"
	datastore_constants "github.com/PretendoNetwork/nex-protocols-go/v2/datastore/constants"
	datastore_types "github.com/PretendoNetwork/nex-protocols-go/v2/datastore/types"
)

// ValidateChangeMetaParamV1 ensures the DataStoreChangeMetaParamV1 is valid for the DataStoreMetaInfo
func ValidateChangeMetaParamV1(currentData datastore_types.DataStoreMetaInfo, newData datastore_types.DataStoreChangeMetaParamV1) *nex.Error {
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

	return nil
}
