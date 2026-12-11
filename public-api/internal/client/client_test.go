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
