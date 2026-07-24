package postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

// app_settings is a small key/value table for platform-level configuration an
// admin can edit at runtime (so there's no redeploy to, e.g., point loadify at
// a different Prometheus). Keys are defined by the caller (internal/apisrv).

// GetSetting reads one app-level setting. ok is false when the key has never
// been set — distinct from a key explicitly set to the empty string (ok true,
// value ""), which lets callers tell "unset, fall back to a default" apart from
// "an admin deliberately blanked this".
func (s *Store) GetSetting(ctx context.Context, key string) (value string, ok bool, err error) {
	err = s.pool.QueryRow(ctx, `SELECT value FROM app_settings WHERE key=$1`, key).Scan(&value)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return value, true, nil
}

// SetSetting upserts one app-level setting. updatedBy is the acting user id (or
// "" if unknown).
func (s *Store) SetSetting(ctx context.Context, key, value, updatedBy string) error {
	var by *string
	if updatedBy != "" {
		by = &updatedBy
	}
	_, err := s.pool.Exec(ctx, `
		INSERT INTO app_settings (key, value, updated_at, updated_by)
		VALUES ($1, $2, now(), $3)
		ON CONFLICT (key) DO UPDATE SET value = $2, updated_at = now(), updated_by = $3`,
		key, value, by)
	return err
}
