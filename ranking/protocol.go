// Package ranking provides ranking protocol definitions and handlers
package ranking

import (
	"github.com/PretendoNetwork/nex-go/v2"
	"github.com/PretendoNetwork/nex-go/v2/types"
	ranking "github.com/PretendoNetwork/nex-protocols-go/v2/ranking"
	"github.com/PretendoNetwork/nex-protocols-go/v2/ranking/constants"
	ranking_types "github.com/PretendoNetwork/nex-protocols-go/v2/ranking/types"
)

// CommonProtocol represents the common ranking protocol implementation
type CommonProtocol struct {
	endpoint                                                       nex.EndpointInterface
	protocol                                                       ranking.Interface
	GetCommonData                                                  func(uniqueID types.UInt64) (types.Buffer, error)
	UploadCommonData                                               func(pid types.PID, uniqueID types.UInt64, commonData types.Buffer) error
	InsertRankingByPIDAndRankingScoreData                          func(pid types.PID, rankingScoreData ranking_types.RankingScoreData, uniqueID types.UInt64) error
	GetRankingsAndCountByCategoryAndRankingOrderParam              func(category types.UInt32, rankingOrderParam ranking_types.RankingOrderParam) (types.List[ranking_types.RankingRankData], uint32, error)
	GetNearbyRankingsAndCountByCategoryAndRankingOrderParam        func(pid types.PID, category types.UInt32, rankingOrderParam ranking_types.RankingOrderParam) (types.List[ranking_types.RankingRankData], uint32, error)
	GetFriendsRankingsAndCountByCategoryAndRankingOrderParam       func(pid types.PID, category types.UInt32, rankingOrderParam ranking_types.RankingOrderParam) (types.List[ranking_types.RankingRankData], uint32, error)
	GetNearbyFriendsRankingsAndCountByCategoryAndRankingOrderParam func(pid types.PID, category types.UInt32, rankingOrderParam ranking_types.RankingOrderParam) (types.List[ranking_types.RankingRankData], uint32, error)
	GetOwnRankingByCategoryAndRankingOrderParam                    func(pid types.PID, category types.UInt32, rankingOrderParam ranking_types.RankingOrderParam) (types.List[ranking_types.RankingRankData], uint32, error)
	OnAfterGetCachedTopXRanking                                    func(packet nex.PacketInterface, category types.UInt32, orderParam ranking_types.RankingOrderParam)
	OnAfterGetCachedTopXRankings                                   func(packet nex.PacketInterface, categories types.List[types.UInt32], orderParams types.List[ranking_types.RankingOrderParam])
	OnAfterGetCommonData                                           func(packet nex.PacketInterface, uniqueID types.UInt64)
	OnAfterGetRanking                                              func(packet nex.PacketInterface, rankingMode constants.RankingMode, category types.UInt32, orderParam ranking_types.RankingOrderParam, uniqueID types.UInt64, principalID types.PID)
	OnAfterUploadCommonData                                        func(packet nex.PacketInterface, commonData types.Buffer, uniqueID types.UInt64)
	OnAfterUploadScore                                             func(packet nex.PacketInterface, scoreData ranking_types.RankingScoreData, uniqueID types.UInt64)
}

// NewCommonProtocol returns a new CommonProtocol
func NewCommonProtocol(protocol ranking.Interface) *CommonProtocol {
	commonProtocol := &CommonProtocol{
		endpoint: protocol.Endpoint(),
		protocol: protocol,
	}

	protocol.SetHandlerGetCachedTopXRanking(commonProtocol.getCachedTopXRanking)
	protocol.SetHandlerGetCachedTopXRankings(commonProtocol.getCachedTopXRankings)
	protocol.SetHandlerGetCommonData(commonProtocol.getCommonData)
	protocol.SetHandlerGetRanking(commonProtocol.getRanking)
	protocol.SetHandlerUploadCommonData(commonProtocol.uploadCommonData)
	protocol.SetHandlerUploadScore(commonProtocol.uploadScore)

	return commonProtocol
}
