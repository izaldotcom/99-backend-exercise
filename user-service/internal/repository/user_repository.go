package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/99-backend-exercise/user-service/internal/model"
)

// ErrUserNotFound indicates that no user exists with the given ID.
var ErrUserNotFound = errors.New("user not found")

// UserRepository defines persistence operations for users.
type UserRepository interface {
	FindAll(ctx context.Context, limit, offset int) ([]model.User, error)
	FindByID(ctx context.Context, id int64) (*model.User, error)
	Create(ctx context.Context, name string, nowMicro int64) (*model.User, error)
}

// SQLiteUserRepository implements UserRepository backed by SQLite.
type SQLiteUserRepository struct {
	db *sql.DB
}

// NewSQLiteUserRepository creates a new SQLiteUserRepository.
func NewSQLiteUserRepository(db *sql.DB) *SQLiteUserRepository {
	return &SQLiteUserRepository{db: db}
}

// FindAll returns users ordered by creation timestamp descending.
func (r *SQLiteUserRepository) FindAll(ctx context.Context, limit, offset int) ([]model.User, error) {
	rows, err := r.db.QueryContext(
		ctx,
		`SELECT id, name, created_at, updated_at
		 FROM users
		 ORDER BY created_at DESC, id DESC
		 LIMIT ? OFFSET ?`,
		limit, offset,
	)
	if err != nil {
		return nil, fmt.Errorf("query users: %w", err)
	}
	defer rows.Close()

	users := make([]model.User, 0)
	for rows.Next() {
		var u model.User
		if err := rows.Scan(&u.ID, &u.Name, &u.CreatedAt, &u.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scan user row: %w", err)
		}
		users = append(users, u)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate user rows: %w", err)
	}

	return users, nil
}

// FindByID retrieves a single user by its primary key.
func (r *SQLiteUserRepository) FindByID(ctx context.Context, id int64) (*model.User, error) {
	var u model.User
	err := r.db.QueryRowContext(
		ctx,
		`SELECT id, name, created_at, updated_at
		 FROM users
		 WHERE id = ?`,
		id,
	).Scan(&u.ID, &u.Name, &u.CreatedAt, &u.UpdatedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrUserNotFound
		}
		return nil, fmt.Errorf("query user by id: %w", err)
	}
	return &u, nil
}

// Create inserts a new user record and returns the persisted entity.
func (r *SQLiteUserRepository) Create(ctx context.Context, name string, nowMicro int64) (*model.User, error) {
	res, err := r.db.ExecContext(
		ctx,
		`INSERT INTO users (name, created_at, updated_at) VALUES (?, ?, ?)`,
		name, nowMicro, nowMicro,
	)
	if err != nil {
		return nil, fmt.Errorf("insert user: %w", err)
	}

	id, err := res.LastInsertId()
	if err != nil {
		return nil, fmt.Errorf("fetch inserted user id: %w", err)
	}

	return &model.User{
		ID:        id,
		Name:      name,
		CreatedAt: nowMicro,
		UpdatedAt: nowMicro,
	}, nil
}
