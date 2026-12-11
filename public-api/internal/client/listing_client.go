package client

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/99-backend-exercise/public-api/internal/model"
)

const listingServiceName = "listing-service"

// ListingClient defines REST API operations against the Listing Service.
type ListingClient interface {
	GetListings(ctx context.Context, pageNum, pageSize int, userID *int64) ([]model.Listing, error)
	CreateListing(ctx context.Context, req model.CreateListingRequest) (*model.Listing, error)
}

// HTTPListingClient is the HTTP implementation of ListingClient.
type HTTPListingClient struct {
	baseURL    string
	httpClient *http.Client
}

// NewHTTPListingClient creates a new Listing Service REST client.
func NewHTTPListingClient(baseURL string, httpClient *http.Client) *HTTPListingClient {
	if httpClient == nil {
		httpClient = NewHTTPClient(0)
	}
	return &HTTPListingClient{
		baseURL:    strings.TrimRight(baseURL, "/"),
		httpClient: httpClient,
	}
}

type getListingsUpstreamResponse struct {
	Result   bool            `json:"result"`
	Listings []model.Listing `json:"listings"`
}

type createListingUpstreamResponse struct {
	Result  bool          `json:"result"`
	Listing model.Listing `json:"listing"`
}

// GetListings calls GET /listings on the Listing Service.
func (c *HTTPListingClient) GetListings(ctx context.Context, pageNum, pageSize int, userID *int64) ([]model.Listing, error) {
	params := url.Values{}
	params.Set("page_num", strconv.Itoa(pageNum))
	params.Set("page_size", strconv.Itoa(pageSize))
	if userID != nil {
		params.Set("user_id", strconv.FormatInt(*userID, 10))
	}

	endpoint := fmt.Sprintf("%s/listings?%s", c.baseURL, params.Encode())
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, &UpstreamError{Service: listingServiceName, Err: err}
	}
	attachRequestID(ctx, httpReq)

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return nil, &UpstreamError{Service: listingServiceName, Err: err}
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return nil, &UpstreamError{Service: listingServiceName, StatusCode: resp.StatusCode, Err: err}
	}

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return nil, &UpstreamError{
			Service:    listingServiceName,
			StatusCode: resp.StatusCode,
			Errors:     parseErrorPayload(body),
		}
	}

	var parsed getListingsUpstreamResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, &UpstreamError{Service: listingServiceName, StatusCode: http.StatusBadGateway, Err: err}
	}
	if !parsed.Result {
		return nil, &UpstreamError{
			Service:    listingServiceName,
			StatusCode: http.StatusBadGateway,
			Errors:     parseErrorPayload(body),
		}
	}

	if parsed.Listings == nil {
		return make([]model.Listing, 0), nil
	}
	return parsed.Listings, nil
}

// CreateListing calls POST /listings (application/x-www-form-urlencoded) on the Listing Service.
func (c *HTTPListingClient) CreateListing(ctx context.Context, req model.CreateListingRequest) (*model.Listing, error) {
	form := url.Values{}
	form.Set("user_id", strconv.FormatInt(req.UserID, 10))
	form.Set("listing_type", req.ListingType)
	form.Set("price", strconv.FormatInt(req.Price, 10))

	endpoint := fmt.Sprintf("%s/listings", c.baseURL)
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, &UpstreamError{Service: listingServiceName, Err: err}
	}
	httpReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	attachRequestID(ctx, httpReq)

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return nil, &UpstreamError{Service: listingServiceName, Err: err}
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return nil, &UpstreamError{Service: listingServiceName, StatusCode: resp.StatusCode, Err: err}
	}

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return nil, &UpstreamError{
			Service:    listingServiceName,
			StatusCode: resp.StatusCode,
			Errors:     parseErrorPayload(body),
		}
	}

	var parsed createListingUpstreamResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, &UpstreamError{Service: listingServiceName, StatusCode: http.StatusBadGateway, Err: err}
	}
	if !parsed.Result {
		return nil, &UpstreamError{
			Service:    listingServiceName,
			StatusCode: http.StatusBadGateway,
			Errors:     parseErrorPayload(body),
		}
	}

	return &parsed.Listing, nil
}
