package persistent

import (
	"context"
	"errors"
	"fmt"
	"remember/internal/domain"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type UserRepository struct {
	BaseRepository
}

func NewUserRepo(pool *pgxpool.Pool) *UserRepository {
	return &UserRepository{
		BaseRepository: *NewBaseRepo(pool),
	}
}

func (u *UserRepository) Create(ctx context.Context, user *domain.User) error {
	query := `
		INSERT INTO users (id, username, email, password_hash, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id, username, email, password_hash, created_at, updated_at
	`

	err := u.db.QueryRow(ctx, query,
		user.ID,
		user.Username,
		user.Email,
		user.PasswordHash,
		user.CreatedAt,
		user.UpdatedAt,
	).Scan(
		&user.ID,
		&user.Username,
		&user.Email,
		&user.PasswordHash,
		&user.CreatedAt,
		&user.UpdatedAt,
	)

	if err != nil {
		return fmt.Errorf("user repository - create: %w", err)
	}

	return nil
}

func (u *UserRepository) GetByID(ctx context.Context, id uuid.UUID) (*domain.User, error) {
	query := `
		SELECT id, username, email, password_hash, created_at, updated_at
		FROM users
		WHERE id = $1
	`

	rows, err := u.db.Query(ctx, query, id)
	if err != nil {
		return nil, fmt.Errorf("user repository - get by id - query: %w", err)
	}

	user, err := pgx.CollectOneRow(rows, pgx.RowToAddrOfStructByName[domain.User])
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrUserNotFound
		}
		return nil, fmt.Errorf("user repository - get by id: %w", err)
	}

	return user, nil
}

func (u *UserRepository) GetByEmail(ctx context.Context, email string) (*domain.User, error) {
	query := `
		SELECT id, username, email, password_hash, created_at, updated_at
		FROM users
		WHERE email = $1
	`

	rows, err := u.db.Query(ctx, query, email)
	if err != nil {
		return nil, fmt.Errorf("user repository - get by email - query: %w", err)
	}

	user, err := pgx.CollectOneRow(rows, pgx.RowToAddrOfStructByName[domain.User])
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrUserNotFound
		}
		return nil, fmt.Errorf("user repository - get by email: %w", err)
	}

	return user, nil
}

func (u *UserRepository) Update(ctx context.Context, user *domain.User) error {
	query := `
        UPDATE users
        SET username = $1, email = $2, password_hash = $3, updated_at = $4
        WHERE id = $5
        RETURNING id, username, email, password_hash, created_at, updated_at
    `

	err := u.db.QueryRow(ctx, query,
		user.Username,
		user.Email,
		user.PasswordHash,
		user.UpdatedAt,
		user.ID,
	).Scan(
		&user.ID,
		&user.Username,
		&user.Email,
		&user.PasswordHash,
		&user.CreatedAt,
		&user.UpdatedAt,
	)

	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.ErrUserNotFound
		}
		return fmt.Errorf("user repository - update: %w", err)
	}

	return nil
}

func (u *UserRepository) Delete(ctx context.Context, id uuid.UUID) error {
	query := `
		DELETE FROM users
		WHERE id = $1
	`

	tag, err := u.db.Exec(ctx, query, id)
	if err != nil {
		return fmt.Errorf("user repository - delete: %w", err)
	}

	if tag.RowsAffected() == 0 {
		return domain.ErrUserNotFound
	}

	return nil
}
