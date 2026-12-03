package postgres

import (
	"errors"
	"fmt"
	"strings"

	"github.com/example/jarvis/internal/domain"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// mapDBError translates driver-specific errors into domain-level sentinels so
// the transport layer does not depend on pgx.
func mapDBError(err error) error {
	if err == nil {
		return nil
	}

	if errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("%w: %w", domain.ErrNotFound, err)
	}

	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch {
		case pgErr.Code == "23505":
			return fmt.Errorf("%w: %w", domain.ErrConflict, err)
		case strings.HasPrefix(pgErr.Code, "22"):
			return fmt.Errorf("%w: %w", domain.ErrInvalidArgument, err)
		case isUnavailableSQLState(pgErr.Code):
			return fmt.Errorf("%w: %w", domain.ErrUnavailable, err)
		}
	}

	var connectErr *pgconn.ConnectError
	if errors.As(err, &connectErr) {
		return fmt.Errorf("%w: %w", domain.ErrUnavailable, err)
	}

	return err
}

func isUnavailableSQLState(code string) bool {
	return strings.HasPrefix(code, "08") ||
		strings.HasPrefix(code, "53") ||
		strings.HasPrefix(code, "57")
}
