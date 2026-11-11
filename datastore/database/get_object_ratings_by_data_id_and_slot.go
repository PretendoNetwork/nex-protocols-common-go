package database

import (
	"context"

	"github.com/PretendoNetwork/nex-go/v2"
	"github.com/PretendoNetwork/nex-go/v2/types"
	common_globals "github.com/PretendoNetwork/nex-protocols-common-go/v2/globals"
	datastore_types "github.com/PretendoNetwork/nex-protocols-go/v2/datastore/types"
	"github.com/jackc/pgx/v5"
)

func GetObjectRatingByDataIDAndSlot(database common_globals.Database, dataID types.UInt64, slot types.UInt8) (datastore_types.DataStoreRatingInfo, *nex.Error) {
	ratingInfo := datastore_types.NewDataStoreRatingInfo()

	err := database.QueryRow(context.Background(), `
		SELECT
			total_value,
			rating_count,
			initial_value
		FROM datastore.rating_slots
		WHERE data_id=@data_id AND slot=@slot
	`, pgx.StrictNamedArgs{
		"data_id": dataID,
		"slot":    slot,
	}).Scan(&ratingInfo.TotalValue, &ratingInfo.Count, &ratingInfo.InitialValue)
	if err != nil {
		if err == pgx.ErrNoRows {
			return ratingInfo, nex.NewError(nex.ResultCodes.DataStore.InvalidArgument, "Rating slot not found")
		}

		// TODO - Send more specific errors?
		return ratingInfo, nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
	}

	return ratingInfo, nil
}
