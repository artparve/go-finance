package main

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"net"
	"os"
	"time"

	pb "github.com/artparve/go-finance/auth/auth/v1"
	_ "github.com/jackc/pgx/v5/stdlib"
	"golang.org/x/crypto/bcrypt"
	"golang.org/x/time/rate"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
)

func main() {
	addr := os.Getenv("AUTH_LISTEN")
	if addr == "" {
		addr = "0.0.0.0:50052"
	}
	var err error
	if len(os.Args) == 2 && os.Args[1] == "healthcheck" {
		err = checkHealth(addr)
	} else {
		err = serve(addr)
	}
	if err != nil {
		log.Fatal(err)
	}
}

func serve(addr string) error {
	dsn, key := os.Getenv("DATABASE_URL"), []byte(os.Getenv("JWT_SECRET"))
	if dsn == "" || len(key) < 32 {
		return errors.New("DATABASE_URL and JWT_SECRET of at least 32 bytes are required")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return errors.New("invalid database configuration")
	}
	defer db.Close()
	db.SetMaxOpenConns(5)
	db.SetMaxIdleConns(2)
	db.SetConnMaxLifetime(30 * time.Minute)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		return errors.New("Auth PostgreSQL connection failed")
	}
	dummy, err := bcrypt.GenerateFromPassword([]byte("invalid-account-dummy"), passwordCost)
	if err != nil {
		return err
	}
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	server := grpc.NewServer(grpc.MaxRecvMsgSize(64 << 10))
	pb.RegisterAuthServiceServer(server, &authService{db: db, key: key, dummyHash: dummy, limit: rate.NewLimiter(3, 10)})
	ready := health.NewServer()
	ready.SetServingStatus("", healthpb.HealthCheckResponse_SERVING)
	healthpb.RegisterHealthServer(server, ready)
	log.Printf("Auth gRPC listening on %s", addr)
	return server.Serve(listener)
}

func checkHealth(listenAddr string) error {
	_, port, err := net.SplitHostPort(listenAddr)
	if err != nil {
		return err
	}
	conn, err := grpc.NewClient(net.JoinHostPort("127.0.0.1", port), grpc.WithTransportCredentials(insecure.NewCredentials()))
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
		return errors.New("Auth is not serving")
	}
	return nil
}
