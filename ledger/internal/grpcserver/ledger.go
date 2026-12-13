package grpcserver

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/artparve/go-finance/ledger/domain"
	pb "github.com/artparve/go-finance/ledger/ledger/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
)

type Server struct {
	pb.UnimplementedLedgerServiceServer
	service domain.Service
}

func New(service domain.Service) *Server {
	return &Server{service: service}
}

func accountContext(ctx context.Context) context.Context {
	if values := metadata.ValueFromIncomingContext(ctx, "owner-id"); len(values) == 1 {
		return domain.WithAccount(ctx, values[0])
	}
	return ctx
}

func (s *Server) AddTransaction(ctx context.Context, req *pb.CreateTransactionRequest) (*pb.Transaction, error) {
	saved, err := s.service.AddTransaction(accountContext(ctx), transaction(req))
	if err != nil {
		return nil, rpcError(err)
	}
	return transactionMessage(saved), nil
}

func (s *Server) ListTransactions(ctx context.Context, _ *emptypb.Empty) (*pb.ListTransactionsResponse, error) {
	items, err := s.service.ListTransactions(accountContext(ctx))
	if err != nil {
		return nil, rpcError(err)
	}
	res := &pb.ListTransactionsResponse{Items: make([]*pb.Transaction, 0, len(items))}
	for _, row := range items {
		res.Items = append(res.Items, transactionMessage(row))
	}
	return res, nil
}

func (s *Server) SetBudget(ctx context.Context, req *pb.CreateBudgetRequest) (*pb.Budget, error) {
	budget := domain.Budget{Category: req.GetCategory(), Limit: domain.Money(req.GetLimitMinor())}
	if err := s.service.SetBudget(accountContext(ctx), budget); err != nil {
		return nil, rpcError(err)
	}
	return budgetMessage(budget), nil
}

func (s *Server) ListBudgets(ctx context.Context, _ *emptypb.Empty) (*pb.ListBudgetsResponse, error) {
	items, err := s.service.ListBudgets(accountContext(ctx))
	if err != nil {
		return nil, rpcError(err)
	}
	res := &pb.ListBudgetsResponse{Items: make([]*pb.Budget, 0, len(items))}
	for _, row := range items {
		res.Items = append(res.Items, budgetMessage(row))
	}
	return res, nil
}

func (s *Server) GetReportSummary(ctx context.Context, req *pb.ReportSummaryRequest) (*pb.ReportSummaryResponse, error) {
	totals, err := s.service.GetReportSummary(accountContext(ctx), req.GetFrom(), req.GetTo())
	if err != nil {
		return nil, rpcError(err)
	}
	res := &pb.ReportSummaryResponse{TotalsMinor: make(map[string]int64, len(totals))}
	for category, total := range totals {
		res.TotalsMinor[category] = int64(total)
	}
	return res, nil
}

func (s *Server) ImportTransactions(ctx context.Context, req *pb.BulkRequest) (*pb.BulkResponse, error) {
	input := make([]domain.Transaction, len(req.GetItems()))
	for i, row := range req.GetItems() {
		input[i] = transaction(row)
	}

	processing := accountContext(ctx)
	if deadline, ok := processing.Deadline(); ok && time.Until(deadline) > 150*time.Millisecond {
		// Reserve time to return the partial result before the RPC deadline.
		var cancel context.CancelFunc
		processing, cancel = context.WithDeadline(processing, deadline.Add(-100*time.Millisecond))
		defer cancel()
	}
	result, err := s.service.ImportTransactions(processing, input, int(req.GetWorkers()))
	timedOut := errors.Is(err, context.DeadlineExceeded)
	if err != nil && (!timedOut || ctx.Err() != nil) {
		return nil, rpcError(err)
	}

	res := &pb.BulkResponse{Accepted: int32(result.Accepted), Rejected: int32(result.Rejected), TimedOut: timedOut}
	for _, failure := range result.Errors {
		res.Errors = append(res.Errors, &pb.ImportError{Index: int32(failure.Index), Error: failure.Error})
	}
	return res, nil
}

func transaction(req *pb.CreateTransactionRequest) domain.Transaction {
	return domain.Transaction{
		Amount: domain.Money(req.GetAmountMinor()), Category: req.GetCategory(),
		Description: req.GetDescription(), Date: req.GetDate(),
	}
}

func transactionMessage(row domain.Transaction) *pb.Transaction {
	return &pb.Transaction{
		Id: int64(row.ID), AmountMinor: int64(row.Amount), Category: row.Category,
		Description: row.Description, Date: row.Date,
	}
}

func budgetMessage(budget domain.Budget) *pb.Budget {
	return &pb.Budget{Category: budget.Category, LimitMinor: int64(budget.Limit)}
}

func rpcError(err error) error {
	switch {
	case errors.Is(err, domain.ErrInvalidInput):
		return status.Error(codes.InvalidArgument, err.Error())
	case errors.Is(err, domain.ErrBudgetExceeded):
		return status.Error(codes.FailedPrecondition, err.Error())
	case errors.Is(err, context.DeadlineExceeded), errors.Is(err, context.Canceled):
		return status.FromContextError(err).Err()
	default:
		slog.Error("Ledger operation failed", "err", err)
		return status.Error(codes.Internal, "internal error")
	}
}
