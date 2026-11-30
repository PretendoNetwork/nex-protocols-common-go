package database

import (
	"context"
	"time"

	"github.com/PretendoNetwork/nex-go/v2"
	"github.com/PretendoNetwork/nex-go/v2/types"
	common_globals "github.com/PretendoNetwork/nex-protocols-common-go/v2/globals"
	"github.com/jackc/pgx/v5"
)

func UnperpetuateObjectByDataID(database common_globals.Database, dataID uint64, deleteObject types.Bool) *nex.Error {
	_, err := database.Exec(context.Background(), `DELETE FROM datastore.persistence_slots WHERE data_id=@data_id`, pgx.StrictNamedArgs{
		"data_id": dataID,
	})
	if err != nil {
		// TODO - Send more specific errors?
		return nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
	}

	if deleteObject {
		_, err = database.Exec(context.Background(), `UPDATE datastore.objects SET deleted = TRUE WHERE data_id=@data_id`, pgx.StrictNamedArgs{
			"data_id": dataID,
		})
	} else {
		// * When an object leaves a persistence slot its expire time is reset
		_, err = database.Exec(context.Background(), `
			UPDATE datastore.objects
			SET
				expiration_date = @update_date::timestamp + (expiration_days * INTERVAL '1 day'),
				update_date = @update_date,
				true_update_date = @update_date
			WHERE data_id=@data_id
		`, pgx.StrictNamedArgs{
			"update_date": time.Now().UTC(),
			"data_id":     dataID,
		})
	}

	if err != nil {
		// TODO - Send more specific errors?
		return nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
	}

	return nil
}
