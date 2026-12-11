package client

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/99-backend-exercise/public-api/internal/model"
)

const userServiceName = "user-service"

// UserClient defines REST API operations against the User Service.
type UserClient interface {
	GetUserByID(ctx context.Context, id int64) (*model.User, error)
	CreateUser(ctx context.Context, name string) (*model.User, error)
}

// HTTPUserClient is the HTTP implementation of UserClient.
type HTTPUserClient struct {
	baseURL    string
	httpClient *http.Client
}

// NewHTTPUserClient creates a new User Service REST client.
func NewHTTPUserClient(baseURL string, httpClient *http.Client) *HTTPUserClient {
	if httpClient == nil {
		httpClient = NewHTTPClient(0)
	}
	return &HTTPUserClient{
		baseURL:    strings.TrimRight(baseURL, "/"),
		httpClient: httpClient,
	}
}

type userUpstreamResponse struct {
	Result bool       `json:"result"`
	User   model.User `json:"user"`
}

// GetUserByID calls GET /users/{id} on the User Service.
func (c *HTTPUserClient) GetUserByID(ctx context.Context, id int64) (*model.User, error) {
	endpoint := fmt.Sprintf("%s/users/%d", c.baseURL, id)
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, &UpstreamError{Service: userServiceName, Err: err}
	}
	attachRequestID(ctx, httpReq)

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return nil, &UpstreamError{Service: userServiceName, Err: err}
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return nil, &UpstreamError{Service: userServiceName, StatusCode: resp.StatusCode, Err: err}
	}

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return nil, &UpstreamError{
			Service:    userServiceName,
			StatusCode: resp.StatusCode,
			Errors:     parseErrorPayload(body),
		}
	}

	var parsed userUpstreamResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, &UpstreamError{Service: userServiceName, StatusCode: http.StatusBadGateway, Err: err}
	}
	if !parsed.Result {
		return nil, &UpstreamError{
			Service:    userServiceName,
			StatusCode: http.StatusBadGateway,
			Errors:     parseErrorPayload(body),
		}
	}

	return &parsed.User, nil
}

// CreateUser calls POST /users (application/x-www-form-urlencoded) on the User Service.
func (c *HTTPUserClient) CreateUser(ctx context.Context, name string) (*model.User, error) {
	form := url.Values{}
	form.Set("name", name)

	endpoint := fmt.Sprintf("%s/users", c.baseURL)
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, &UpstreamError{Service: userServiceName, Err: err}
	}
	httpReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	attachRequestID(ctx, httpReq)

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return nil, &UpstreamError{Service: userServiceName, Err: err}
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return nil, &UpstreamError{Service: userServiceName, StatusCode: resp.StatusCode, Err: err}
	}

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return nil, &UpstreamError{
			Service:    userServiceName,
			StatusCode: resp.StatusCode,
			Errors:     parseErrorPayload(body),
		}
	}

	var parsed userUpstreamResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, &UpstreamError{Service: userServiceName, StatusCode: http.StatusBadGateway, Err: err}
	}
	if !parsed.Result {
		return nil, &UpstreamError{
			Service:    userServiceName,
			StatusCode: http.StatusBadGateway,
			Errors:     parseErrorPayload(body),
		}
	}

	return &parsed.User, nil
}
