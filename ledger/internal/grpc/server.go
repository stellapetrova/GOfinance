package grpc

import (
	"context"
	"log"
	"time"

	"github.com/gofinance/ledger/internal/domain"
	"github.com/gofinance/ledger/internal/service"
	pb "github.com/gofinance/ledger/gen/ledger/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type Server struct {
	pb.UnimplementedLedgerServiceServer
	svc service.LedgerService
}

func NewServer(svc service.LedgerService) *Server {
	return &Server{svc: svc}
}

func (s *Server) AddTransaction(ctx context.Context, req *pb.CreateTransactionRequest) (*pb.Transaction, error) {
	t := &domain.Transaction{
		UserID: req.UserId, Amount: req.Amount, Category: req.Category,
		Description: req.Description,
	}
	if req.Date != "" {
		if d, err := parseDate(req.Date); err == nil {
			t.Date = d
		}
	}
	res, err := s.svc.AddTransaction(ctx, t)
	if err != nil {
		return nil, mapErr(err)
	}
	return toPbTx(res), nil
}

func (s *Server) ListTransactions(ctx context.Context, _ *pb.Empty) (*pb.ListTransactionsResponse, error) {
	txs, err := s.svc.ListTransactions(ctx, 1)
	if err != nil {
		return nil, mapErr(err)
	}
	out := make([]*pb.Transaction, 0, len(txs))
	for _, t := range txs {
		out = append(out, toPbTx(&t))
	}
	return &pb.ListTransactionsResponse{Transactions: out}, nil
}

func (s *Server) SetBudget(ctx context.Context, req *pb.CreateBudgetRequest) (*pb.Budget, error) {
	b := &domain.Budget{UserID: req.UserId, Category: req.Category, Limit: req.Limit}
	res, err := s.svc.SetBudget(ctx, b)
	if err != nil {
		return nil, mapErr(err)
	}
	return &pb.Budget{Category: res.Category, Limit: res.Limit}, nil
}

func (s *Server) ListBudgets(ctx context.Context, _ *pb.Empty) (*pb.ListBudgetsResponse, error) {
	bs, err := s.svc.ListBudgets(ctx, 1)
	if err != nil {
		return nil, mapErr(err)
	}
	out := make([]*pb.Budget, 0, len(bs))
	for _, b := range bs {
		out = append(out, &pb.Budget{Category: b.Category, Limit: b.Limit})
	}
	return &pb.ListBudgetsResponse{Budgets: out}, nil
}

func (s *Server) GetReportSummary(ctx context.Context, req *pb.ReportSummaryRequest) (*pb.ReportSummaryResponse, error) {
	res, err := s.svc.GetReportSummary(ctx, req.UserId, req.From, req.To)
	if err != nil {
		return nil, mapErr(err)
	}
	return &pb.ReportSummaryResponse{Totals: res.Totals}, nil
}

func (s *Server) BulkImport(ctx context.Context, req *pb.BulkImportRequest) (*pb.BulkImportResponse, error) {
	txs := make([]*domain.Transaction, 0, len(req.Transactions))
	for _, r := range req.Transactions {
		t := &domain.Transaction{UserID: r.UserId, Amount: r.Amount, Category: r.Category, Description: r.Description}
		if r.Date != "" {
			if d, err := parseDate(r.Date); err == nil {
				t.Date = d
			}
		}
		txs = append(txs, t)
	}
	a, r, errs := s.svc.BulkImport(ctx, req.UserId, txs, req.Workers)
	pbErrs := make([]*pb.BulkImportError, 0, len(errs))
	for _, e := range errs {
		pbErrs = append(pbErrs, &pb.BulkImportError{Index: int32(e.Index), Error: e.Err.Error()})
	}
	return &pb.BulkImportResponse{Accepted: int32(a), Rejected: int32(r), Errors: pbErrs}, nil
}

func mapErr(err error) error {
	switch err {
	case domain.ErrBudgetExceeded:
		return status.Error(codes.FailedPrecondition, err.Error())
	case domain.ErrNotFound:
		return status.Error(codes.NotFound, err.Error())
	default:
		log.Printf("service error: %v", err)
		return status.Error(codes.Internal, "internal error")
	}
}

func toPbTx(t *domain.Transaction) *pb.Transaction {
	return &pb.Transaction{
		Id: t.ID, Amount: t.Amount, Category: t.Category,
		Description: t.Description, Date: t.Date.Format("2006-01-02"),
	}
}

func parseDate(s string) (time.Time, error) {
	return time.Parse("2006-01-02", s)
}