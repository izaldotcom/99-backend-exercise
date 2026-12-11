package service

import (
	"context"
	"log/slog"
	"math"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/99-backend-exercise/public-api/internal/client"
	"github.com/99-backend-exercise/public-api/internal/model"
)

const (
	maxUserFetchConcurrency = 10
	maxPageSize             = 100
	maxNameLength           = 255
)

// ValidationError carries one or more client input validation errors.
type ValidationError struct {
	Errors []string
}

func (e *ValidationError) Error() string {
	return strings.Join(e.Errors, "; ")
}

// PublicService orchestrates calls across Listing Service and User Service.
type PublicService interface {
	GetListings(ctx context.Context, pageNum, pageSize int, userID *int64) ([]model.PublicListing, error)
	CreateUser(ctx context.Context, req model.CreateUserRequest) (*model.User, error)
	CreateListing(ctx context.Context, req model.CreateListingRequest) (*model.Listing, error)
}

type publicService struct {
	listingClient client.ListingClient
	userClient    client.UserClient
	logger        *slog.Logger
}

// NewPublicService creates a PublicService wired to the downstream service clients.
func NewPublicService(listingClient client.ListingClient, userClient client.UserClient, logger *slog.Logger) PublicService {
	if logger == nil {
		logger = slog.Default()
	}
	return &publicService{
		listingClient: listingClient,
		userClient:    userClient,
		logger:        logger,
	}
}

func (s *publicService) GetListings(ctx context.Context, pageNum, pageSize int, userID *int64) ([]model.PublicListing, error) {
	var errs []string
	if pageNum < 1 {
		errs = append(errs, "invalid page_num")
	}
	if pageSize < 1 || pageSize > maxPageSize {
		errs = append(errs, "invalid page_size")
	}
	if pageNum >= 1 && pageSize >= 1 && pageSize <= maxPageSize && pageNum-1 > math.MaxInt/pageSize {
		errs = append(errs, "invalid page_num")
	}
	if userID != nil && *userID < 1 {
		errs = append(errs, "invalid user_id")
	}
	if len(errs) > 0 {
		return nil, &ValidationError{Errors: errs}
	}

	listings, err := s.listingClient.GetListings(ctx, pageNum, pageSize, userID)
	if err != nil {
		return nil, err
	}
	if len(listings) == 0 {
		return make([]model.PublicListing, 0), nil
	}

	usersByID, err := s.fetchUsersForListings(ctx, listings)
	if err != nil {
		return nil, err
	}

	result := make([]model.PublicListing, len(listings))
	for i, l := range listings {
		result[i] = model.PublicListing{
			ID:          l.ID,
			ListingType: l.ListingType,
			Price:       l.Price,
			CreatedAt:   l.CreatedAt,
			UpdatedAt:   l.UpdatedAt,
			User:        usersByID[l.UserID],
		}
	}
	return result, nil
}

// fetchUsersForListings deduplicates user IDs and fetches users concurrently with bounded parallelism.
func (s *publicService) fetchUsersForListings(ctx context.Context, listings []model.Listing) (map[int64]*model.User, error) {
	uniqueIDs := make([]int64, 0, len(listings))
	seen := make(map[int64]struct{}, len(listings))
	for _, l := range listings {
		if _, ok := seen[l.UserID]; !ok {
			seen[l.UserID] = struct{}{}
			uniqueIDs = append(uniqueIDs, l.UserID)
		}
	}

	fetchCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	usersByID := make(map[int64]*model.User, len(uniqueIDs))
	var (
		mu       sync.Mutex
		wg       sync.WaitGroup
		firstErr error
		errOnce  sync.Once
		sem      = make(chan struct{}, maxUserFetchConcurrency)
	)

loop:
	for _, uid := range uniqueIDs {
		if fetchCtx.Err() != nil {
			break
		}

		select {
		case sem <- struct{}{}:
		case <-fetchCtx.Done():
			break loop
		}

		uid := uid
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() { <-sem }()

			user, err := s.userClient.GetUserByID(fetchCtx, uid)
			if err != nil {
				// Gracefully degrade if a listing references a deleted or missing user.
				if client.IsNotFound(err) {
					s.logger.Warn("user referenced by listing not found", slog.Int64("user_id", uid))
					return
				}
				errOnce.Do(func() {
					firstErr = err
					cancel()
				})
				return
			}

			mu.Lock()
			usersByID[uid] = user
			mu.Unlock()
		}()
	}

	wg.Wait()
	if firstErr != nil {
		return nil, firstErr
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return usersByID, nil
}

func (s *publicService) CreateUser(ctx context.Context, req model.CreateUserRequest) (*model.User, error) {
	trimmedName := strings.TrimSpace(req.Name)
	if trimmedName == "" {
		return nil, &ValidationError{Errors: []string{"name is required"}}
	}
	if utf8.RuneCountInString(trimmedName) > maxNameLength {
		return nil, &ValidationError{Errors: []string{"name must be at most 255 characters"}}
	}
	return s.userClient.CreateUser(ctx, trimmedName)
}

func (s *publicService) CreateListing(ctx context.Context, req model.CreateListingRequest) (*model.Listing, error) {
	var errs []string
	if req.UserID < 1 {
		errs = append(errs, "invalid user_id")
	}
	if req.ListingType != "rent" && req.ListingType != "sale" {
		errs = append(errs, "invalid listing_type. Supported values: 'rent', 'sale'")
	}
	if req.Price < 1 {
		errs = append(errs, "price must be greater than 0")
	}
	if len(errs) > 0 {
		return nil, &ValidationError{Errors: errs}
	}

	// Enforce cross-service referential integrity at the orchestration layer.
	if _, err := s.userClient.GetUserByID(ctx, req.UserID); err != nil {
		if client.IsNotFound(err) {
			return nil, &ValidationError{Errors: []string{"user not found"}}
		}
		return nil, err
	}

	return s.listingClient.CreateListing(ctx, req)
}
