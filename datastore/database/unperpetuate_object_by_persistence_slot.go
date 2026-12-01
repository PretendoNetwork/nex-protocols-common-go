package database

import (
	"context"
	"time"

	"github.com/PretendoNetwork/nex-go/v2"
	"github.com/PretendoNetwork/nex-go/v2/types"
	common_globals "github.com/PretendoNetwork/nex-protocols-common-go/v2/globals"
	"github.com/jackc/pgx/v5"
)

// UnperpetuateObjectByPersistenceSlot clears the users given persistence slot
func UnperpetuateObjectByPersistenceSlot(database common_globals.Database, ownerPID types.PID, slot types.UInt16, deleteObject types.Bool) *nex.Error {
	result, err := database.Exec(context.Background(), `
		WITH old_object AS (
			DELETE FROM datastore.persistence_slots s
			USING datastore.objects o
			WHERE s.pid=@pid AND s.slot=@slot AND o.data_id = s.data_id AND o.deleted=false
			RETURNING s.data_id
		)
		UPDATE datastore.objects
		SET
			deleted = CASE WHEN @delete_object THEN true ELSE deleted END,
			expiration_date = CASE WHEN @delete_object THEN expiration_date ELSE @update_date::timestamp + (expiration_days * INTERVAL '1 day') END,
			update_date = CASE WHEN @delete_object THEN update_date ELSE @update_date END,
			true_update_date = CASE WHEN @delete_object THEN true_update_date ELSE @update_date END
		WHERE data_id IN (SELECT data_id FROM old_object)
	`, pgx.StrictNamedArgs{
		"pid":           ownerPID,
		"slot":          slot,
		"delete_object": deleteObject,
		"update_date":   time.Now().UTC(),
	})
	if err != nil {
		// TODO - Send more specific errors?
		return nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
	}

	// * The slot was empty
	if result.RowsAffected() == 0 {
		return nex.NewError(nex.ResultCodes.DataStore.NotFound, "change_error")
	}

	return nil
}
