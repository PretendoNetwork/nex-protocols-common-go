// Package common_globals provides common utility functions and cliencts used across protocols
package common_globals

import (
	pb "github.com/PretendoNetwork/grpc/go/account/v2"
	"github.com/PretendoNetwork/plogger-go"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
)

// Logger is the shared logger instance
var Logger = plogger.NewLogger()

// GRPCAccountClientConnection is the gRPC connection for the account service
var GRPCAccountClientConnection *grpc.ClientConn

// GRPCAccountClient is the gRPC client for the account service
var GRPCAccountClient pb.AccountServiceClient

// GRPCAccountCommonMetadata is the common metadata for gRPC account requests
var GRPCAccountCommonMetadata metadata.MD
