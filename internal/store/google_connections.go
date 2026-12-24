// SPDX-License-Identifier: AGPL-3.0-or-later

package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// GoogleConnection is the Google Drive account a user connected.
type GoogleConnection struct {
	Email string
	// SealedToken is the encrypted refresh token; the store never sees it plain.
	SealedToken string
	// NeedsReconnect is set once Google rejects the token.
	NeedsReconnect bool
}

// GetGoogleConnection returns the account connected by userID, or ErrNotFound.
func (s *SQLiteStore) GetGoogleConnection(ctx context.Context, userID string) (GoogleConnection, error) {
	var c GoogleConnection
	err := s.db.QueryRowContext(ctx, `
		SELECT email, sealed_token, needs_reconnect FROM google_connections WHERE user_id = ?
	`, userID).Scan(&c.Email, &c.SealedToken, &c.NeedsReconnect)
	if errors.Is(err, sql.ErrNoRows) {
		return GoogleConnection{}, ErrNotFound
	}
	if err != nil {
		return GoogleConnection{}, fmt.Errorf("get google connection: %w", err)
	}
	return c, nil
}

// SaveGoogleConnection stores the account of userID, replacing any earlier one.
func (s *SQLiteStore) SaveGoogleConnection(ctx context.Context, userID, email, sealedToken string) error {
	now := unixNow()
	if _, err := s.db.ExecContext(ctx, `
		INSERT INTO google_connections (user_id, email, sealed_token, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?)
		ON CONFLICT(user_id) DO UPDATE SET
			email = excluded.email,
			sealed_token = excluded.sealed_token,
			needs_reconnect = 0,
			updated_at = excluded.updated_at
	`, userID, email, sealedToken, now, now); err != nil {
		return fmt.Errorf("save google connection: %w", err)
	}
	return nil
}

// FlagGoogleReconnect records that Google rejected sealedToken. It does nothing
// when the user has reconnected since, because the new token is fine.
func (s *SQLiteStore) FlagGoogleReconnect(ctx context.Context, userID, sealedToken string) error {
	if _, err := s.db.ExecContext(ctx, `
		UPDATE google_connections SET needs_reconnect = 1, updated_at = ?
		WHERE user_id = ? AND sealed_token = ?
	`, unixNow(), userID, sealedToken); err != nil {
		return fmt.Errorf("flag google connection: %w", err)
	}
	return nil
}

// DeleteGoogleConnection forgets the account of userID, if any.
func (s *SQLiteStore) DeleteGoogleConnection(ctx context.Context, userID string) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM google_connections WHERE user_id = ?`, userID); err != nil {
		return fmt.Errorf("delete google connection: %w", err)
	}
	return nil
}
