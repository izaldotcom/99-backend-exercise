package handler

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/99-backend-exercise/user-service/internal/model"
	"github.com/99-backend-exercise/user-service/internal/repository"
	"github.com/99-backend-exercise/user-service/internal/service"
	"github.com/labstack/echo/v4"
)

func setupTestServer(t *testing.T) *echo.Echo {
	t.Helper()
	db, err := repository.NewSQLiteDB(":memory:")
	if err != nil {
		t.Fatalf("failed to open in-memory sqlite: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	repo := repository.NewSQLiteUserRepository(db)
	svc := service.NewUserService(repo)
	discardLogger := slog.New(slog.NewTextHandler(io.Discard, nil))
	return NewServer(svc, discardLogger, false)
}

func TestPing(t *testing.T) {
	e := setupTestServer(t)

	req := httptest.NewRequest(http.MethodGet, "/users/ping", nil)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	if rec.Body.String() != "pong!" {
		t.Fatalf("expected pong!, got %q", rec.Body.String())
	}
}

func TestUserEndpoints_CRUDAndPagination(t *testing.T) {
	e := setupTestServer(t)

	// 1. GET /users on empty DB returns [] (not null)
	req := httptest.NewRequest(http.MethodGet, "/users", nil)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), `"users":[]`) {
		t.Fatalf("expected empty JSON array, got %s", rec.Body.String())
	}

	// 2. POST /users (form-urlencoded)
	createUser := func(name string) model.User {
		form := url.Values{}
		form.Set("name", name)
		r := httptest.NewRequest(http.MethodPost, "/users", strings.NewReader(form.Encode()))
		r.Header.Set(echo.HeaderContentType, echo.MIMEApplicationForm)
		w := httptest.NewRecorder()
		e.ServeHTTP(w, r)

		if w.Code != http.StatusOK {
			t.Fatalf("POST /users expected 200, got %d: %s", w.Code, w.Body.String())
		}
		var resp model.UserResponse
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatalf("unmarshal response: %v", err)
		}
		if !resp.Result || resp.User.ID == 0 || resp.User.Name != name {
			t.Fatalf("unexpected create user response: %+v", resp)
		}
		if resp.User.CreatedAt == 0 || resp.User.UpdatedAt == 0 {
			t.Fatalf("expected non-zero microsecond timestamps: %+v", resp.User)
		}
		return resp.User
	}

	u1 := createUser("Suresh Subramaniam")
	u2 := createUser("Lorel Ipsum")

	// 3. GET /users/:id
	req = httptest.NewRequest(http.MethodGet, "/users/1", nil)
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /users/1 expected 200, got %d", rec.Code)
	}
	var singleResp model.UserResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &singleResp); err != nil {
		t.Fatalf("unmarshal single user: %v", err)
	}
	if !singleResp.Result || singleResp.User.ID != u1.ID || singleResp.User.Name != u1.Name {
		t.Fatalf("unexpected user: %+v", singleResp)
	}

	// 4. GET /users with pagination (DESC order)
	req = httptest.NewRequest(http.MethodGet, "/users?page_num=1&page_size=1", nil)
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /users expected 200, got %d", rec.Code)
	}
	var listResp model.GetUsersResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &listResp); err != nil {
		t.Fatalf("unmarshal users: %v", err)
	}
	if !listResp.Result || len(listResp.Users) != 1 || listResp.Users[0].ID != u2.ID {
		t.Fatalf("expected newest user %d first, got %+v", u2.ID, listResp)
	}
}

func TestUserEndpoints_ErrorCases(t *testing.T) {
	e := setupTestServer(t)

	tests := []struct {
		name       string
		method     string
		target     string
		body       string
		contentTyp string
		wantCode   int
	}{
		{
			name:       "POST missing name",
			method:     http.MethodPost,
			target:     "/users",
			body:       "",
			contentTyp: echo.MIMEApplicationForm,
			wantCode:   http.StatusBadRequest,
		},
		{
			name:     "GET user invalid id",
			method:   http.MethodGet,
			target:   "/users/abc",
			wantCode: http.StatusBadRequest,
		},
		{
			name:     "GET user not found",
			method:   http.MethodGet,
			target:   "/users/999",
			wantCode: http.StatusNotFound,
		},
		{
			name:     "GET users invalid page_num",
			method:   http.MethodGet,
			target:   "/users?page_num=abc",
			wantCode: http.StatusBadRequest,
		},
		{
			name:     "GET users zero page_size",
			method:   http.MethodGet,
			target:   "/users?page_size=0",
			wantCode: http.StatusBadRequest,
		},
		{
			name:     "GET users page_size exceeds max",
			method:   http.MethodGet,
			target:   "/users?page_size=101",
			wantCode: http.StatusBadRequest,
		},
		{
			name:       "POST oversized body",
			method:     http.MethodPost,
			target:     "/users",
			body:       "name=" + strings.Repeat("a", maxBodyBytes+10),
			contentTyp: echo.MIMEApplicationForm,
			wantCode:   http.StatusRequestEntityTooLarge,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.target, strings.NewReader(tc.body))
			if tc.contentTyp != "" {
				req.Header.Set(echo.HeaderContentType, tc.contentTyp)
			}
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, req)

			if rec.Code != tc.wantCode {
				t.Fatalf("expected status %d, got %d: %s", tc.wantCode, rec.Code, rec.Body.String())
			}
			var errResp model.ErrorResponse
			if err := json.Unmarshal(rec.Body.Bytes(), &errResp); err != nil {
				t.Fatalf("expected JSON error response: %v", err)
			}
			if errResp.Result || len(errResp.Errors) == 0 {
				t.Fatalf("expected result=false and non-empty errors, got %+v", errResp)
			}
		})
	}
}

func TestSwaggerEndpoints(t *testing.T) {
	e := setupTestServer(t)

	req := httptest.NewRequest(http.MethodGet, "/swagger", nil)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "SwaggerUIBundle") {
		t.Fatalf("expected Swagger UI HTML, got status=%d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/swagger/openapi.yaml", nil)
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "openapi: 3.0.3") {
		t.Fatalf("expected OpenAPI YAML spec, got status=%d", rec.Code)
	}
}
