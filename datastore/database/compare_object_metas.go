package database

import (
	"bytes"
	"slices"

	"github.com/PretendoNetwork/nex-go/v2"
	datastore_constants "github.com/PretendoNetwork/nex-protocols-go/v2/datastore/constants"
	datastore_types "github.com/PretendoNetwork/nex-protocols-go/v2/datastore/types"
)

func compareObjectMetas(currentData datastore_types.DataStoreMetaInfo, compareParam datastore_types.DataStoreChangeMetaCompareParam) *nex.Error {
	compareName := compareParam.ComparisonFlag.HasFlag(datastore_constants.ComparisonFlagName)
	compareAccessPermission := compareParam.ComparisonFlag.HasFlag(datastore_constants.ComparisonFlagAccessPermission)
	compareUpdatePermission := compareParam.ComparisonFlag.HasFlag(datastore_constants.ComparisonFlagUpdatePermission)
	comparePeriod := compareParam.ComparisonFlag.HasFlag(datastore_constants.ComparisonFlagPeriod)
	compareMetaBinary := compareParam.ComparisonFlag.HasFlag(datastore_constants.ComparisonFlagMetaBinary)
	compareTags := compareParam.ComparisonFlag.HasFlag(datastore_constants.ComparisonFlagTags)
	compareDataType := compareParam.ComparisonFlag.HasFlag(datastore_constants.ComparisonFlagDataType)
	compareReferredCount := compareParam.ComparisonFlag.HasFlag(datastore_constants.ComparisonFlagReferredCount)
	compareStatus := compareParam.ComparisonFlag.HasFlag(datastore_constants.ComparisonFlagStatus)

	if compareParam.ComparisonFlag == datastore_constants.ComparisonFlagAll {
		compareName = true
		compareAccessPermission = true
		compareUpdatePermission = true
		comparePeriod = true
		compareMetaBinary = true
		compareTags = true
		compareDataType = true
		compareReferredCount = true
		compareStatus = true
	}

	if compareName && currentData.Name != compareParam.Name {
		return nex.NewError(nex.ResultCodes.DataStore.ValueNotEqual, "currentData.Name does not match compareParam.Name")
	}

	if compareAccessPermission && (currentData.Permission.Permission != compareParam.Permission.Permission || !slices.Equal(currentData.Permission.RecipientIDs, compareParam.Permission.RecipientIDs)) {
		return nex.NewError(nex.ResultCodes.DataStore.ValueNotEqual, "currentData.Permission does not match compareParam.Permission")
	}

	if compareUpdatePermission && (currentData.DelPermission.Permission != compareParam.DelPermission.Permission || !slices.Equal(currentData.DelPermission.RecipientIDs, compareParam.DelPermission.RecipientIDs)) {
		return nex.NewError(nex.ResultCodes.DataStore.ValueNotEqual, "currentData.DelPermission does not match compareParam.DelPermission")
	}

	if comparePeriod && currentData.Period != compareParam.Period {
		return nex.NewError(nex.ResultCodes.DataStore.ValueNotEqual, "currentData.Period does not match compareParam.Period")
	}

	if compareMetaBinary && !bytes.Equal(currentData.MetaBinary, compareParam.MetaBinary) {
		return nex.NewError(nex.ResultCodes.DataStore.ValueNotEqual, "currentData.MetaBinary does not match compareParam.MetaBinary")
	}

	if compareTags {
		currentTags := slices.Sorted(slices.Values(currentData.Tags))
		compareTags := slices.Sorted(slices.Values(compareParam.Tags))

		if !slices.Equal(currentTags, compareTags) {
			return nex.NewError(nex.ResultCodes.DataStore.ValueNotEqual, "currentData.Tags does not match compareParam.Tags")
		}
	}

	if compareDataType && currentData.DataType != compareParam.DataType {
		return nex.NewError(nex.ResultCodes.DataStore.ValueNotEqual, "currentData.DataType does not match compareParam.DataType")
	}

	if compareReferredCount && currentData.ReferredCnt != compareParam.ReferredCnt {
		return nex.NewError(nex.ResultCodes.DataStore.ValueNotEqual, "currentData.ReferredCnt does not match compareParam.ReferredCnt")
	}

	if compareStatus && currentData.Status != compareParam.Status {
		return nex.NewError(nex.ResultCodes.DataStore.ValueNotEqual, "currentData.Status does not match compareParam.Status")
	}

	return nil
}
