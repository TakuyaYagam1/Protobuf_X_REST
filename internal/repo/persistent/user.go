package persistent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"remember/internal/domain"
	"time"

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
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	tx, err := u.db.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return fmt.Errorf("user repository - create - begin tx: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	createQuery := `
		INSERT INTO users (id, username, email, password_hash, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id, username, email, password_hash, created_at, updated_at
	`

	err = tx.QueryRow(ctx, createQuery,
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

	logQuery := `
		INSERT INTO user_changelog (id, user_id, action, created_at)
		VALUES ($1, $2, $3, $4)
	`

	_, err = tx.Exec(ctx, logQuery,
		uuid.New(),
		user.ID,
		string(domain.UserActionCreated),
		time.Now().UTC(),
	)
	if err != nil {
		return fmt.Errorf("user repository - create - insert changelog: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("user repository - create - commit tx: %w", err)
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
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	tx, err := u.db.BeginTx(ctx, pgx.TxOptions{
		IsoLevel: pgx.ReadCommitted,
	})
	if err != nil {
		return fmt.Errorf("user repository - update - begin tx: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	var oldUser domain.User
	selectQuery := `
		SELECT id, username, email, password_hash, created_at, updated_at
		FROM users
		WHERE id = $1
		FOR UPDATE
	`

	err = tx.QueryRow(ctx, selectQuery, user.ID).Scan(
		&oldUser.ID,
		&oldUser.Username,
		&oldUser.Email,
		&oldUser.PasswordHash,
		&oldUser.CreatedAt,
		&oldUser.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.ErrUserNotFound
		}
		return fmt.Errorf("user repository - update - select old user: %w", err)
	}

	updateQuery := `
		UPDATE users
		SET username = $1, email = $2, password_hash = $3, updated_at = $4
		WHERE id = $5
		RETURNING id, username, email, password_hash, created_at, updated_at
	`

	err = tx.QueryRow(ctx, updateQuery,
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

	changes := map[string]domain.Change{}

	if oldUser.Username != user.Username {
		changes["username"] = domain.Change{
			Old: oldUser.Username,
			New: user.Username,
		}
	}

	if oldUser.Email != user.Email {
		changes["email"] = domain.Change{
			Old: oldUser.Email,
			New: user.Email,
		}
	}

	if oldUser.PasswordHash != user.PasswordHash {
		changes["password_hash"] = domain.Change{
			Old: "***",
			New: "***",
		}
	}

	changesJSON, err := json.Marshal(changes)
	if err != nil {
		return fmt.Errorf("user repository - update - marshal changes: %w", err)
	}

	logQuery := `
		INSERT INTO user_changelog (id, user_id, action, changes, created_at)
		VALUES ($1, $2, $3, $4, $5)
	`

	_, err = tx.Exec(ctx, logQuery,
		uuid.New(),
		user.ID,
		string(domain.UserActionUpdated),
		changesJSON,
		time.Now().UTC(),
	)
	if err != nil {
		return fmt.Errorf("user repository - update - insert changelog: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("user repository - update - commit tx: %w", err)
	}

	return nil
}

func (u *UserRepository) Delete(ctx context.Context, id uuid.UUID) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	tx, err := u.db.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return fmt.Errorf("user repository - delete - begin tx: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	deleteQuery := `
		DELETE FROM users
		WHERE id = $1
	`

	tag, err := tx.Exec(ctx, deleteQuery, id)
	if err != nil {
		return fmt.Errorf("user repository - delete: %w", err)
	}

	if tag.RowsAffected() == 0 {
		return domain.ErrUserNotFound
	}

	logQuery := `
		INSERT INTO user_changelog (id, user_id, action, created_at)
		VALUES ($1, $2, $3, $4)
	`

	_, err = tx.Exec(ctx, logQuery,
		uuid.New(),
		id,
		string(domain.UserActionDeleted),
		time.Now().UTC(),
	)
	if err != nil {
		return fmt.Errorf("user repository - delete - insert changelog: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("user repository - delete - commit tx: %w", err)
	}

	return nil
}
