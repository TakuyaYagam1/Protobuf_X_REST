package persistent

import (
	"github.com/jackc/pgx/v5/pgxpool"
)

type BaseRepository struct {
	db *pgxpool.Pool
}

func NewBaseRepo(db *pgxpool.Pool) *BaseRepository {
	return &BaseRepository{
		db: db,
	}
}
