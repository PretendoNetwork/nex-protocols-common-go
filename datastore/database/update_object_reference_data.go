package database

import (
	"context"

	"github.com/PretendoNetwork/nex-go/v2"
	"github.com/PretendoNetwork/nex-go/v2/types"
	common_globals "github.com/PretendoNetwork/nex-protocols-common-go/v2/globals"
	"github.com/jackc/pgx/v5"
)

func UpdateObjectReferenceData(database common_globals.Database, dataID types.UInt64) *nex.Error {
	result, err := database.Exec(context.Background(), `
		UPDATE datastore.objects
		SET
			reference_count = LEAST(reference_count + 1, 4294967295),
			last_reference_date = (CURRENT_TIMESTAMP AT TIME ZONE 'UTC'),
			expiration_date = CASE
				WHEN update_expiration_on_reference = true AND expiration_date != @permanent_date THEN (CURRENT_TIMESTAMP AT TIME ZONE 'UTC') + (expiration_days * INTERVAL '1 day')
				ELSE expiration_date
			END
		WHERE data_id = @data_id;
	`, pgx.StrictNamedArgs{
		"data_id":        dataID,
		"permanent_date": types.NewPermanentDateTime(),
	})
	if err != nil {
		// TODO - Send more specific errors?
		return nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
	}

	if result.RowsAffected() == 0 {
		return nex.NewError(nex.ResultCodes.DataStore.NotFound, "change_error")
	}

	return nil
}
