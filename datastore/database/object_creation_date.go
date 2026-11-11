package database

import (
	"context"
	"time"

	"github.com/PretendoNetwork/nex-go/v2"
	"github.com/PretendoNetwork/nex-go/v2/types"
	common_globals "github.com/PretendoNetwork/nex-protocols-common-go/v2/globals"
	"github.com/jackc/pgx/v5"
)

func ObjectCreationDate(database common_globals.Database, dataID types.UInt64) (time.Time, *nex.Error) {
	var creationDate time.Time

	err := database.QueryRow(context.Background(), `SELECT creation_date FROM datastore.objects WHERE data_id=@data_id AND deleted=false`, pgx.StrictNamedArgs{
		"data_id": dataID,
	}).Scan(&creationDate)
	if err != nil {
		if err == pgx.ErrNoRows {
			return creationDate, nex.NewError(nex.ResultCodes.DataStore.NotFound, err.Error())
		}

		// TODO - Send more specific errors?
		return creationDate, nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
	}

	return creationDate, nil
}
