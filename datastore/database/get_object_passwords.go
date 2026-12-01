package database

import (
	"context"

	"github.com/PretendoNetwork/nex-go/v2"
	"github.com/PretendoNetwork/nex-go/v2/types"
	common_globals "github.com/PretendoNetwork/nex-protocols-common-go/v2/globals"
	datastore_types "github.com/PretendoNetwork/nex-protocols-go/v2/datastore/types"
	"github.com/jackc/pgx/v5"
)

// GetObjectPasswords returns the access/update passwords of each object, along
// with a result code determining if the password could be seen by the caller
func GetObjectPasswords(database common_globals.Database, caller types.PID, dataIDs types.List[types.UInt64]) (types.List[datastore_types.DataStorePasswordInfo], types.List[types.QResult], *nex.Error) {
	passwordInfos := types.NewList[datastore_types.DataStorePasswordInfo]()
	results := types.NewList[types.QResult]()

	if len(dataIDs) == 0 {
		return passwordInfos, results, nil
	}

	// * Return a row even if the data_id is invalid
	// * or if the caller is not the owner. Validated
	// * later
	rows, err := database.Query(context.Background(), `
		SELECT
			input.data_id,
			COALESCE(o.owner, 0) AS owner,
			COALESCE(o.access_password, 0) AS access_password,
			COALESCE(o.update_password, 0) AS update_password,
			CASE
				WHEN o.data_id IS NULL THEN @not_found::bigint -- data_id is invalid
				WHEN o.owner != @caller THEN @permission_denied::bigint -- caller does not own the object
				ELSE @success::bigint -- all is well
			END AS result_code
		FROM unnest(@data_ids::bigint[]) WITH ORDINALITY AS input(data_id, position)
		LEFT JOIN (
			datastore.objects o
			JOIN datastore.object_versions v ON v.data_id = o.data_id AND v.version = 1 AND v.completed = true
		) ON input.data_id = o.data_id AND o.deleted = false AND o.expiration_date > (CURRENT_TIMESTAMP AT TIME ZONE 'UTC') AND o.status NOT IN (1, 3, 4)
		ORDER BY input.position
	`, pgx.StrictNamedArgs{
		"not_found":         nex.ResultCodes.DataStore.NotFound,
		"caller":            caller,
		"permission_denied": nex.ResultCodes.DataStore.PermissionDenied,
		"success":           nex.ResultCodes.DataStore.Unknown, // * Used here to indicate a success
		"data_ids":          dataIDs,
	})
	if err != nil {
		return passwordInfos, results, nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
	}
	defer rows.Close()

	for rows.Next() {
		var dataID types.UInt64
		var owner types.PID
		var accessPassword types.UInt64
		var updatePassword types.UInt64
		var resultCode int

		err := rows.Scan(&dataID, &owner, &accessPassword, &updatePassword, &resultCode)
		if err != nil {
			return passwordInfos, results, nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
		}

		passwordInfo := datastore_types.NewDataStorePasswordInfo()

		var result types.QResult

		if resultCode == int(nex.ResultCodes.DataStore.Unknown) {
			result = types.NewQResultSuccess(nex.ResultCodes.DataStore.Unknown)
			passwordInfo.DataID = dataID
			passwordInfo.AccessPassword = accessPassword
			passwordInfo.UpdatePassword = updatePassword
		} else {
			result = types.NewQResultError(uint32(resultCode))
			passwordInfo.DataID = 0
			passwordInfo.AccessPassword = 0
			passwordInfo.UpdatePassword = 0
		}

		passwordInfos = append(passwordInfos, passwordInfo)
		results = append(results, result)
	}

	if err := rows.Err(); err != nil {
		return passwordInfos, results, nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
	}

	return passwordInfos, results, nil
}
