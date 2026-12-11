package model

// User represents a user entity stored by the user service.
type User struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	CreatedAt int64  `json:"created_at"`
	UpdatedAt int64  `json:"updated_at"`
}

// GetUsersResponse is the JSON payload for GET /users.
type GetUsersResponse struct {
	Result bool   `json:"result"`
	Users  []User `json:"users"`
}

// UserResponse is the JSON payload for GET /users/{id} and POST /users.
type UserResponse struct {
	Result bool `json:"result"`
	User   User `json:"user"`
}

// ErrorResponse is the standardized JSON error payload.
type ErrorResponse struct {
	Result bool     `json:"result"`
	Errors []string `json:"errors"`
}
