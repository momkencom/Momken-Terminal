package privileged

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// SQLNonceStore persists one-time nonces per device. The database uniqueness
// constraint is the concurrency boundary; a process-local mutex is not enough.
type SQLNonceStore struct{ DB *sql.DB }

func (s SQLNonceStore) Consume(ctx context.Context, deviceID, nonce string, expiresAt time.Time) error {
	if s.DB == nil || deviceID == "" || nonce == "" || expiresAt.IsZero() {
		return ErrNonceStoreUnavailable
	}
	result, err := s.DB.ExecContext(ctx, `WITH cleanup AS (
		DELETE FROM privileged_request_nonces WHERE device_id=$1 AND expires_at <= now() RETURNING nonce
	) INSERT INTO privileged_request_nonces(device_id, nonce, expires_at)
	VALUES($1::uuid, $2, $3) ON CONFLICT(device_id, nonce) DO NOTHING`, deviceID, nonce, expiresAt)
	if err != nil {
		return errors.Join(ErrNonceStoreUnavailable, err)
	}
	count, err := result.RowsAffected()
	if err != nil {
		return errors.Join(ErrNonceStoreUnavailable, err)
	}
	if count != 1 {
		return ErrReplay
	}
	return nil
}
