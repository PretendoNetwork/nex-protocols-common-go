package database

import (
	"context"

	"github.com/PretendoNetwork/nex-go/v2"
	"github.com/PretendoNetwork/nex-go/v2/types"
	common_globals "github.com/PretendoNetwork/nex-protocols-common-go/v2/globals"
	datastore_constants "github.com/PretendoNetwork/nex-protocols-go/v2/datastore/constants"
	"github.com/jackc/pgx/v5"
)

// GetPerpetuationInfoByDataID returns the data about a users persistence slot when attempting
// to persist the given object. Returns the given objects true owner, the current slot ID, and
// the DataID of the object currently in the slot
func GetPerpetuationInfoByDataID(database common_globals.Database, ownerPID types.PID, slot types.UInt16, dataID types.UInt64) (types.PID, uint16, uint64, *nex.Error) {
	var objectOwnerPID types.PID
	var currentSlotID uint16
	var oldDataID uint64

	err := database.QueryRow(context.Background(), `
		SELECT
			o.owner,
			COALESCE((SELECT s.slot FROM datastore.persistence_slots s WHERE s.data_id = o.data_id), @invalid_persistence_slot_id),
			COALESCE((
				SELECT s.data_id
				FROM datastore.persistence_slots s
				JOIN datastore.objects so ON so.data_id = s.data_id
				WHERE s.pid=@pid AND s.slot=@slot AND so.deleted=false
			), @invalid_data_id)
		FROM datastore.objects o
		WHERE
			o.data_id=@data_id AND
			o.deleted=false AND
			o.expiration_date > (CURRENT_TIMESTAMP AT TIME ZONE 'UTC') AND
			o.status NOT IN (1, 3, 4) AND
			EXISTS (SELECT 1 FROM datastore.object_versions v WHERE v.data_id = o.data_id AND v.completed = true)
	`, pgx.StrictNamedArgs{
		"pid":                         ownerPID,
		"slot":                        slot,
		"data_id":                     dataID,
		"invalid_persistence_slot_id": datastore_constants.InvalidPersistenceSlotID,
		"invalid_data_id":             datastore_constants.InvalidDataID,
	}).Scan(&objectOwnerPID, &currentSlotID, &oldDataID)

	if err != nil {
		if err == pgx.ErrNoRows {
			return objectOwnerPID, currentSlotID, oldDataID, nex.NewError(nex.ResultCodes.DataStore.NotFound, err.Error())
		}

		// TODO - Send more specific errors?
		return objectOwnerPID, currentSlotID, oldDataID, nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
	}

	return objectOwnerPID, currentSlotID, oldDataID, nil
}
