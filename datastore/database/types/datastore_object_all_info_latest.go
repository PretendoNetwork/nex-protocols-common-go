package types

import (
	"github.com/PretendoNetwork/nex-go/v2/types"
	datastore_constants "github.com/PretendoNetwork/nex-protocols-go/v2/datastore/constants"
	datastore_types "github.com/PretendoNetwork/nex-protocols-go/v2/datastore/types"
)

// DataStoreObjectAllInfoLatest stores all the data about the most recent
// version of an object, as used by NEX
type DataStoreObjectAllInfoLatest struct {
	// * datastore.objects fields
	DataID           types.UInt64
	OwnerID          types.PID
	Name             types.String
	DataType         types.UInt16
	MetaBinary       types.QBuffer
	MetaBinaryIsNull bool
	Permission       datastore_types.DataStorePermission
	DelPermission    datastore_types.DataStorePermission
	Flag             datastore_constants.DataFlag
	Period           types.UInt16
	ReferDataID      types.UInt32
	Tags             types.List[types.String]
	LockID           types.UInt32
	Status           datastore_constants.DataStatus
	AccessPassword   types.UInt64
	UpdatePassword   types.UInt64
	ReferredCnt      types.UInt32
	CreatedTime      types.DateTime
	UpdatedTime      types.DateTime
	TrueUpdatedTime  types.DateTime
	ReferredTime     types.DateTime
	ExpireTime       types.DateTime

	// * datastore.persistence_slots fields.
	// * InvalidPersistenceSlotID if not in a slot
	PersistenceSlotID types.UInt16

	// * datastore.object_versions fields
	Version            types.UInt32
	Size               types.UInt32
	ExtraData          types.List[types.String]
	Preparer           types.PID
	Uploaded           bool
	VersionCreatedTime types.DateTime

	// * datastore.rating_slots fields
	Ratings        types.List[datastore_types.DataStoreRatingInfoWithSlot]
	RatingSettings types.List[datastore_types.DataStoreRatingInitParamWithSlot]
}

// MetaInfo returns a DataStoreMetaInfo for the given object data
func (objectInfo DataStoreObjectAllInfoLatest) MetaInfo() datastore_types.DataStoreMetaInfo {
	metaInfo := datastore_types.NewDataStoreMetaInfo()

	metaInfo.DataID = objectInfo.DataID
	metaInfo.OwnerID = objectInfo.OwnerID
	metaInfo.Size = objectInfo.Size
	metaInfo.Name = objectInfo.Name
	metaInfo.DataType = objectInfo.DataType
	metaInfo.MetaBinary = objectInfo.MetaBinary
	metaInfo.Permission = objectInfo.Permission
	metaInfo.DelPermission = objectInfo.DelPermission
	metaInfo.CreatedTime = objectInfo.CreatedTime
	metaInfo.UpdatedTime = objectInfo.UpdatedTime
	metaInfo.Period = objectInfo.Period
	metaInfo.Status = objectInfo.Status
	metaInfo.ReferredCnt = objectInfo.ReferredCnt
	metaInfo.ReferDataID = objectInfo.ReferDataID
	metaInfo.Flag = objectInfo.Flag
	metaInfo.ReferredTime = objectInfo.ReferredTime
	metaInfo.ExpireTime = objectInfo.ExpireTime
	metaInfo.Tags = objectInfo.Tags
	metaInfo.Ratings = objectInfo.Ratings

	return metaInfo
}

// MetaInfoWithResultOption returns a DataStoreMetaInfo for the given object data,
// omitting fields the client did not ask for
func (objectInfo DataStoreObjectAllInfoLatest) MetaInfoWithResultOption(resultOption datastore_constants.ResultFlag) datastore_types.DataStoreMetaInfo {
	metaInfo := objectInfo.MetaInfo()

	if !resultOption.HasFlag(datastore_constants.ResultFlagTags) {
		metaInfo.Tags = types.NewList[types.String]()
	}

	if !resultOption.HasFlag(datastore_constants.ResultFlagRatings) {
		metaInfo.Ratings = types.NewList[datastore_types.DataStoreRatingInfoWithSlot]()
	}

	if !resultOption.HasFlag(datastore_constants.ResultFlagMetaBinary) {
		metaInfo.MetaBinary = types.NewQBuffer(nil)
	}

	if !resultOption.HasFlag(datastore_constants.ResultFlagPermittedIDs) {
		metaInfo.Permission.RecipientIDs = types.NewList[types.PID]()
		metaInfo.DelPermission.RecipientIDs = types.NewList[types.PID]()
	}

	return metaInfo
}
