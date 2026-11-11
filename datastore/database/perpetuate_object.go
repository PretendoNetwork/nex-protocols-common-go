package database

import (
	"context"

	"github.com/PretendoNetwork/nex-go/v2"
	"github.com/PretendoNetwork/nex-go/v2/types"
	common_globals "github.com/PretendoNetwork/nex-protocols-common-go/v2/globals"
	"github.com/jackc/pgx/v5"
)

func PerpetuateObject(database common_globals.Database, ownerPID types.PID, slot types.UInt16, dataID uint64) *nex.Error {
	// * Assumes the slot is already available and has
	// * been cleared of any previous objects prior, and
	// * that the object is not in another slot already
	_, err := database.Exec(context.Background(), `INSERT INTO datastore.persistence_slots (
		pid,
		slot,
		data_id
	) VALUES (
		@pid,
		@slot,
		@data_id
	) ON CONFLICT (pid, slot) DO UPDATE SET data_id = EXCLUDED.data_id`,
		pgx.StrictNamedArgs{
			"pid":     ownerPID,
			"slot":    slot,
			"data_id": dataID,
		})

	if err != nil {
		// TODO - Send more specific errors?
		return nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
	}

	_, err = database.Exec(context.Background(), `UPDATE datastore.objects SET expiration_date = @expiration_date WHERE data_id=@data_id`, pgx.StrictNamedArgs{
		"expiration_date": types.NewPermanentDateTime(),
		"data_id":         dataID,
	})
	if err != nil {
		// TODO - Send more specific errors?
		return nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
	}

	return nil
}
