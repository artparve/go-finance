package grpcauth

import (
	pb "github.com/artparve/go-finance/gateway/auth/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

func Open(addr string) (pb.AuthServiceClient, func() error, error) {
	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, nil, err
	}
	return pb.NewAuthServiceClient(conn), conn.Close, nil
}
