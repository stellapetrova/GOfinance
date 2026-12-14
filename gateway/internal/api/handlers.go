package api

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strconv"
	"time"

	"github.com/gofinance/gateway/internal/auth"
	"github.com/gofinance/gateway/internal/grpcclient"
	pb "github.com/gofinance/ledger/gen/ledger/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type Handlers struct {
	client            *grpcclient.Client
	jwt               *auth.JWT
	ledgerMetricsAddr string
}

func (h *Handlers) ping(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusOK)
	w.Write([]byte("pong"))
}

func (h *Handlers) login(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req LoginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	token, err := h.jwt.Generate(1, req.Login)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "token error")
		return
	}
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(LoginResponse{Token: token})
}

func (h *Handlers) transactions(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodPost:
		h.createTransaction(w, r)
	case http.MethodGet:
		h.listTransactions(w, r)
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (h *Handlers) createTransaction(w http.ResponseWriter, r *http.Request) {
	var req CreateTransactionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	resp, err := h.client.AddTransaction(r.Context(), &pb.CreateTransactionRequest{
		Amount:      req.Amount,
		Category:    req.Category,
		Description: req.Description,
		Date:        req.Date,
		UserId:      getUserID(r.Context()),
	})
	if err != nil {
		mapGRPCToHTTP(w, err)
		return
	}
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(TransactionResponse{
		ID:          resp.Id,
		Amount:      resp.Amount,
		Category:    resp.Category,
		Description: resp.Description,
		Date:        resp.Date,
	})
}

func (h *Handlers) listTransactions(w http.ResponseWriter, r *http.Request) {
	resp, err := h.client.ListTransactions(r.Context())
	if err != nil {
		mapGRPCToHTTP(w, err)
		return
	}
	items := make([]TransactionResponse, 0, len(resp.Transactions))
	for _, t := range resp.Transactions {
		items = append(items, TransactionResponse{
			ID: t.Id, Amount: t.Amount, Category: t.Category,
			Description: t.Description, Date: t.Date,
		})
	}
	json.NewEncoder(w).Encode(items)
}

func (h *Handlers) budgets(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodPost:
		h.createBudget(w, r)
	case http.MethodGet:
		h.listBudgets(w, r)
	default:
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (h *Handlers) createBudget(w http.ResponseWriter, r *http.Request) {
	var req CreateBudgetRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	resp, err := h.client.SetBudget(r.Context(), &pb.CreateBudgetRequest{
		Category: req.Category, Limit: req.Limit, UserId: getUserID(r.Context()),
	})
	if err != nil {
		mapGRPCToHTTP(w, err)
		return
	}
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(BudgetResponse{Category: resp.Category, Limit: resp.Limit})
}

func (h *Handlers) listBudgets(w http.ResponseWriter, r *http.Request) {
	resp, err := h.client.ListBudgets(r.Context())
	if err != nil {
		mapGRPCToHTTP(w, err)
		return
	}
	items := make([]BudgetResponse, 0, len(resp.Budgets))
	for _, b := range resp.Budgets {
		items = append(items, BudgetResponse{Category: b.Category, Limit: b.Limit})
	}
	json.NewEncoder(w).Encode(items)
}

func (h *Handlers) reportSummary(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	from := r.URL.Query().Get("from")
	to := r.URL.Query().Get("to")
	if from == "" || to == "" {
		writeError(w, http.StatusBadRequest, "from and to required")
		return
	}
	if _, err := time.Parse("2006-01-02", from); err != nil {
		writeError(w, http.StatusBadRequest, "invalid from date")
		return
	}
	if _, err := time.Parse("2006-01-02", to); err != nil {
		writeError(w, http.StatusBadRequest, "invalid to date")
		return
	}
	resp, err := h.client.GetReportSummary(r.Context(), &pb.ReportSummaryRequest{
		From: from, To: to, UserId: getUserID(r.Context()),
	})
	if err != nil {
		mapGRPCToHTTP(w, err)
		return
	}
	json.NewEncoder(w).Encode(resp.Totals)
}

func (h *Handlers) bulkImport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req BulkImportRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	items := make([]*pb.CreateTransactionRequest, 0, len(req.Transactions))
	for _, t := range req.Transactions {
		items = append(items, &pb.CreateTransactionRequest{
			Amount: t.Amount, Category: t.Category,
			Description: t.Description, Date: t.Date,
			UserId: getUserID(r.Context()),
		})
	}
	workers := int32(req.Workers)
	if workers <= 0 {
		workers = 4
	}
	resp, err := h.client.BulkImport(r.Context(), &pb.BulkImportRequest{
		Transactions: items, Workers: workers, UserId: getUserID(r.Context()),
	})
	if err != nil {
		mapGRPCToHTTP(w, err)
		return
	}
	errorsOut := make([]BulkImportError, 0, len(resp.Errors))
	for _, e := range resp.Errors {
		errorsOut = append(errorsOut, BulkImportError{Index: int(e.Index), Error: e.Error})
	}
	json.NewEncoder(w).Encode(BulkImportResponse{
		Accepted: int(resp.Accepted), Rejected: int(resp.Rejected), Errors: errorsOut,
	})
}

func (h *Handlers) exportCSV(w http.ResponseWriter, r *http.Request) {
	resp, err := h.client.ListTransactions(r.Context())
	if err != nil {
		mapGRPCToHTTP(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv")
	w.Header().Set("Content-Disposition", "attachment; filename=transactions.csv")
	cw := csv.NewWriter(w)
	cw.Write([]string{"id", "amount", "category", "description", "date"})
	for _, t := range resp.Transactions {
		cw.Write([]string{
			strconv.FormatInt(t.Id, 10),
			fmt.Sprintf("%.2f", t.Amount),
			t.Category, t.Description, t.Date,
		})
	}
	cw.Flush()
}

func (h *Handlers) importCSV(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	cr := csv.NewReader(r.Body)
	records, err := cr.ReadAll()
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid csv")
		return
	}
	var items []*pb.CreateTransactionRequest
	for i, rec := range records {
		if i == 0 {
			continue
		}
		if len(rec) < 5 {
			continue
		}
		amt, _ := strconv.ParseFloat(rec[1], 64)
		items = append(items, &pb.CreateTransactionRequest{
			Amount: amt, Category: rec[2], Description: rec[3], Date: rec[4],
			UserId: getUserID(r.Context()),
		})
	}
	resp, err := h.client.BulkImport(r.Context(), &pb.BulkImportRequest{
		Transactions: items, Workers: 4, UserId: getUserID(r.Context()),
	})
	if err != nil {
		mapGRPCToHTTP(w, err)
		return
	}
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]int{
		"accepted": int(resp.Accepted), "rejected": int(resp.Rejected),
	})
}

// metrics проксирует метрики из Ledger (Prometheus-формат).
func (h *Handlers) metrics(w http.ResponseWriter, r *http.Request) {
	resp, err := http.Get("http://" + h.ledgerMetricsAddr + "/metrics")
	if err != nil {
		w.Header().Set("Content-Type", "text/plain")
		w.WriteHeader(http.StatusBadGateway)
		fmt.Fprintf(w, "# ledger metrics unavailable: %v\n", err)
		return
	}
	defer resp.Body.Close()
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(resp.StatusCode)
	io.Copy(w, resp.Body)
}

func mapGRPCToHTTP(w http.ResponseWriter, err error) {
	st, ok := status.FromError(err)
	if !ok {
		log.Printf("unknown grpc error: %v", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	switch st.Code() {
	case codes.InvalidArgument:
		writeError(w, http.StatusBadRequest, st.Message())
	case codes.FailedPrecondition, codes.Aborted:
		writeError(w, http.StatusConflict, st.Message())
	case codes.DeadlineExceeded:
		writeError(w, http.StatusGatewayTimeout, "timeout")
	case codes.Unauthenticated:
		writeError(w, http.StatusUnauthorized, st.Message())
	default:
		writeError(w, http.StatusInternalServerError, st.Message())
	}
}