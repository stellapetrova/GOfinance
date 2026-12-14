package grpcclient

import (
	"context"
	"time"

	pb "github.com/gofinance/ledger/gen/ledger/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

type Client struct {
	conn *grpc.ClientConn
	grpc pb.LedgerServiceClient
}

func New(addr string) (*Client, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	conn, err := grpc.DialContext(ctx, addr,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		return nil, err
	}
	return &Client{conn: conn, grpc: pb.NewLedgerServiceClient(conn)}, nil
}

func (c *Client) Close() error { return c.conn.Close() }

func (c *Client) AddTransaction(ctx context.Context, req *pb.CreateTransactionRequest) (*pb.Transaction, error) {
	return c.grpc.AddTransaction(ctx, req)
}

func (c *Client) ListTransactions(ctx context.Context) (*pb.ListTransactionsResponse, error) {
	return c.grpc.ListTransactions(ctx, &pb.Empty{})
}

func (c *Client) SetBudget(ctx context.Context, req *pb.CreateBudgetRequest) (*pb.Budget, error) {
	return c.grpc.SetBudget(ctx, req)
}

func (c *Client) ListBudgets(ctx context.Context) (*pb.ListBudgetsResponse, error) {
	return c.grpc.ListBudgets(ctx, &pb.Empty{})
}

func (c *Client) GetReportSummary(ctx context.Context, req *pb.ReportSummaryRequest) (*pb.ReportSummaryResponse, error) {
	return c.grpc.GetReportSummary(ctx, req)
}

func (c *Client) BulkImport(ctx context.Context, req *pb.BulkImportRequest) (*pb.BulkImportResponse, error) {
	return c.grpc.BulkImport(ctx, req)
}