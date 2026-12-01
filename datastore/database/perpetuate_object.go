package database

import (
	"context"
	"time"

	"github.com/PretendoNetwork/nex-go/v2"
	"github.com/PretendoNetwork/nex-go/v2/types"
	common_globals "github.com/PretendoNetwork/nex-protocols-common-go/v2/globals"
	"github.com/jackc/pgx/v5"
)

// PerpetuateObject puts an object into a users persistence slot
func PerpetuateObject(database common_globals.Database, ownerPID types.PID, slot types.UInt16, dataID uint64, deleteLastObject types.Bool) *nex.Error {
	_, err := database.Exec(context.Background(), `
		WITH old_object AS (
			SELECT s.data_id
			FROM datastore.persistence_slots s
			JOIN datastore.objects o ON o.data_id = s.data_id
			WHERE s.pid=@pid AND s.slot=@slot AND o.deleted=false AND s.data_id != @data_id
		), unperpetuated AS (
			UPDATE datastore.objects
			SET
				deleted = CASE WHEN @delete_last_object THEN true ELSE deleted END,
				expiration_date = CASE WHEN @delete_last_object THEN expiration_date ELSE @update_date::timestamp + (expiration_days * INTERVAL '1 day') END,
				update_date = CASE WHEN @delete_last_object THEN update_date ELSE @update_date END,
				true_update_date = CASE WHEN @delete_last_object THEN true_update_date ELSE @update_date END
			WHERE data_id IN (SELECT data_id FROM old_object)
		), perpetuated AS (
			UPDATE datastore.objects
			SET expiration_date = @permanent_date
			WHERE data_id=@data_id
		)
		INSERT INTO datastore.persistence_slots (
			pid,
			slot,
			data_id
		) VALUES (
			@pid,
			@slot,
			@data_id
		) ON CONFLICT (pid, slot) DO UPDATE SET data_id = EXCLUDED.data_id
	`, pgx.StrictNamedArgs{
		"pid":                ownerPID,
		"slot":               slot,
		"data_id":            dataID,
		"delete_last_object": deleteLastObject,
		"update_date":        time.Now().UTC(),
		"permanent_date":     types.NewPermanentDateTime(),
	})
	if err != nil {
		// TODO - Send more specific errors?
		return nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
	}

	return nil
}
