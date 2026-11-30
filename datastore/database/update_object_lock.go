package database

import (
	"context"

	"github.com/PretendoNetwork/nex-go/v2"
	"github.com/PretendoNetwork/nex-go/v2/types"
	common_globals "github.com/PretendoNetwork/nex-protocols-common-go/v2/globals"
	"github.com/jackc/pgx/v5"
)

func UpdateObjectLock(database common_globals.Database, dataID types.UInt64, lockID types.UInt32) *nex.Error {
	var useReadLock bool
	var currentLockID types.UInt32

	err := database.QueryRow(context.Background(), `
		SELECT
			use_read_lock,
			COALESCE(lock_id, 0)
		FROM datastore.objects o
		JOIN datastore.object_versions v ON v.data_id = o.data_id AND v.version = 1
		WHERE o.data_id=@data_id AND o.deleted=false AND v.completed=true
	`, pgx.StrictNamedArgs{
		"data_id": dataID,
	}).Scan(&useReadLock, &currentLockID)

	if err != nil {
		if err == pgx.ErrNoRows {
			return nex.NewError(nex.ResultCodes.DataStore.NotFound, err.Error())
		}

		// TODO - Send more specific errors?
		return nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
	}

	// * Do nothing for objects without DATA_FLAG_USE_READ_LOCK set
	if !useReadLock {
		return nil
	}

	// * Wrong lock ID for a read-locked object
	if currentLockID != 0 && lockID != 0 && currentLockID != lockID {
		return nex.NewError(nex.ResultCodes.DataStore.AlreadyLocked, "change_error")
	}

	// * Either read-lock the object with the new lock ID, or release the lock
	// * if the provided lock ID is 0. I know this looks weird, but it's how
	// * the real servers work
	// * https://nintendo.wiki/wiki/Nintendo_Network/NEX/Protocols/DataStoreProtocol#Object_Lock_ID
	// *
	// * Checking the lock again in the query itself to try and reduce races
	result, err := database.Exec(context.Background(), `
		UPDATE datastore.objects
		SET lock_id = @lock_id
		WHERE data_id=@data_id AND (COALESCE(lock_id, 0) = 0 OR @lock_id = 0 OR lock_id = @lock_id)
	`, pgx.StrictNamedArgs{
		"lock_id": lockID,
		"data_id": dataID,
	})
	if err != nil {
		// TODO - Send more specific errors?
		return nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
	}

	if result.RowsAffected() == 0 {
		return nex.NewError(nex.ResultCodes.DataStore.AlreadyLocked, "change_error")
	}

	return nil
}
