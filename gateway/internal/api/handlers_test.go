package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gofinance/gateway/internal/auth"
	"github.com/stretchr/testify/assert"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestPing(t *testing.T) {
	h := &Handlers{jwt: auth.New("s", time.Hour)}
	req := httptest.NewRequest(http.MethodGet, "/ping", nil)
	w := httptest.NewRecorder()
	h.ping(w, req)
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "pong", w.Body.String())
}

func TestLogin(t *testing.T) {
	h := &Handlers{jwt: auth.New("s", time.Hour)}
	body := `{"login":"test","password":"test"}`
	req := httptest.NewRequest(http.MethodPost, "/api/auth/login", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.login(w, req)
	assert.Equal(t, http.StatusOK, w.Code)

	var resp LoginResponse
	assert.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.NotEmpty(t, resp.Token)
}

func TestLoginInvalidJSON(t *testing.T) {
	h := &Handlers{jwt: auth.New("s", time.Hour)}
	req := httptest.NewRequest(http.MethodPost, "/api/auth/login", bytes.NewBufferString("bad"))
	w := httptest.NewRecorder()
	h.login(w, req)
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestLoginWrongMethod(t *testing.T) {
	h := &Handlers{jwt: auth.New("s", time.Hour)}
	req := httptest.NewRequest(http.MethodGet, "/api/auth/login", nil)
	w := httptest.NewRecorder()
	h.login(w, req)
	assert.Equal(t, http.StatusMethodNotAllowed, w.Code)
}

func TestWriteError(t *testing.T) {
	w := httptest.NewRecorder()
	writeError(w, http.StatusBadRequest, "test error")
	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Contains(t, w.Body.String(), "test error")
	assert.Equal(t, "application/json; charset=utf-8", w.Header().Get("Content-Type"))
}

func TestMapGRPCToHTTP(t *testing.T) {
	cases := []struct {
		name     string
		grpcCode codes.Code
		wantHTTP int
	}{
		{"invalid", codes.InvalidArgument, http.StatusBadRequest},
		{"precond", codes.FailedPrecondition, http.StatusConflict},
		{"aborted", codes.Aborted, http.StatusConflict},
		{"deadline", codes.DeadlineExceeded, http.StatusGatewayTimeout},
		{"unauth", codes.Unauthenticated, http.StatusUnauthorized},
		{"internal", codes.Internal, http.StatusInternalServerError},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			mapGRPCToHTTP(w, status.Error(c.grpcCode, "msg"))
			assert.Equal(t, c.wantHTTP, w.Code)
		})
	}
}

func TestJSONContentTypeMiddleware(t *testing.T) {
	h := jsonContentType(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	req := httptest.NewRequest(http.MethodGet, "/x", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	assert.Equal(t, "application/json; charset=utf-8", w.Header().Get("Content-Type"))
}

func TestAuthMiddlewareNoHeader(t *testing.T) {
	jwtAuth := auth.New("s", time.Hour)
	h := authMiddleware(jwtAuth, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	req := httptest.NewRequest(http.MethodGet, "/api/transactions", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	assert.Equal(t, http.StatusUnauthorized, w.Code)
}

func TestAuthMiddlewarePublicPath(t *testing.T) {
	jwtAuth := auth.New("s", time.Hour)
	h := authMiddleware(jwtAuth, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("ok"))
	}))
	req := httptest.NewRequest(http.MethodGet, "/ping", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestAuthMiddlewareValidToken(t *testing.T) {
	jwtAuth := auth.New("s", time.Hour)
	token, _ := jwtAuth.Generate(42, "u")
	h := authMiddleware(jwtAuth, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		uid := getUserID(r.Context())
		assert.Equal(t, int64(42), uid)
		w.WriteHeader(http.StatusOK)
	}))
	req := httptest.NewRequest(http.MethodGet, "/api/budgets", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	assert.Equal(t, http.StatusOK, w.Code)
}

func TestTimeoutMiddleware(t *testing.T) {
	h := timeoutMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, ok := r.Context().Deadline()
		assert.True(t, ok, "context должен иметь дедлайн")
		w.WriteHeader(http.StatusOK)
	}))
	req := httptest.NewRequest(http.MethodGet, "/x", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	assert.Equal(t, http.StatusOK, w.Code)
}