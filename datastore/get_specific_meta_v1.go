package datastore

import (
	"math"

	"github.com/PretendoNetwork/nex-go/v2"
	"github.com/PretendoNetwork/nex-go/v2/types"
	"github.com/PretendoNetwork/nex-protocols-common-go/v2/datastore/database"
	common_globals "github.com/PretendoNetwork/nex-protocols-common-go/v2/globals"
	datastore "github.com/PretendoNetwork/nex-protocols-go/v2/datastore"
	datastore_types "github.com/PretendoNetwork/nex-protocols-go/v2/datastore/types"
)

func (commonProtocol *CommonProtocol) getSpecificMetaV1(err error, packet nex.PacketInterface, callID uint32, param datastore_types.DataStoreGetSpecificMetaParamV1) (*nex.RMCMessage, *nex.Error) {
	if err != nil {
		common_globals.Logger.Error(err.Error())
		return nil, nex.NewError(nex.ResultCodes.DataStore.Unknown, "change_error")
	}

	manager := commonProtocol.manager
	connection := packet.Sender()
	endpoint := connection.Endpoint()

	dataIDs := types.NewList[types.UInt64]()
	for _, dataID := range param.DataIDs {
		dataIDs = append(dataIDs, types.UInt64(dataID))
	}

	objectInfos, errCode := database.GetSpecificObjectInfosByDataIDs(manager.Database, dataIDs)
	if errCode != nil {
		return nil, errCode
	}

	pMetaInfos := types.NewList[datastore_types.DataStoreSpecificMetaInfoV1]()

	for _, objectInfo := range objectInfos {
		// * Object versions are allowed to go above 0xFFFF, but this method wraps the version number
		// * back to 0 after 0xFFFF is hit. This intentionally does not have a test case in the test
		// * runner because trying to issue 0xFFFF object updates takes around 2 hours on the live
		// * servers due to the number of RMCs that need to be made
		version := objectInfo.Version % (math.MaxUint16 + 1)

		specificMetaInfo := datastore_types.NewDataStoreSpecificMetaInfoV1()
		specificMetaInfo.DataID = types.UInt32(objectInfo.DataID) // * Probably not safe but can't check what the official servers do
		specificMetaInfo.OwnerID = objectInfo.OwnerID
		specificMetaInfo.Size = objectInfo.Size
		specificMetaInfo.DataType = objectInfo.DataType
		specificMetaInfo.Version = types.UInt16(version)

		pMetaInfos = append(pMetaInfos, specificMetaInfo)
	}

	rmcResponseStream := nex.NewByteStreamOut(endpoint.LibraryVersions(), endpoint.ByteStreamSettings())

	pMetaInfos.WriteTo(rmcResponseStream)

	rmcResponseBody := rmcResponseStream.Bytes()

	rmcResponse := nex.NewRMCSuccess(endpoint, rmcResponseBody)
	rmcResponse.ProtocolID = datastore.ProtocolID
	rmcResponse.MethodID = datastore.MethodGetSpecificMetaV1
	rmcResponse.CallID = callID

	return rmcResponse, nil
}
