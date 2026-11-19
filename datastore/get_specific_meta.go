package datastore

import (
	"math"

	"github.com/PretendoNetwork/nex-go/v2"
	"github.com/PretendoNetwork/nex-go/v2/types"
	"github.com/PretendoNetwork/nex-protocols-common-go/v2/datastore/database"
	common_globals "github.com/PretendoNetwork/nex-protocols-common-go/v2/globals"
	datastore "github.com/PretendoNetwork/nex-protocols-go/v2/datastore"
	datastore_constants "github.com/PretendoNetwork/nex-protocols-go/v2/datastore/constants"
	datastore_types "github.com/PretendoNetwork/nex-protocols-go/v2/datastore/types"
)

func (commonProtocol *CommonProtocol) getSpecificMeta(err error, packet nex.PacketInterface, callID uint32, param datastore_types.DataStoreGetSpecificMetaParam) (*nex.RMCMessage, *nex.Error) {
	if err != nil {
		common_globals.Logger.Error(err.Error())
		return nil, nex.NewError(nex.ResultCodes.DataStore.Unknown, "change_error")
	}

	manager := commonProtocol.manager
	connection := packet.Sender()
	endpoint := connection.Endpoint()

	objectInfos, errCode := database.GetSpecificObjectInfosByDataIDs(manager.Database, param.DataIDs)
	if errCode != nil {
		return nil, errCode
	}

	pMetaInfos := types.NewList[datastore_types.DataStoreSpecificMetaInfo]()

	for _, objectInfo := range objectInfos {
		size := objectInfo.Size

		// * Objects that don't use the file server only exist in the database and use
		// * the MetaBinary size instead. Or 0xFFFFFFFF if the MetaBinary was empty when
		// * created, for some reason. Don't ask, this is what the real servers do
		if objectInfo.Flag.HasFlag(datastore_constants.DataFlagNotUseFileServer) {
			if objectInfo.MetaBinaryIsNull {
				size = math.MaxUint32
			} else {
				size = types.UInt32(len(objectInfo.MetaBinary))
			}
		}

		// * Don't return objects which are empty
		if size == 0 {
			continue
		}

		specificMetaInfo := datastore_types.NewDataStoreSpecificMetaInfo()
		specificMetaInfo.DataID = objectInfo.DataID
		specificMetaInfo.OwnerID = objectInfo.OwnerID
		specificMetaInfo.Size = size
		specificMetaInfo.DataType = objectInfo.DataType
		specificMetaInfo.Version = objectInfo.Version

		pMetaInfos = append(pMetaInfos, specificMetaInfo)
	}

	rmcResponseStream := nex.NewByteStreamOut(endpoint.LibraryVersions(), endpoint.ByteStreamSettings())

	pMetaInfos.WriteTo(rmcResponseStream)

	rmcResponseBody := rmcResponseStream.Bytes()

	rmcResponse := nex.NewRMCSuccess(endpoint, rmcResponseBody)
	rmcResponse.ProtocolID = datastore.ProtocolID
	rmcResponse.MethodID = datastore.MethodGetSpecificMeta
	rmcResponse.CallID = callID

	return rmcResponse, nil
}
