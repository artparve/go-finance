package grpcledger

import (
	"context"
	"fmt"

	pb "github.com/artparve/go-finance/gateway/ledger/v1"
	"github.com/artparve/go-finance/ledger/domain"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
)

type Client struct {
	conn   *grpc.ClientConn
	remote pb.LedgerServiceClient
}

func Open(addr string) (*Client, error) {
	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, err
	}
	return &Client{conn: conn, remote: pb.NewLedgerServiceClient(conn)}, nil
}

func (c *Client) Close() error {
	return c.conn.Close()
}

func rpcContext(ctx context.Context) context.Context {
	if account := domain.Account(ctx); account != "" {
		return metadata.AppendToOutgoingContext(ctx, "owner-id", account)
	}
	return ctx
}

func (c *Client) AddTransaction(ctx context.Context, expense domain.Transaction) (domain.Transaction, error) {
	res, err := c.remote.AddTransaction(rpcContext(ctx), transactionInput(expense))
	if err != nil {
		return domain.Transaction{}, ledgerError(err)
	}
	return transaction(res), nil
}

func (c *Client) ListTransactions(ctx context.Context) ([]domain.Transaction, error) {
	res, err := c.remote.ListTransactions(rpcContext(ctx), &emptypb.Empty{})
	if err != nil {
		return nil, ledgerError(err)
	}
	out := make([]domain.Transaction, 0, len(res.GetItems()))
	for _, row := range res.GetItems() {
		out = append(out, transaction(row))
	}
	return out, nil
}

func (c *Client) SetBudget(ctx context.Context, budget domain.Budget) error {
	_, err := c.remote.SetBudget(rpcContext(ctx), &pb.CreateBudgetRequest{Category: budget.Category, LimitMinor: int64(budget.Limit)})
	return ledgerError(err)
}

func (c *Client) ListBudgets(ctx context.Context) ([]domain.Budget, error) {
	res, err := c.remote.ListBudgets(rpcContext(ctx), &emptypb.Empty{})
	if err != nil {
		return nil, ledgerError(err)
	}
	out := make([]domain.Budget, 0, len(res.GetItems()))
	for _, row := range res.GetItems() {
		out = append(out, domain.Budget{Category: row.GetCategory(), Limit: domain.Money(row.GetLimitMinor())})
	}
	return out, nil
}

func (c *Client) GetReportSummary(ctx context.Context, from, to string) (map[string]domain.Money, error) {
	res, err := c.remote.GetReportSummary(rpcContext(ctx), &pb.ReportSummaryRequest{From: from, To: to})
	if err != nil {
		return nil, ledgerError(err)
	}
	out := make(map[string]domain.Money, len(res.GetTotalsMinor()))
	for category, amount := range res.GetTotalsMinor() {
		out[category] = domain.Money(amount)
	}
	return out, nil
}

func (c *Client) ImportTransactions(ctx context.Context, items []domain.Transaction, workers int) (domain.BulkResult, error) {
	out := domain.BulkResult{Errors: []domain.ImportError{}}
	input := &pb.BulkRequest{Items: make([]*pb.CreateTransactionRequest, 0, len(items)), Workers: int32(workers)}
	for _, row := range items {
		input.Items = append(input.Items, transactionInput(row))
	}
	res, err := c.remote.ImportTransactions(rpcContext(ctx), input)
	if err != nil {
		return out, ledgerError(err)
	}
	out.Accepted, out.Rejected = int(res.GetAccepted()), int(res.GetRejected())
	for _, entry := range res.GetErrors() {
		out.Errors = append(out.Errors, domain.ImportError{Index: int(entry.GetIndex()), Error: entry.GetError()})
	}
	if res.GetTimedOut() {
		return out, context.DeadlineExceeded
	}
	return out, nil
}

func transaction(row *pb.Transaction) domain.Transaction {
	return domain.Transaction{
		ID: int(row.GetId()), Amount: domain.Money(row.GetAmountMinor()), Category: row.GetCategory(),
		Description: row.GetDescription(), Date: row.GetDate(),
	}
}

func transactionInput(row domain.Transaction) *pb.CreateTransactionRequest {
	return &pb.CreateTransactionRequest{
		AmountMinor: int64(row.Amount), Category: row.Category, Description: row.Description, Date: row.Date,
	}
}

func ledgerError(err error) error {
	switch status.Code(err) {
	case codes.OK:
		return nil
	case codes.InvalidArgument:
		return fmt.Errorf("%w: %s", domain.ErrInvalidInput, status.Convert(err).Message())
	case codes.FailedPrecondition, codes.Aborted:
		return domain.ErrBudgetExceeded
	case codes.DeadlineExceeded:
		return context.DeadlineExceeded
	case codes.Canceled:
		return context.Canceled
	default:
		return err
	}
}
