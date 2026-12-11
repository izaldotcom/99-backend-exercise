package handler

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strconv"

	"github.com/99-backend-exercise/public-api/internal/client"
	"github.com/99-backend-exercise/public-api/internal/docs"
	"github.com/99-backend-exercise/public-api/internal/model"
	"github.com/99-backend-exercise/public-api/internal/service"
	"github.com/labstack/echo/v4"
	"github.com/labstack/echo/v4/middleware"
)

const (
	defaultPageNum  = 1
	defaultPageSize = 10
	maxBodyBytes    = 1 << 20 // 1 MiB
)

// PublicHandler handles external HTTP requests for the public API layer.
type PublicHandler struct {
	svc    service.PublicService
	logger *slog.Logger
}

// NewPublicHandler creates a new PublicHandler.
func NewPublicHandler(svc service.PublicService, logger *slog.Logger) *PublicHandler {
	if logger == nil {
		logger = slog.Default()
	}
	return &PublicHandler{
		svc:    svc,
		logger: logger,
	}
}

// NewServer constructs and configures the Echo HTTP server with routes and middlewares.
func NewServer(svc service.PublicService, logger *slog.Logger, debug bool) *echo.Echo {
	if logger == nil {
		logger = slog.Default()
	}

	e := echo.New()
	e.HideBanner = true
	e.HidePort = true
	e.Debug = debug

	e.Use(middleware.RequestID())
	e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			if rid := c.Response().Header().Get(echo.HeaderXRequestID); rid != "" {
				ctx := client.WithRequestID(c.Request().Context(), rid)
				c.SetRequest(c.Request().WithContext(ctx))
			}
			return next(c)
		}
	})
	e.Use(middleware.Recover())
	e.Use(middleware.CORS())
	e.Use(middleware.RequestLoggerWithConfig(middleware.RequestLoggerConfig{
		LogStatus:    true,
		LogURI:       true,
		LogMethod:    true,
		LogLatency:   true,
		LogRequestID: true,
		LogError:     true,
		HandleError:  true,
		LogValuesFunc: func(c echo.Context, v middleware.RequestLoggerValues) error {
			attrs := []slog.Attr{
				slog.String("request_id", v.RequestID),
				slog.String("method", v.Method),
				slog.String("uri", v.URI),
				slog.Int("status", v.Status),
				slog.Duration("latency", v.Latency),
			}
			if v.Error != nil {
				attrs = append(attrs, slog.String("error", v.Error.Error()))
				logger.LogAttrs(context.Background(), slog.LevelError, "http request error", attrs...)
			} else {
				logger.LogAttrs(context.Background(), slog.LevelInfo, "http request", attrs...)
			}
			return nil
		},
	}))

	h := NewPublicHandler(svc, logger)
	h.RegisterRoutes(e)
	docs.RegisterSwaggerRoutes(e)

	return e
}

// RegisterRoutes attaches all public API endpoints to the Echo router.
func (h *PublicHandler) RegisterRoutes(e *echo.Echo) {
	g := e.Group("/public-api")
	g.GET("/ping", h.Ping)
	g.GET("/listings", h.GetListings)
	g.POST("/users", h.CreateUser)
	g.POST("/listings", h.CreateListing)
}

// Ping handles GET /public-api/ping.
func (h *PublicHandler) Ping(c echo.Context) error {
	return c.String(http.StatusOK, "pong!")
}

// GetListings handles GET /public-api/listings.
func (h *PublicHandler) GetListings(c echo.Context) error {
	pageNum, err := parseQueryInt(c.QueryParam("page_num"), defaultPageNum)
	if err != nil {
		return writeError(c, http.StatusBadRequest, "invalid page_num")
	}

	pageSize, err := parseQueryInt(c.QueryParam("page_size"), defaultPageSize)
	if err != nil {
		return writeError(c, http.StatusBadRequest, "invalid page_size")
	}

	var userID *int64
	if rawUserID := c.QueryParam("user_id"); rawUserID != "" {
		parsed, err := strconv.ParseInt(rawUserID, 10, 64)
		if err != nil || parsed < 1 {
			return writeError(c, http.StatusBadRequest, "invalid user_id")
		}
		userID = &parsed
	}

	listings, err := h.svc.GetListings(c.Request().Context(), pageNum, pageSize, userID)
	if err != nil {
		return h.handleServiceError(c, err)
	}

	return c.JSON(http.StatusOK, model.GetPublicListingsResponse{
		Result:   true,
		Listings: listings,
	})
}

// CreateUser handles POST /public-api/users (JSON body).
func (h *PublicHandler) CreateUser(c echo.Context) error {
	var req model.CreateUserRequest
	if err := decodeJSON(c, &req); err != nil {
		return handleDecodeError(c, err)
	}

	user, err := h.svc.CreateUser(c.Request().Context(), req)
	if err != nil {
		return h.handleServiceError(c, err)
	}

	return c.JSON(http.StatusOK, model.CreatePublicUserResponse{
		User: *user,
	})
}

// CreateListing handles POST /public-api/listings (JSON body).
func (h *PublicHandler) CreateListing(c echo.Context) error {
	var req model.CreateListingRequest
	if err := decodeJSON(c, &req); err != nil {
		return handleDecodeError(c, err)
	}

	listing, err := h.svc.CreateListing(c.Request().Context(), req)
	if err != nil {
		return h.handleServiceError(c, err)
	}

	return c.JSON(http.StatusOK, model.CreatePublicListingResponse{
		Listing: *listing,
	})
}

func (h *PublicHandler) handleServiceError(c echo.Context, err error) error {
	var valErr *service.ValidationError
	if errors.As(err, &valErr) {
		return c.JSON(http.StatusBadRequest, model.ErrorResponse{
			Result: false,
			Errors: valErr.Errors,
		})
	}

	var uerr *client.UpstreamError
	if errors.As(err, &uerr) {
		if uerr.StatusCode == http.StatusBadRequest {
			msgs := uerr.Errors
			if len(msgs) == 0 {
				msgs = []string{http.StatusText(uerr.StatusCode)}
			}
			return c.JSON(http.StatusBadRequest, model.ErrorResponse{
				Result: false,
				Errors: msgs,
			})
		}

		h.logger.Error("downstream service error",
			slog.String("service", uerr.Service),
			slog.Int("status_code", uerr.StatusCode),
			slog.String("error", uerr.Error()),
		)

		if isTimeoutError(uerr.Err) {
			return writeError(c, http.StatusGatewayTimeout, "downstream service timed out")
		}
		return writeError(c, http.StatusBadGateway, "downstream service unavailable")
	}

	if isTimeoutError(err) {
		return writeError(c, http.StatusGatewayTimeout, "downstream service timed out")
	}
	if errors.Is(err, context.Canceled) {
		h.logger.Info("request canceled by client")
		return writeError(c, 499, "request canceled")
	}

	h.logger.Error("internal error", slog.String("error", err.Error()))
	return writeError(c, http.StatusInternalServerError, "internal server error")
}

func isTimeoutError(err error) bool {
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	var netErr net.Error
	return errors.As(err, &netErr) && netErr.Timeout()
}

func decodeJSON(c echo.Context, dst any) error {
	body := http.MaxBytesReader(c.Response(), c.Request().Body, maxBodyBytes)
	dec := json.NewDecoder(body)
	if err := dec.Decode(dst); err != nil {
		return err
	}
	// Reject trailing garbage after the first JSON object.
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return errors.New("unexpected trailing data")
	}
	return nil
}

func handleDecodeError(c echo.Context, err error) error {
	var maxBytesErr *http.MaxBytesError
	if errors.As(err, &maxBytesErr) {
		return writeError(c, http.StatusRequestEntityTooLarge, "request body too large")
	}
	return writeError(c, http.StatusBadRequest, "invalid JSON request body")
}

func parseQueryInt(raw string, fallback int) (int, error) {
	if raw == "" {
		return fallback, nil
	}
	return strconv.Atoi(raw)
}

func writeError(c echo.Context, status int, msgs ...string) error {
	return c.JSON(status, model.ErrorResponse{
		Result: false,
		Errors: msgs,
	})
}
