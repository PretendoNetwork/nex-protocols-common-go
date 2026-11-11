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
		var expirationDays uint16
		err = database.QueryRow(context.Background(), `SELECT expiration_days FROM datastore.objects WHERE data_id=@data_id`, pgx.StrictNamedArgs{
			"data_id": dataID,
		}).Scan(&expirationDays)
		if err != nil {
			// TODO - Send more specific errors?
			return nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
		}

		// * When an object leaves a persistence slot its expire time is reset
		now := time.Now().UTC()
		expirationDate := now.Add(time.Duration(expirationDays) * 24 * time.Hour)

		_, err = database.Exec(context.Background(), `UPDATE datastore.objects SET expiration_date = @expiration_date, update_date = @update_date, true_update_date = @update_date WHERE data_id=@data_id`, pgx.StrictNamedArgs{
			"expiration_date": expirationDate,
			"update_date":     now,
			"data_id":         dataID,
		})
	}

	if err != nil {
		// TODO - Send more specific errors?
		return nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
	}

	return nil
}
