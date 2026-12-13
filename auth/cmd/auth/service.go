package main

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"net/mail"
	"strings"
	"time"

	pb "github.com/artparve/go-finance/auth/auth/v1"
	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"golang.org/x/crypto/bcrypt"
	"golang.org/x/time/rate"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const passwordCost = 12

type authService struct {
	pb.UnimplementedAuthServiceServer
	db        *sql.DB
	key       []byte
	dummyHash []byte
	limit     *rate.Limiter
}

func (a *authService) Register(ctx context.Context, req *pb.Credentials) (*pb.Session, error) {
	email, password, err := a.validate(req)
	if err != nil {
		return nil, err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), passwordCost)
	if err != nil {
		return nil, internalError(err)
	}
	var id string
	err = a.db.QueryRowContext(ctx, `INSERT INTO accounts(email, password_hash) VALUES($1, $2) RETURNING id::text`, email, string(hash)).Scan(&id)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return nil, status.Error(codes.AlreadyExists, "account already exists")
	}
	if err != nil {
		return nil, internalError(err)
	}
	return a.session(id)
}

func (a *authService) Login(ctx context.Context, req *pb.Credentials) (*pb.Session, error) {
	email, password, err := a.validate(req)
	if err != nil {
		return nil, err
	}
	var id, hash string
	err = a.db.QueryRowContext(ctx, `SELECT id::text, password_hash FROM accounts WHERE email = $1`, email).Scan(&id, &hash)
	if errors.Is(err, sql.ErrNoRows) {
		hash = string(a.dummyHash)
	} else if err != nil {
		return nil, internalError(err)
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) != nil || id == "" {
		return nil, status.Error(codes.Unauthenticated, "invalid email or password")
	}
	return a.session(id)
}

func (a *authService) validate(req *pb.Credentials) (string, string, error) {
	if !a.limit.Allow() {
		return "", "", status.Error(codes.ResourceExhausted, "too many authentication requests")
	}
	email := strings.ToLower(strings.TrimSpace(req.GetEmail()))
	address, err := mail.ParseAddress(email)
	if err != nil || address.Address != email || len(email) > 254 {
		return "", "", status.Error(codes.InvalidArgument, "expected a valid email address")
	}
	password := req.GetPassword()
	if len(password) < 10 || len(password) > 72 {
		return "", "", status.Error(codes.InvalidArgument, "password must contain 10 to 72 UTF-8 bytes")
	}
	return email, password, nil
}

func (a *authService) session(id string) (*pb.Session, error) {
	now := time.Now().UTC()
	expiry := now.Add(time.Hour)
	claims := jwt.RegisteredClaims{
		Issuer: "go-finance-auth", Subject: id, Audience: jwt.ClaimStrings{"go-finance"},
		IssuedAt: jwt.NewNumericDate(now), ExpiresAt: jwt.NewNumericDate(expiry),
	}
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(a.key)
	if err != nil {
		return nil, internalError(err)
	}
	return &pb.Session{Token: token, ExpiresAtUnix: expiry.Unix()}, nil
}

func internalError(err error) error {
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return status.FromContextError(err).Err()
	}
	slog.Error("Auth operation failed", "err", err)
	return status.Error(codes.Internal, "internal error")
}
