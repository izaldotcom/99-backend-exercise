package handler

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/99-backend-exercise/public-api/internal/client"
	"github.com/99-backend-exercise/public-api/internal/model"
	"github.com/99-backend-exercise/public-api/internal/service"
	"github.com/labstack/echo/v4"
)

type fakeTimeoutError struct{}

func (fakeTimeoutError) Error() string   { return "i/o timeout" }
func (fakeTimeoutError) Timeout() bool   { return true }
func (fakeTimeoutError) Temporary() bool { return true }

type stubPublicService struct {
	getListingsFn   func(ctx context.Context, pageNum, pageSize int, userID *int64) ([]model.PublicListing, error)
	createUserFn    func(ctx context.Context, req model.CreateUserRequest) (*model.User, error)
	createListingFn func(ctx context.Context, req model.CreateListingRequest) (*model.Listing, error)
}

func (s *stubPublicService) GetListings(ctx context.Context, pageNum, pageSize int, userID *int64) ([]model.PublicListing, error) {
	return s.getListingsFn(ctx, pageNum, pageSize, userID)
}

func (s *stubPublicService) CreateUser(ctx context.Context, req model.CreateUserRequest) (*model.User, error) {
	return s.createUserFn(ctx, req)
}

func (s *stubPublicService) CreateListing(ctx context.Context, req model.CreateListingRequest) (*model.Listing, error) {
	return s.createListingFn(ctx, req)
}

func newTestEcho(svc service.PublicService) *echo.Echo {
	return NewServer(svc, slog.New(slog.NewTextHandler(io.Discard, nil)), false)
}

func TestPublicHandler_GetListingsContract(t *testing.T) {
	e := newTestEcho(&stubPublicService{
		getListingsFn: func(_ context.Context, pageNum, pageSize int, userID *int64) ([]model.PublicListing, error) {
			if pageNum != 1 || pageSize != 10 || userID != nil {
				t.Fatalf("unexpected params: page=%d size=%d userID=%v", pageNum, pageSize, userID)
			}
			return []model.PublicListing{
				{
					ID:          1,
					ListingType: "rent",
					Price:       6000,
					CreatedAt:   1475820997000000,
					UpdatedAt:   1475820997000000,
					User: &model.User{
						ID:        1,
						Name:      "Suresh Subramaniam",
						CreatedAt: 1475820997000000,
						UpdatedAt: 1475820997000000,
					},
				},
			}, nil
		},
	})

	req := httptest.NewRequest(http.MethodGet, "/public-api/listings", nil)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	// Verify exact JSON schema from README: result=true, embedded user, no user_id field on listing.
	var raw map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if raw["result"] != true {
		t.Fatalf("expected result=true, got %v", raw["result"])
	}
	listings := raw["listings"].([]any)
	item := listings[0].(map[string]any)
	if _, hasUserID := item["user_id"]; hasUserID {
		t.Fatalf("public listing should not expose top-level user_id, got %v", item)
	}
	userObj := item["user"].(map[string]any)
	if userObj["name"] != "Suresh Subramaniam" {
		t.Fatalf("unexpected embedded user: %v", userObj)
	}
}

func TestPublicHandler_CreateUserContract(t *testing.T) {
	e := newTestEcho(&stubPublicService{
		createUserFn: func(_ context.Context, req model.CreateUserRequest) (*model.User, error) {
			if req.Name != "Lorel Ipsum" {
				t.Fatalf("unexpected name: %q", req.Name)
			}
			return &model.User{
				ID:        1,
				Name:      req.Name,
				CreatedAt: 1475820997000000,
				UpdatedAt: 1475820997000000,
			}, nil
		},
	})

	req := httptest.NewRequest(http.MethodPost, "/public-api/users", strings.NewReader(`{"name":"Lorel Ipsum"}`))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var raw map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if len(raw) != 1 || raw["user"] == nil {
		t.Fatalf("expected exact top-level {\"user\": {...}}, got %s", rec.Body.String())
	}
}

func TestPublicHandler_CreateListingContract(t *testing.T) {
	e := newTestEcho(&stubPublicService{
		createListingFn: func(_ context.Context, req model.CreateListingRequest) (*model.Listing, error) {
			return &model.Listing{
				ID:          143,
				UserID:      req.UserID,
				ListingType: req.ListingType,
				Price:       req.Price,
				CreatedAt:   1475820997000000,
				UpdatedAt:   1475820997000000,
			}, nil
		},
	})

	body := `{"user_id":1,"listing_type":"rent","price":6000}`
	req := httptest.NewRequest(http.MethodPost, "/public-api/listings", strings.NewReader(body))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var raw map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if len(raw) != 1 || raw["listing"] == nil {
		t.Fatalf("expected exact top-level {\"listing\": {...}}, got %s", rec.Body.String())
	}
	listing := raw["listing"].(map[string]any)
	if listing["user_id"].(float64) != 1 || listing["price"].(float64) != 6000 {
		t.Fatalf("unexpected listing payload: %v", listing)
	}
}

func TestPublicHandler_ErrorMapping(t *testing.T) {
	t.Run("malformed JSON returns 400", func(t *testing.T) {
		e := newTestEcho(&stubPublicService{})
		req := httptest.NewRequest(http.MethodPost, "/public-api/users", strings.NewReader(`{invalid`))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d", rec.Code)
		}
	})

	t.Run("upstream 500 returns 502", func(t *testing.T) {
		e := newTestEcho(&stubPublicService{
			getListingsFn: func(_ context.Context, _, _ int, _ *int64) ([]model.PublicListing, error) {
				return nil, &client.UpstreamError{Service: "listing-service", StatusCode: http.StatusInternalServerError}
			},
		})
		req := httptest.NewRequest(http.MethodGet, "/public-api/listings", nil)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadGateway {
			t.Fatalf("expected 502, got %d", rec.Code)
		}
	})

	t.Run("upstream timeout returns 504", func(t *testing.T) {
		e := newTestEcho(&stubPublicService{
			getListingsFn: func(_ context.Context, _, _ int, _ *int64) ([]model.PublicListing, error) {
				return nil, &client.UpstreamError{Service: "listing-service", Err: context.DeadlineExceeded}
			},
		})
		req := httptest.NewRequest(http.MethodGet, "/public-api/listings", nil)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if rec.Code != http.StatusGatewayTimeout {
			t.Fatalf("expected 504, got %d", rec.Code)
		}
	})

	t.Run("upstream net.Error timeout returns 504", func(t *testing.T) {
		e := newTestEcho(&stubPublicService{
			getListingsFn: func(_ context.Context, _, _ int, _ *int64) ([]model.PublicListing, error) {
				return nil, &client.UpstreamError{Service: "listing-service", Err: fakeTimeoutError{}}
			},
		})
		req := httptest.NewRequest(http.MethodGet, "/public-api/listings", nil)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if rec.Code != http.StatusGatewayTimeout {
			t.Fatalf("expected 504, got %d", rec.Code)
		}
	})

	t.Run("upstream unexpected 404 returns 502", func(t *testing.T) {
		e := newTestEcho(&stubPublicService{
			getListingsFn: func(_ context.Context, _, _ int, _ *int64) ([]model.PublicListing, error) {
				return nil, &client.UpstreamError{Service: "listing-service", StatusCode: http.StatusNotFound}
			},
		})
		req := httptest.NewRequest(http.MethodGet, "/public-api/listings", nil)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadGateway {
			t.Fatalf("expected 502, got %d", rec.Code)
		}
	})

	t.Run("upstream 400 forwards 400", func(t *testing.T) {
		e := newTestEcho(&stubPublicService{
			getListingsFn: func(_ context.Context, _, _ int, _ *int64) ([]model.PublicListing, error) {
				return nil, &client.UpstreamError{
					Service:    "listing-service",
					StatusCode: http.StatusBadRequest,
					Errors:     []string{"invalid page_num"},
				}
			},
		})
		req := httptest.NewRequest(http.MethodGet, "/public-api/listings", nil)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d", rec.Code)
		}
	})

	t.Run("oversized JSON body returns 413", func(t *testing.T) {
		e := newTestEcho(&stubPublicService{})
		largeBody := `{"name":"` + strings.Repeat("a", maxBodyBytes+10) + `"}`
		req := httptest.NewRequest(http.MethodPost, "/public-api/users", strings.NewReader(largeBody))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if rec.Code != http.StatusRequestEntityTooLarge {
			t.Fatalf("expected 413, got %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("invalid query params return 400", func(t *testing.T) {
		e := newTestEcho(&stubPublicService{})
		for _, target := range []string{
			"/public-api/listings?page_num=abc",
			"/public-api/listings?page_size=abc",
			"/public-api/listings?user_id=0",
		} {
			req := httptest.NewRequest(http.MethodGet, target, nil)
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, req)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("%s expected 400, got %d", target, rec.Code)
			}
		}
	})
}

func TestPublicHandler_SwaggerEndpoints(t *testing.T) {
	e := newTestEcho(&stubPublicService{})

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

func TestPublicHandler_PropagatesRequestIDIntoContext(t *testing.T) {
	var capturedRID string
	e := newTestEcho(&stubPublicService{
		getListingsFn: func(ctx context.Context, _, _ int, _ *int64) ([]model.PublicListing, error) {
			capturedRID = client.RequestIDFromContext(ctx)
			return []model.PublicListing{}, nil
		},
	})

	req := httptest.NewRequest(http.MethodGet, "/public-api/listings", nil)
	req.Header.Set(echo.HeaderXRequestID, "incoming-rid-42")
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	if capturedRID != "incoming-rid-42" {
		t.Fatalf("expected request ID in context to be incoming-rid-42, got %q", capturedRID)
	}
}
