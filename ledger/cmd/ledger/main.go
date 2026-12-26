package main

import (
	"context"
	"errors"
	"log"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/artparve/go-finance/ledger"
	"github.com/artparve/go-finance/ledger/internal/cachemetrics"
	"github.com/artparve/go-finance/ledger/internal/grpcserver"
	pb "github.com/artparve/go-finance/ledger/ledger/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

func main() {
	addr := os.Getenv("LEDGER_LISTEN")
	if addr == "" {
		addr = "0.0.0.0:50051"
	}
	var err error
	if len(os.Args) == 2 && os.Args[1] == "healthcheck" {
		_, port, splitErr := net.SplitHostPort(addr)
		if splitErr != nil {
			log.Fatal(splitErr)
		}
		err = checkHealth(net.JoinHostPort("127.0.0.1", port))
	} else {
		err = serve(addr)
	}
	if err != nil {
		log.Fatal(err)
	}
}

func serve(addr string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	service, closeResources, err := ledger.Open(ctx)
	if err != nil {
		return err
	}
	defer closeResources()
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	defer listener.Close()

	metricsAddr := os.Getenv("LEDGER_METRICS_LISTEN")
	if metricsAddr == "" {
		metricsAddr = "127.0.0.1:9090"
	}
	metricsListener, err := net.Listen("tcp", metricsAddr)
	if err != nil {
		return err
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /metrics", cachemetrics.ServeHTTP)
	metrics := &http.Server{Handler: mux, ReadHeaderTimeout: time.Second, WriteTimeout: time.Second}
	defer metrics.Close()
	go func() {
		if err := metrics.Serve(metricsListener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("Ledger metrics: %v", err)
		}
	}()

	server := grpc.NewServer(grpc.UnaryInterceptor(requireAccount))
	pb.RegisterLedgerServiceServer(server, grpcserver.New(service))
	ready := health.NewServer()
	ready.SetServingStatus("", healthpb.HealthCheckResponse_SERVING)
	healthpb.RegisterHealthServer(server, ready)
	log.Printf("Ledger gRPC listening on %s", addr)
	return server.Serve(listener)
}

func checkHealth(addr string) error {
	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return err
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	state, err := healthpb.NewHealthClient(conn).Check(ctx, &healthpb.HealthCheckRequest{})
	if err != nil {
		return err
	}
	if state.GetStatus() != healthpb.HealthCheckResponse_SERVING {
		return errors.New("Ledger is not serving")
	}
	return nil
}

func requireAccount(ctx context.Context, request any, info *grpc.UnaryServerInfo, handle grpc.UnaryHandler) (any, error) {
	if strings.HasPrefix(info.FullMethod, "/ledger.v1.LedgerService/") {
		account := metadata.ValueFromIncomingContext(ctx, "owner-id")
		if len(account) != 1 || len(account[0]) != 36 {
			return nil, status.Error(codes.Unauthenticated, "account is required")
		}
	}
	return handle(ctx, request)
}
