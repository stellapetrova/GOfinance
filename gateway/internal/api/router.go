package api

import (
	"net/http"

	"github.com/gofinance/gateway/internal/auth"
	"github.com/gofinance/gateway/internal/grpcclient"
)

func NewRouter(client *grpcclient.Client, jwtAuth *auth.JWT, ledgerMetricsAddr string) http.Handler {
	h := &Handlers{
		client:            client,
		jwt:               jwtAuth,
		ledgerMetricsAddr: ledgerMetricsAddr,
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/ping", h.ping)
	mux.HandleFunc("/api/auth/login", h.login)
	mux.HandleFunc("/api/transactions", h.transactions)
	mux.HandleFunc("/api/transactions/export.csv", h.exportCSV)
	mux.HandleFunc("/api/transactions/import.csv", h.importCSV)
	mux.HandleFunc("/api/transactions/bulk", h.bulkImport)
	mux.HandleFunc("/api/budgets", h.budgets)
	mux.HandleFunc("/api/reports/summary", h.reportSummary)
	mux.HandleFunc("/metrics", h.metrics)

	return jsonContentType(
		timeoutMiddleware(
			loggingMiddleware(
				authMiddleware(jwtAuth, mux),
			),
		),
	)
}