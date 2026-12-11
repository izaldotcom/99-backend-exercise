package handler

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/99-backend-exercise/user-service/internal/docs"
	"github.com/99-backend-exercise/user-service/internal/model"
	"github.com/99-backend-exercise/user-service/internal/service"
	"github.com/labstack/echo/v4"
	"github.com/labstack/echo/v4/middleware"
)

const (
	defaultPageNum  = 1
	defaultPageSize = 10
	maxBodyBytes    = 1 << 20 // 1 MiB
)

// UserHandler handles HTTP requests for the user service.
type UserHandler struct {
	svc    service.UserService
	logger *slog.Logger
}

// NewUserHandler creates a new UserHandler.
func NewUserHandler(svc service.UserService, logger *slog.Logger) *UserHandler {
	if logger == nil {
		logger = slog.Default()
	}
	return &UserHandler{
		svc:    svc,
		logger: logger,
	}
}

// NewServer constructs and configures the Echo HTTP server with routes and middlewares.
func NewServer(svc service.UserService, logger *slog.Logger, debug bool) *echo.Echo {
	if logger == nil {
		logger = slog.Default()
	}

	e := echo.New()
	e.HideBanner = true
	e.HidePort = true
	e.Debug = debug

	e.Use(middleware.RequestID())
	e.Use(middleware.Recover())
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

	h := NewUserHandler(svc, logger)
	h.RegisterRoutes(e)
	docs.RegisterSwaggerRoutes(e)

	return e
}

// RegisterRoutes attaches all user-service endpoints to the Echo router.
func (h *UserHandler) RegisterRoutes(e *echo.Echo) {
	e.GET("/users/ping", h.Ping)
	e.GET("/users", h.GetUsers)
	e.GET("/users/:id", h.GetUserByID)
	e.POST("/users", h.CreateUser)
}

// Ping handles GET /users/ping.
func (h *UserHandler) Ping(c echo.Context) error {
	return c.String(http.StatusOK, "pong!")
}

// GetUsers handles GET /users?page_num=1&page_size=10.
func (h *UserHandler) GetUsers(c echo.Context) error {
	pageNum, err := parseQueryInt(c.QueryParam("page_num"), defaultPageNum)
	if err != nil {
		return writeError(c, http.StatusBadRequest, "invalid page_num")
	}

	pageSize, err := parseQueryInt(c.QueryParam("page_size"), defaultPageSize)
	if err != nil {
		return writeError(c, http.StatusBadRequest, "invalid page_size")
	}

	users, err := h.svc.GetUsers(c.Request().Context(), pageNum, pageSize)
	if err != nil {
		return h.handleServiceError(c, err)
	}

	return c.JSON(http.StatusOK, model.GetUsersResponse{
		Result: true,
		Users:  users,
	})
}

// GetUserByID handles GET /users/:id.
func (h *UserHandler) GetUserByID(c echo.Context) error {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id < 1 {
		return writeError(c, http.StatusBadRequest, "invalid user id")
	}

	user, err := h.svc.GetUserByID(c.Request().Context(), id)
	if err != nil {
		return h.handleServiceError(c, err)
	}

	return c.JSON(http.StatusOK, model.UserResponse{
		Result: true,
		User:   *user,
	})
}

// CreateUser handles POST /users (application/x-www-form-urlencoded).
func (h *UserHandler) CreateUser(c echo.Context) error {
	c.Request().Body = http.MaxBytesReader(c.Response(), c.Request().Body, maxBodyBytes)
	if err := c.Request().ParseForm(); err != nil {
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			return writeError(c, http.StatusRequestEntityTooLarge, "request body too large")
		}
		return writeError(c, http.StatusBadRequest, "invalid form request body")
	}

	name := c.Request().FormValue("name")

	user, err := h.svc.CreateUser(c.Request().Context(), name)
	if err != nil {
		return h.handleServiceError(c, err)
	}

	return c.JSON(http.StatusOK, model.UserResponse{
		Result: true,
		User:   *user,
	})
}

func (h *UserHandler) handleServiceError(c echo.Context, err error) error {
	var valErr *service.ValidationError
	if errors.As(err, &valErr) {
		return c.JSON(http.StatusBadRequest, model.ErrorResponse{
			Result: false,
			Errors: valErr.Errors,
		})
	}

	if errors.Is(err, service.ErrUserNotFound) {
		return writeError(c, http.StatusNotFound, "user not found")
	}

	h.logger.Error("internal service error", slog.String("error", err.Error()))
	return writeError(c, http.StatusInternalServerError, "internal server error")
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
