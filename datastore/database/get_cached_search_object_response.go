package database

import (
	"context"

	"github.com/PretendoNetwork/nex-go/v2"
	"github.com/PretendoNetwork/nex-go/v2/types"
	common_globals "github.com/PretendoNetwork/nex-protocols-common-go/v2/globals"
	"github.com/jackc/pgx/v5"
)

// GetCachedSearchObjectResponse returns a cached SearchObject response for the user, if
// a response is cached. Returns nil if no results are cached
func GetCachedSearchObjectResponse(database common_globals.Database, pid types.PID, cacheKey []byte) ([]byte, *nex.Error) {
	var response []byte

	err := database.QueryRow(context.Background(), `
		SELECT response
		FROM datastore.search_cache
		WHERE pid = @pid AND param = @cache_key AND expiration_date > (CURRENT_TIMESTAMP AT TIME ZONE 'UTC')
	`, pgx.StrictNamedArgs{
		"pid":       pid,
		"cache_key": cacheKey,
	}).Scan(&response)
	if err != nil {
		if err == pgx.ErrNoRows {
			// * No cache or its expired
			return nil, nil
		}

		// TODO - Send more specific errors?
		return nil, nex.NewError(nex.ResultCodes.DataStore.Unknown, err.Error())
	}

	return response, nil
}
