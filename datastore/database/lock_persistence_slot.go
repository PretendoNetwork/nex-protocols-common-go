package database

import (
	"context"

	"github.com/PretendoNetwork/nex-go/v2"
	"github.com/PretendoNetwork/nex-go/v2/types"
	common_globals "github.com/PretendoNetwork/nex-protocols-common-go/v2/globals"
	"github.com/jackc/pgx/v5"
)

// LockPersistenceSlot locks the persistence slot until the transaction ends
func LockPersistenceSlot(database common_globals.Database, ownerPID types.PID, slot types.UInt16) *nex.Error {
	// * An empty slot has no row to lock, so use an advisory lock made of instead
	_, err := database.Exec(context.Background(), `SELECT pg_advisory_xact_lock(hashtextextended(@pid::numeric::text || ':' || @slot::int::text, 0))`, pgx.StrictNamedArgs{
		"pid":  ownerPID,
		"slot": slot,
	})
	if err != nil {
		// TODO - Send more specific errors?
		return nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
	}

	return nil
}
