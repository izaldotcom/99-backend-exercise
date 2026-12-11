package model

// User represents a user returned by the user service.
type User struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	CreatedAt int64  `json:"created_at"`
	UpdatedAt int64  `json:"updated_at"`
}

// Listing represents a listing returned by the listing service.
type Listing struct {
	ID          int64  `json:"id"`
	UserID      int64  `json:"user_id"`
	ListingType string `json:"listing_type"`
	Price       int64  `json:"price"`
	CreatedAt   int64  `json:"created_at"`
	UpdatedAt   int64  `json:"updated_at"`
}

// PublicListing represents an enriched listing returned by GET /public-api/listings.
// Note: user_id is replaced by the embedded user object as specified in the API contract.
type PublicListing struct {
	ID          int64  `json:"id"`
	ListingType string `json:"listing_type"`
	Price       int64  `json:"price"`
	CreatedAt   int64  `json:"created_at"`
	UpdatedAt   int64  `json:"updated_at"`
	User        *User  `json:"user"`
}

// CreateUserRequest is the JSON request body for POST /public-api/users.
type CreateUserRequest struct {
	Name string `json:"name"`
}

// CreateListingRequest is the JSON request body for POST /public-api/listings.
type CreateListingRequest struct {
	UserID      int64  `json:"user_id"`
	ListingType string `json:"listing_type"`
	Price       int64  `json:"price"`
}

// GetPublicListingsResponse is the JSON response for GET /public-api/listings.
type GetPublicListingsResponse struct {
	Result   bool            `json:"result"`
	Listings []PublicListing `json:"listings"`
}

// CreatePublicUserResponse is the JSON response for POST /public-api/users.
type CreatePublicUserResponse struct {
	User User `json:"user"`
}

// CreatePublicListingResponse is the JSON response for POST /public-api/listings.
type CreatePublicListingResponse struct {
	Listing Listing `json:"listing"`
}

// ErrorResponse is the JSON error payload returned by the public API.
type ErrorResponse struct {
	Result bool     `json:"result"`
	Errors []string `json:"errors"`
}
