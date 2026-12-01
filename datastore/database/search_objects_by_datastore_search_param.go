package database

import (
	"context"
	"slices"

	"github.com/PretendoNetwork/nex-go/v2"
	"github.com/PretendoNetwork/nex-go/v2/types"
	common_globals "github.com/PretendoNetwork/nex-protocols-common-go/v2/globals"
	datastore_constants "github.com/PretendoNetwork/nex-protocols-go/v2/datastore/constants"
	datastore_types "github.com/PretendoNetwork/nex-protocols-go/v2/datastore/types"
	"github.com/jackc/pgx/v5"
)

// SearchObjectsByDataStoreSearchParam searches for objects matching the DataStoreSearchParam criteria
func SearchObjectsByDataStoreSearchParam(database common_globals.Database, manager *common_globals.DataStoreManager, callerPID types.PID, param datastore_types.DataStoreSearchParam, totalCountEnabled bool) (datastore_types.DataStoreSearchResult, *nex.Error) {
	pSearchResult := datastore_types.NewDataStoreSearchResult()

	errCode := validateSearchParam(callerPID, param)
	if errCode != nil {
		return pSearchResult, errCode
	}

	checkFriends := param.OwnerType == datastore_constants.SearchTargetFriend || slices.Contains([]datastore_constants.SearchType{
		datastore_constants.SearchTypeFriend,
		datastore_constants.SearchTypeReceivedSpecified,
		datastore_constants.SearchTypeReceived,
		datastore_constants.SearchTypePublicExcludeOwnAndFriends,
	}, param.SearchTarget)

	friendPIDs := make([]uint64, 0)
	if manager.GetUserFriendPIDsMulti != nil && checkFriends {
		// * Have to append here because gRPC will decode an empty list as nil
		// * and pgx handles a nil slice vs a non-nil empty slice differently
		friendPIDs = append(friendPIDs, manager.GetUserFriendPIDsMulti([]uint64{uint64(callerPID)})[uint64(callerPID)]...)
	}

	dataTypes := make([]types.UInt16, 0, len(param.DataTypes)+1)
	if param.DataType != types.UInt16(datastore_constants.InvalidDataType) {
		dataTypes = append(dataTypes, param.DataType)
	}

	dataTypes = append(dataTypes, param.DataTypes...)

	// * Only a certain number of results are actually counted
	useAnyOffset := uint64(param.ResultRange.Offset) == datastore_constants.ResultRangeAnyOffset
	offset := uint64(param.ResultRange.Offset)
	countedLimit := max(1000, offset+5*uint64(param.ResultRange.Length))

	if useAnyOffset {
		offset = 0
		countedLimit = 1000
	}

	var matchedCount uint64
	var dataIDs types.List[types.UInt64]

	err := database.QueryRow(context.Background(), `
		WITH matches AS (
			SELECT
				o.data_id,
				o.name,
				CASE @result_order_column::int -- Check which column is used to sort
					WHEN 0 THEN o.data_id
					WHEN 1 THEN v.size
					WHEN 3 THEN o.data_type
					WHEN 4 THEN o.reference_count
					WHEN 5 THEN extract(epoch FROM o.creation_date)
					WHEN 6 THEN extract(epoch FROM o.update_date)
					WHEN 7 THEN o.owner
					ELSE CASE -- Rating/rating average columns
						WHEN @result_order_column < 96 THEN r.total_value
						WHEN r.rating_count = 0 THEN 0
						ELSE (r.total_value - r.initial_value) / r.rating_count
					END
				END AS sort_column
			FROM datastore.objects o
			JOIN datastore.object_versions v ON v.data_id = o.data_id AND v.version = (SELECT MAX(version) FROM datastore.object_versions WHERE data_id = o.data_id AND completed = true)
			LEFT JOIN datastore.rating_slots r ON r.data_id = o.data_id AND r.slot = CASE
				WHEN @result_order_column BETWEEN 64 AND 79 THEN @result_order_column - 64 -- Ratings, total
				WHEN @result_order_column BETWEEN 96 AND 111 THEN @result_order_column - 96 -- Ratings, average
			END
			WHERE o.deleted = false AND o.expiration_date > (CURRENT_TIMESTAMP AT TIME ZONE 'UTC')
			AND CASE @search_target::int -- Check the SearchTarget
				-- Public objects
				WHEN 1 THEN o.access_permission = 0 AND o.status = 0

				-- Objects owned by the caller and set to PermissionFriend
				WHEN 2 THEN o.owner = @caller_pid AND o.access_permission = 1 AND o.status = 0

				-- Objects owned by the caller and set to PermissionSpecified
				WHEN 3 THEN o.owner = @caller_pid AND o.access_permission = 2 AND o.status = 0

				-- Objects owned by the caller and set to PermissionSpecifiedFriend
				WHEN 4 THEN o.owner = @caller_pid AND o.access_permission = 4 AND o.status = 0

				-- Objects owned by the caller and set to PermissionFriend, PermissionSpecified or PermissionSpecifiedFriend
				WHEN 5 THEN o.owner = @caller_pid AND o.access_permission IN (1, 2, 4) AND o.status = 0

				-- Objects owned by the friends of the caller and set to PermissionFriend
				WHEN 6 THEN o.owner = ANY(@friend_pids::numeric[]) AND o.access_permission = 1 AND o.status = 0

				-- Objects set to either PermissionSpecified or PermissionSpecifiedFriend and have the caller specified
				WHEN 7 THEN @caller_pid = ANY(o.access_permission_recipients) AND (o.access_permission = 2 OR (o.access_permission = 4 AND o.owner = ANY(@friend_pids::numeric[]))) AND o.status = 0

				-- Objects either owned by the friends of the caller and set to PermissionFriend, or objects set to either PermissionSpecified or PermissionSpecifiedFriend and have the caller specified
				WHEN 8 THEN ((@caller_pid = ANY(o.access_permission_recipients) AND (o.access_permission = 2 OR (o.access_permission = 4 AND o.owner = ANY(@friend_pids::numeric[])))) OR (o.owner = ANY(@friend_pids::numeric[]) AND o.access_permission = 1)) AND o.status = 0

				-- Private objects owned by the caller
				WHEN 9 THEN o.owner = @caller_pid AND o.access_permission = 3 AND o.status = 0

				-- Objects owned by the caller with DataStatusNone
				WHEN 10 THEN o.owner = @caller_pid AND o.status = 0

				-- Public objects that belong to anyone besides the owner and their friends
				WHEN 11 THEN o.access_permission = 0 AND o.owner != @caller_pid AND NOT o.owner = ANY(@friend_pids::numeric[]) AND o.status = 0

				-- Objects owned by the caller with DataStatusPending
				WHEN 12 THEN o.owner = @caller_pid AND o.status = 2

				-- Objects owned by the caller with DataStatusRejected
				WHEN 13 THEN o.owner = @caller_pid AND o.status = 5

				-- Objects owned by the caller with DataStatusNone, DataStatusPending or DataStatusRejected
				WHEN 14 THEN o.owner = @caller_pid AND o.status IN (0, 2, 5)
			END
			AND CASE @owner_type::int -- Check the OwnerType
				-- Objects owned by anyone if OwnerIDs is empty, or only those owned by OwnerIDs
				WHEN 0 THEN cardinality(@owner_ids::numeric[]) = 0 OR o.owner = ANY(@owner_ids::numeric[])

				-- Objects owned by friends of the caller
				WHEN 1 THEN o.owner = ANY(@friend_pids::numeric[])

				-- Objects by anyone except those in OwnerIDs
				WHEN 2 THEN NOT o.owner = ANY(@owner_ids::numeric[])
			END
			-- Objects which list DestinationIDs as recipients
			AND (@search_target IN (7, 8) OR cardinality(@destination_ids::numeric[]) = 0 OR (o.access_permission IN (2, 4) AND o.access_permission_recipients && @destination_ids::numeric[]))

			-- Filter DataTypes
			AND (cardinality(@data_types::int[]) = 0 OR o.data_type = ANY(@data_types::int[]))

			-- Creation/update timestamp filters
			AND (@created_after::timestamp IS NULL OR date_trunc('second', o.creation_date) >= @created_after::timestamp)
			AND (@created_before::timestamp IS NULL OR date_trunc('second', o.creation_date) <= @created_before::timestamp)
			AND (@updated_after::timestamp IS NULL OR date_trunc('second', o.update_date) >= @updated_after::timestamp)
			AND (@updated_before::timestamp IS NULL OR date_trunc('second', o.update_date) <= @updated_before::timestamp)

			-- Check ReferDataID
			AND (@refer_data_id = 0 OR o.refer_data_id = @refer_data_id)

			-- Check tags. Trailing spaces is ignored
			AND ARRAY(SELECT rtrim(tag, ' ') FROM unnest(o.tags) AS tag) @> ARRAY(SELECT rtrim(tag, ' ') FROM unnest(@tags::text[]) AS tag)

			-- Drop objects which dont have the rating column, if used
			AND (@result_order_column < 64 OR r.data_id IS NOT NULL)

			-- check MinimalRatingFrequency
			AND COALESCE(r.rating_count, 0) >= @minimal_rating_frequency
		)
		SELECT
			(SELECT count(*) FROM (SELECT 1 FROM matches LIMIT @counted_limit::bigint + 1) AS counted),
			ARRAY(
				SELECT data_id
				FROM matches
				ORDER BY
					CASE WHEN @use_any_offset THEN random() END, -- If ANY_OFFSET is used, shuffle the results randomly. Name is misleading and we cheat
					CASE WHEN @result_order = 0 THEN sort_column END ASC,
					CASE WHEN @result_order = 1 THEN sort_column END DESC,
					(CASE WHEN @result_order = 0 AND @result_order_column = 2 THEN name END) COLLATE datastore.search_name ASC,
					(CASE WHEN @result_order = 1 AND @result_order_column = 2 THEN name END) COLLATE datastore.search_name DESC,
					data_id
				OFFSET @offset
				LIMIT @limit
			)
	`, pgx.StrictNamedArgs{
		"caller_pid":               callerPID,
		"friend_pids":              friendPIDs,
		"search_target":            param.SearchTarget,
		"owner_type":               param.OwnerType,
		"owner_ids":                param.OwnerIDs,
		"destination_ids":          param.DestinationIDs,
		"data_types":               dataTypes,
		"created_after":            getSearchDateFilter(param.CreatedAfter),
		"created_before":           getSearchDateFilter(param.CreatedBefore),
		"updated_after":            getSearchDateFilter(param.UpdatedAfter),
		"updated_before":           getSearchDateFilter(param.UpdatedBefore),
		"refer_data_id":            param.ReferDataID,
		"tags":                     param.Tags,
		"result_order_column":      param.ResultOrderColumn,
		"result_order":             param.ResultOrder,
		"minimal_rating_frequency": param.MinimalRatingFrequency,
		"use_any_offset":           useAnyOffset,
		"offset":                   offset,
		"limit":                    param.ResultRange.Length,
		"counted_limit":            countedLimit,
	}).Scan(&matchedCount, &dataIDs)
	if err != nil {
		// TODO - Send more specific errors?
		return pSearchResult, nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
	}

	objectInfos, errCode := GetDataStoreObjectsAllInfoLatest(database, dataIDs)
	if errCode != nil {
		return pSearchResult, errCode
	}

	// * Permission recipients are never populated, for some reason
	resultOption := param.ResultOption &^ datastore_constants.ResultFlagPermittedIDs

	pSearchResult.Result = types.NewList[datastore_types.DataStoreMetaInfo]()
	for _, dataID := range dataIDs {
		if objectInfo, ok := objectInfos[dataID]; ok {
			pSearchResult.Result = append(pSearchResult.Result, objectInfo.MetaInfoWithResultOption(resultOption))
		}
	}

	if !totalCountEnabled {
		pSearchResult.TotalCount = 0
		pSearchResult.TotalCountType = datastore_constants.SearchResultTotalDisabled
	} else if matchedCount > countedLimit {
		pSearchResult.TotalCount = types.UInt32(countedLimit)
		pSearchResult.TotalCountType = datastore_constants.SearchResultTotalMinimum
	} else {
		pSearchResult.TotalCount = types.UInt32(matchedCount)
		pSearchResult.TotalCountType = datastore_constants.SearchResultTotalExact
	}

	return pSearchResult, nil
}
