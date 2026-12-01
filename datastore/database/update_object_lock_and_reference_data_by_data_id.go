package database

import (
	"context"

	"github.com/PretendoNetwork/nex-go/v2"
	"github.com/PretendoNetwork/nex-go/v2/types"
	common_globals "github.com/PretendoNetwork/nex-protocols-common-go/v2/globals"
	"github.com/jackc/pgx/v5"
)

// UpdateObjectLockAndReferenceDataByDataID updates the objects read-lock ID
// and increments the objects reference count
func UpdateObjectLockAndReferenceDataByDataID(database common_globals.Database, dataID types.UInt64, lockID types.UInt32) *nex.Error {
	// * Objects that dont use DATA_FLAG_USE_READ_LOCK ignore lock IDs. Objects with
	// * DATA_FLAG_USE_READ_LOCK either get read-locked with the new ID, or have the
	// * old lock released if the "new" ID is 0. I know this looks weird, but it's how
	// * the real servers work
	// * https://nintendo.wiki/wiki/Nintendo_Network/NEX/Protocols/DataStoreProtocol#Object_Lock_ID
	result, err := database.Exec(context.Background(), `
		UPDATE datastore.objects
		SET
			lock_id = CASE
				WHEN use_read_lock = true THEN @lock_id
				ELSE lock_id
			END,
			reference_count = LEAST(reference_count + 1, 4294967295),
			last_reference_date = (CURRENT_TIMESTAMP AT TIME ZONE 'UTC'),
			expiration_date = CASE
				WHEN update_expiration_on_reference = true AND expiration_date != @permanent_date THEN (CURRENT_TIMESTAMP AT TIME ZONE 'UTC') + (expiration_days * INTERVAL '1 day')
				ELSE expiration_date
			END
		WHERE data_id=@data_id AND (use_read_lock = false OR COALESCE(lock_id, 0) = 0 OR @lock_id = 0 OR lock_id = @lock_id)
	`, pgx.StrictNamedArgs{
		"lock_id":        lockID,
		"data_id":        dataID,
		"permanent_date": types.NewPermanentDateTime(),
	})
	if err != nil {
		// TODO - Send more specific errors?
		return nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
	}

	// * The object was already found by the caller, so the only thing that can
	// * stop it from being updated is the lock
	if result.RowsAffected() == 0 {
		return nex.NewError(nex.ResultCodes.DataStore.AlreadyLocked, "change_error")
	}

	return nil
}
