package api

import (
	"context"
	"log"
	"net/http"
	"strings"
	"time"

	pb "github.com/artparve/go-finance/gateway/auth/v1"
	"github.com/artparve/go-finance/ledger/domain"
	"github.com/golang-jwt/jwt/v5"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func Secured(ledger domain.Service, auth pb.AuthServiceClient, secret []byte, limit time.Duration) http.Handler {
	app := routes(ledger)
	mux := http.NewServeMux()
	mux.Handle("GET /ping", app)
	mux.Handle("/api/", requireToken(app, secret))
	mux.HandleFunc("POST /api/auth/register", sessionHandler(http.StatusCreated, func(ctx context.Context, payload *pb.Credentials) (*pb.Session, error) {
		return auth.Register(ctx, payload)
	}))
	mux.HandleFunc("POST /api/auth/login", sessionHandler(http.StatusOK, func(ctx context.Context, payload *pb.Credentials) (*pb.Session, error) {
		return auth.Login(ctx, payload)
	}))
	return logging(requestTimeout(mux, limit))
}

type authCall func(context.Context, *pb.Credentials) (*pb.Session, error)

func sessionHandler(success int, call authCall) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Email    string `json:"email"`
			Password string `json:"password"`
		}
		if !decode(w, r, &request) {
			return
		}
		session, err := call(r.Context(), &pb.Credentials{Email: request.Email, Password: request.Password})
		if err != nil {
			switch status.Code(err) {
			case codes.InvalidArgument:
				fail(w, http.StatusBadRequest, status.Convert(err).Message())
			case codes.AlreadyExists:
				fail(w, http.StatusConflict, status.Convert(err).Message())
			case codes.Unauthenticated:
				fail(w, http.StatusUnauthorized, "invalid email or password")
			case codes.ResourceExhausted:
				fail(w, http.StatusTooManyRequests, "too many authentication requests")
			case codes.DeadlineExceeded, codes.Canceled:
				fail(w, http.StatusGatewayTimeout, "request timed out")
			default:
				log.Printf("Auth request failed: %v", err)
				fail(w, http.StatusInternalServerError, "internal error")
			}
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		send(w, success, map[string]string{
			"token": session.GetToken(), "token_type": "Bearer",
			"expires_at": time.Unix(session.GetExpiresAtUnix(), 0).UTC().Format(time.RFC3339),
		})
	}
}

func requireToken(next http.Handler, secret []byte) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		form := strings.Fields(r.Header.Get("Authorization"))
		if len(form) != 2 || !strings.EqualFold(form[0], "Bearer") {
			unauthorized(w)
			return
		}
		claims := &jwt.RegisteredClaims{}
		token, err := jwt.ParseWithClaims(form[1], claims, func(*jwt.Token) (any, error) { return secret, nil },
			jwt.WithValidMethods([]string{"HS256"}), jwt.WithIssuer("go-finance-auth"), jwt.WithAudience("go-finance"),
			jwt.WithExpirationRequired(), jwt.WithIssuedAt())
		if err != nil || !token.Valid || claims.Subject == "" {
			unauthorized(w)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r.WithContext(domain.WithAccount(r.Context(), claims.Subject)))
	})
}

func unauthorized(w http.ResponseWriter) {
	w.Header().Set("WWW-Authenticate", "Bearer")
	fail(w, http.StatusUnauthorized, "valid bearer token required")
}
