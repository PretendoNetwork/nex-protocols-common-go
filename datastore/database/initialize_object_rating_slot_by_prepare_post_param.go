package database

import (
	"context"

	"github.com/PretendoNetwork/nex-go/v2"
	"github.com/PretendoNetwork/nex-go/v2/types"
	common_globals "github.com/PretendoNetwork/nex-protocols-common-go/v2/globals"
	datastore_types "github.com/PretendoNetwork/nex-protocols-go/v2/datastore/types"
	"github.com/jackc/pgx/v5"
)

func InitializeObjectRatingSlotByPreparePostParam(database common_globals.Database, dataID types.UInt64, slot types.UInt8, param datastore_types.DataStorePreparePostParam) *nex.Error {
	var objectExists bool
	var slotExists bool

	err := database.QueryRow(context.Background(), `
		SELECT
			EXISTS (SELECT 1 FROM datastore.objects WHERE data_id = @data_id),
			EXISTS (SELECT 1 FROM datastore.rating_slots WHERE data_id = @data_id AND slot = @slot)
	`, pgx.StrictNamedArgs{
		"data_id": dataID,
		"slot":    slot,
	}).Scan(&objectExists, &slotExists)
	if err != nil {
		// TODO - Send more specific errors?
		return nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
	}

	if !objectExists || slotExists {
		return nil
	}

	for _, ratingInitParam := range param.RatingInitParams {
		if int(ratingInitParam.Slot) != int(slot) {
			continue
		}

		errCode := validateRatingInitParam(ratingInitParam)
		if errCode != nil {
			return errCode
		}

		return insertObjectRatingSlot(database, uint64(dataID), ratingInitParam)
	}

	return nil
}
