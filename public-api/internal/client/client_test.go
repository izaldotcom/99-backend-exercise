package client

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/99-backend-exercise/public-api/internal/model"
)

func TestHTTPListingClient_GetListings(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/listings" {
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		q := r.URL.Query()
		if q.Get("page_num") != "2" || q.Get("page_size") != "5" || q.Get("user_id") != "7" {
			t.Fatalf("unexpected query params: %s", r.URL.RawQuery)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"result": true,
			"listings": []map[string]any{
				{
					"id":           10,
					"user_id":      7,
					"listing_type": "rent",
					"price":        6000,
					"created_at":   1475820997000000,
					"updated_at":   1475820997000000,
				},
			},
		})
	}))
	defer srv.Close()

	c := NewHTTPListingClient(srv.URL, srv.Client())
	uid := int64(7)
	listings, err := c.GetListings(context.Background(), 2, 5, &uid)
	if err != nil {
		t.Fatalf("GetListings failed: %v", err)
	}
	if len(listings) != 1 || listings[0].ID != 10 || listings[0].UserID != 7 {
		t.Fatalf("unexpected listings: %+v", listings)
	}
}

func TestHTTPListingClient_CreateListing(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/listings" {
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		if ct := r.Header.Get("Content-Type"); ct != "application/x-www-form-urlencoded" {
			t.Fatalf("expected form-urlencoded Content-Type, got %q", ct)
		}
		if err := r.ParseForm(); err != nil {
			t.Fatalf("parse form: %v", err)
		}
		if r.FormValue("user_id") != "1" || r.FormValue("listing_type") != "sale" || r.FormValue("price") != "500000" {
			t.Fatalf("unexpected form values: %v", r.Form)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"result": true,
			"listing": map[string]any{
				"id":           143,
				"user_id":      1,
				"listing_type": "sale",
				"price":        500000,
				"created_at":   1475820997000000,
				"updated_at":   1475820997000000,
			},
		})
	}))
	defer srv.Close()

	c := NewHTTPListingClient(srv.URL, srv.Client())
	listing, err := c.CreateListing(context.Background(), model.CreateListingRequest{
		UserID:      1,
		ListingType: "sale",
		Price:       500000,
	})
	if err != nil {
		t.Fatalf("CreateListing failed: %v", err)
	}
	if listing.ID != 143 || listing.ListingType != "sale" || listing.Price != 500000 {
		t.Fatalf("unexpected listing: %+v", listing)
	}
}

func TestHTTPListingClient_ParsesStringAndArrayErrors(t *testing.T) {
	// listing_service.py returns a string on GET error and []string on POST error.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		if r.Method == http.MethodGet {
			_, _ = w.Write([]byte(`{"result":false,"errors":"invalid page_num"}`))
			return
		}
		_, _ = w.Write([]byte(`{"result":false,"errors":["price must be greater than 0"]}`))
	}))
	defer srv.Close()

	c := NewHTTPListingClient(srv.URL, srv.Client())

	_, err := c.GetListings(context.Background(), 1, 10, nil)
	uerr, ok := err.(*UpstreamError)
	if !ok || uerr.StatusCode != http.StatusBadRequest || len(uerr.Errors) != 1 || uerr.Errors[0] != "invalid page_num" {
		t.Fatalf("expected string error parsed, got %#v", err)
	}

	_, err = c.CreateListing(context.Background(), model.CreateListingRequest{UserID: 1, ListingType: "rent", Price: 0})
	uerr, ok = err.(*UpstreamError)
	if !ok || uerr.StatusCode != http.StatusBadRequest || len(uerr.Errors) != 1 || uerr.Errors[0] != "price must be greater than 0" {
		t.Fatalf("expected array error parsed, got %#v", err)
	}
}

func TestHTTPUserClient_GetAndCreate(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/users/1":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"result": true,
				"user": map[string]any{
					"id":         1,
					"name":       "Suresh Subramaniam",
					"created_at": 1475820997000000,
					"updated_at": 1475820997000000,
				},
			})
		case r.Method == http.MethodGet && r.URL.Path == "/users/999":
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"result":false,"errors":["user not found"]}`))
		case r.Method == http.MethodPost && r.URL.Path == "/users":
			if ct := r.Header.Get("Content-Type"); ct != "application/x-www-form-urlencoded" {
				t.Fatalf("expected form-urlencoded Content-Type, got %q", ct)
			}
			_ = r.ParseForm()
			if r.FormValue("name") != "Lorel Ipsum" {
				t.Fatalf("unexpected form name: %q", r.FormValue("name"))
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"result": true,
				"user": map[string]any{
					"id":         2,
					"name":       "Lorel Ipsum",
					"created_at": 1475820997000000,
					"updated_at": 1475820997000000,
				},
			})
		default:
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
	}))
	defer srv.Close()

	c := NewHTTPUserClient(srv.URL, srv.Client())

	u, err := c.GetUserByID(context.Background(), 1)
	if err != nil || u.ID != 1 || u.Name != "Suresh Subramaniam" {
		t.Fatalf("unexpected user: %+v, err=%v", u, err)
	}

	_, err = c.GetUserByID(context.Background(), 999)
	if !IsNotFound(err) {
		t.Fatalf("expected IsNotFound=true, got %v", err)
	}

	created, err := c.CreateUser(context.Background(), "Lorel Ipsum")
	if err != nil || created.ID != 2 || created.Name != "Lorel Ipsum" {
		t.Fatalf("unexpected created user: %+v, err=%v", created, err)
	}
}

func TestHTTPClients_PropagateRequestID(t *testing.T) {
	var seenHeaders []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenHeaders = append(seenHeaders, r.Header.Get(requestIDHeader))
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/listings":
			if r.Method == http.MethodGet {
				_, _ = w.Write([]byte(`{"result":true,"listings":[]}`))
				return
			}
			_, _ = w.Write([]byte(`{"result":true,"listing":{"id":1,"user_id":1,"listing_type":"rent","price":100,"created_at":1,"updated_at":1}}`))
		case "/users/1", "/users":
			_, _ = w.Write([]byte(`{"result":true,"user":{"id":1,"name":"Alice","created_at":1,"updated_at":1}}`))
		}
	}))
	defer srv.Close()

	ctx := WithRequestID(context.Background(), "req-trace-123")
	lc := NewHTTPListingClient(srv.URL, srv.Client())
	uc := NewHTTPUserClient(srv.URL, srv.Client())

	if _, err := lc.GetListings(ctx, 1, 10, nil); err != nil {
		t.Fatalf("GetListings failed: %v", err)
	}
	if _, err := lc.CreateListing(ctx, model.CreateListingRequest{UserID: 1, ListingType: "rent", Price: 100}); err != nil {
		t.Fatalf("CreateListing failed: %v", err)
	}
	if _, err := uc.GetUserByID(ctx, 1); err != nil {
		t.Fatalf("GetUserByID failed: %v", err)
	}
	if _, err := uc.CreateUser(ctx, "Alice"); err != nil {
		t.Fatalf("CreateUser failed: %v", err)
	}

	if len(seenHeaders) != 4 {
		t.Fatalf("expected 4 downstream requests, got %d", len(seenHeaders))
	}
	for i, got := range seenHeaders {
		if got != "req-trace-123" {
			t.Fatalf("request %d expected X-Request-ID=req-trace-123, got %q", i, got)
		}
	}
}

func TestNewHTTPClient_PreservesDefaultTransportDefaults(t *testing.T) {
	c := NewHTTPClient(0)
	tr, ok := c.Transport.(*http.Transport)
	if !ok {
		t.Fatalf("expected *http.Transport, got %T", c.Transport)
	}
	if tr.MaxIdleConns != 100 || tr.MaxIdleConnsPerHost != 20 {
		t.Fatalf("unexpected idle conn settings: max=%d perHost=%d", tr.MaxIdleConns, tr.MaxIdleConnsPerHost)
	}
	if tr.TLSHandshakeTimeout == 0 || tr.DialContext == nil {
		t.Fatalf("expected cloned DefaultTransport defaults to be preserved: tls=%v dial=%v", tr.TLSHandshakeTimeout, tr.DialContext != nil)
	}
}
