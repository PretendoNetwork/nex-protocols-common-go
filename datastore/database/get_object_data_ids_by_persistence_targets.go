package database

import (
	"context"

	"github.com/PretendoNetwork/nex-go/v2"
	"github.com/PretendoNetwork/nex-go/v2/types"
	common_globals "github.com/PretendoNetwork/nex-protocols-common-go/v2/globals"
	datastore_constants "github.com/PretendoNetwork/nex-protocols-go/v2/datastore/constants"
	datastore_types "github.com/PretendoNetwork/nex-protocols-go/v2/datastore/types"
	"github.com/jackc/pgx/v5"
)

// GetObjectDataIDsByPersistenceTargets returns the DataID of the object in
// each persistence slot. InvalidDataID is used for empty/invalid slots, and
// for slots whose object was deleted
func GetObjectDataIDsByPersistenceTargets(database common_globals.Database, persistenceTargets types.List[datastore_types.DataStorePersistenceTarget]) (types.List[types.UInt64], *nex.Error) {
	dataIDs := types.NewList[types.UInt64]()

	if len(persistenceTargets) == 0 {
		return dataIDs, nil
	}

	ownerIDs := types.NewList[types.PID]()
	slots := types.NewList[types.UInt16]()

	for _, persistenceTarget := range persistenceTargets {
		ownerIDs = append(ownerIDs, persistenceTarget.OwnerID)
		slots = append(slots, persistenceTarget.PersistenceSlotID)
	}

	rows, err := database.Query(context.Background(), `
		SELECT COALESCE(o.data_id, @invalid_data_id)
		FROM unnest(@owner_ids::numeric[], @slots::int[]) WITH ORDINALITY AS target(owner_id, slot, position)
		LEFT JOIN datastore.persistence_slots s ON s.pid = target.owner_id AND s.slot = target.slot
		LEFT JOIN datastore.objects o ON o.data_id = s.data_id AND o.deleted = false
		ORDER BY target.position
	`, pgx.StrictNamedArgs{
		"owner_ids":       ownerIDs,
		"slots":           slots,
		"invalid_data_id": datastore_constants.InvalidDataID,
	})
	if err != nil {
		// TODO - Send more specific errors?
		return nil, nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
	}

	defer rows.Close()

	for rows.Next() {
		var dataID types.UInt64

		if err := rows.Scan(&dataID); err != nil {
			// TODO - Send more specific errors?
			return nil, nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
		}

		dataIDs = append(dataIDs, dataID)
	}

	if err := rows.Err(); err != nil {
		// TODO - Send more specific errors?
		return nil, nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
	}

	return dataIDs, nil
}
