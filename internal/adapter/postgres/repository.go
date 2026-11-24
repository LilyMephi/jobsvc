package postgres

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// TODO: реализация порта JobRepository на pgx (условные UPDATE, RowsAffected).
// Отдельная база сетей чтобы валидировать запрос на запуск
type Repository struct {
	db  *pgxpool.Pool
	cfg *pgxpool.Config
}

func NewRepository() (*Repository, error) {
	cfg, err := createConfig(os.Getenv("DATABASE_URL"))
	if err != nil {
		return nil, fmt.Errorf("create config: %w", err)
	}

	ctx := context.Background()
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("connect to database: %w", err)
	}

	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}

	return &Repository{db: pool, cfg: cfg}, nil
}

func createConfig(db_url string) (*pgxpool.Config, error) {
	if db_url == "" {
		db_url = "postgres://user:pass@localhost:5432/dbname"
	}

	cfg, err := pgxpool.ParseConfig(db_url)
	if err != nil {
		return nil, err
	}

	cfg.MaxConns = 20
	cfg.MinConns = 2
	cfg.MaxConnLifetime = time.Hour
	cfg.MaxConnIdleTime = 30 * time.Minute
	cfg.HealthCheckPeriod = time.Minute

	return cfg, nil
}

func (p *Repository) Close() {
	if p.db != nil {
		p.db.Close()
	}
}
