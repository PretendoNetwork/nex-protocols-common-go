package database

import (
	"context"

	"github.com/PretendoNetwork/nex-go/v2"
	"github.com/PretendoNetwork/nex-go/v2/types"
	common_globals "github.com/PretendoNetwork/nex-protocols-common-go/v2/globals"
	"github.com/jackc/pgx/v5"
)

// UpdateObjectsReferenceDataByDataIDs increments the reference count for each object.
// If an object is in the list multiple times, it is incremented each time
func UpdateObjectsReferenceDataByDataIDs(database common_globals.Database, dataIDs types.List[types.UInt64]) *nex.Error {
	if len(dataIDs) == 0 {
		return nil
	}

	_, err := database.Exec(context.Background(), `
		UPDATE datastore.objects o
		SET
			reference_count = LEAST(o.reference_count + r.reference_count, 4294967295),
			last_reference_date = (CURRENT_TIMESTAMP AT TIME ZONE 'UTC'),
			expiration_date = CASE
				WHEN o.update_expiration_on_reference = true AND o.expiration_date != @permanent_datetime THEN (CURRENT_TIMESTAMP AT TIME ZONE 'UTC') + (o.expiration_days * INTERVAL '1 day')
				ELSE o.expiration_date
			END
		FROM (
			SELECT data_id, COUNT(*) AS reference_count
			FROM unnest(@data_ids::numeric[]) AS data_id
			GROUP BY data_id
		) r
		WHERE o.data_id = r.data_id
	`, pgx.StrictNamedArgs{
		"data_ids":           dataIDs,
		"permanent_datetime": types.NewPermanentDateTime(),
	})
	if err != nil {
		// TODO - Send more specific errors?
		return nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
	}

	return nil
}
