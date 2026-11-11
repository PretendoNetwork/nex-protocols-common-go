package database

import (
	"context"

	"github.com/PretendoNetwork/nex-go/v2"
	"github.com/PretendoNetwork/nex-go/v2/types"
	common_globals "github.com/PretendoNetwork/nex-protocols-common-go/v2/globals"
	datastore_constants "github.com/PretendoNetwork/nex-protocols-go/v2/datastore/constants"
	"github.com/jackc/pgx/v5"
)

func GetPerpetuatedObjectID(database common_globals.Database, ownerPID types.PID, slot types.UInt16) (uint64, *nex.Error) {
	var dataID uint64

	err := database.QueryRow(context.Background(), `
		SELECT s.data_id
		FROM datastore.persistence_slots s
		JOIN datastore.objects o ON o.data_id = s.data_id
		WHERE s.pid=@pid AND s.slot=@slot AND o.deleted=false
	`, pgx.StrictNamedArgs{
		"pid":  ownerPID,
		"slot": slot,
	}).Scan(&dataID)

	if err != nil {
		if err == pgx.ErrNoRows {
			// * No object in the slot
			return datastore_constants.InvalidDataID, nil
		}

		// TODO - Send more specific errors?
		return datastore_constants.InvalidDataID, nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
	}

	return dataID, nil
}
