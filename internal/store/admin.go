// SPDX-License-Identifier: AGPL-3.0-or-later

package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"software.drimotta.dev/repertorio/internal/auth"
	"software.drimotta.dev/repertorio/internal/song"
)

// ErrConflict is returned when an insert, update, or restore violates a
// uniqueness constraint such as a duplicate active user email address.
var ErrConflict = errors.New("resource already exists")

// AdminStats aggregates high-level active entity counts for the admin overview panel.
type AdminStats struct {
	Users          int `json:"users"`
	Admins         int `json:"admins"`
	Bands          int `json:"bands"`
	Songs          int `json:"songs"`
	ActiveSessions int `json:"activeSessions"`
}

// AdminUser represents a user record enriched with maintenance metadata and
// lifecycle timestamps (including soft-delete status).
type AdminUser struct {
	ID        string `json:"id"`
	Email     string `json:"email"`
	Phone     string `json:"phone"`
	Name      string `json:"name"`
	IsAdmin   bool   `json:"isAdmin"`
	BandCount int    `json:"bandCount"`
	CreatedAt int64  `json:"createdAt"`
	UpdatedAt int64  `json:"updatedAt"`
	DeletedAt int64  `json:"deletedAt,omitempty"`
}

// AdminUserCreateInput holds fields required to create a user from the admin panel.
type AdminUserCreateInput struct {
	Name     string `json:"name"`
	Email    string `json:"email"`
	Phone    string `json:"phone"`
	Password string `json:"password"`
	IsAdmin  bool   `json:"isAdmin"`
}

// AdminUserUpdateInput holds editable fields for updating a user from the admin panel.
// When Password is empty, the existing password hash is preserved.
type AdminUserUpdateInput struct {
	Name     string `json:"name"`
	Email    string `json:"email"`
	Phone    string `json:"phone"`
	Password string `json:"password,omitempty"`
	IsAdmin  bool   `json:"isAdmin"`
}

// AdminBand represents a band record enriched with active member/song counts
// and lifecycle timestamps (including soft-delete status).
type AdminBand struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	MemberCount int    `json:"memberCount"`
	SongCount   int    `json:"songCount"`
	CreatedAt   int64  `json:"createdAt"`
	UpdatedAt   int64  `json:"updatedAt"`
	DeletedAt   int64  `json:"deletedAt,omitempty"`
}

// AdminBandMember represents a user's membership, persona, and role within a
// band, including lifecycle and soft-delete timestamps.
type AdminBandMember struct {
	UserID     string `json:"userId"`
	UserName   string `json:"userName"`
	UserEmail  string `json:"userEmail"`
	UserPhone  string `json:"userPhone,omitempty"`
	Role       string `json:"role"`
	StageName  string `json:"stageName"`
	Instrument string `json:"instrument"`
	CreatedAt  int64  `json:"createdAt"`
	UpdatedAt  int64  `json:"updatedAt"`
	DeletedAt  int64  `json:"deletedAt,omitempty"`
}

// AdminSong represents a song record with its associated band metadata and
// lifecycle timestamps for admin maintenance.
type AdminSong struct {
	ID          string `json:"id"`
	BandID      string `json:"bandId"`
	BandName    string `json:"bandName"`
	Name        string `json:"name"`
	Duration    string `json:"duration"`
	Key         string `json:"key"`
	Position    int    `json:"position"`
	IsCover     bool   `json:"isCover"`
	CoverArtist string `json:"coverArtist"`
	BPM         string `json:"bpm"`
	Tuning      string `json:"tuning"`
	CreatedAt   int64  `json:"createdAt"`
	UpdatedAt   int64  `json:"updatedAt"`
	DeletedAt   int64  `json:"deletedAt,omitempty"`
}

// AdminSongInput holds fields for creating or updating a song via the admin panel.
type AdminSongInput struct {
	BandID      string `json:"bandId"`
	Name        string `json:"name"`
	Duration    string `json:"duration"`
	Key         string `json:"key"`
	IsCover     bool   `json:"isCover"`
	CoverArtist string `json:"coverArtist"`
	BPM         string `json:"bpm"`
	Tuning      string `json:"tuning"`
}

// isUniqueConstraintErr detects SQLite UNIQUE constraint violations without
// depending on driver-internal error structs.
func isUniqueConstraintErr(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "UNIQUE constraint failed") || strings.Contains(msg, "constraint failed: UNIQUE")
}

// requireActiveUser verifies that userID exists and has not been soft-deleted.
func (s *SQLiteStore) requireActiveUser(ctx context.Context, userID string) error {
	var exists int
	err := s.db.QueryRowContext(ctx, `
		SELECT 1 FROM users WHERE id = ? AND deleted_at IS NULL
	`, userID).Scan(&exists)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("check active user: %w", err)
	}
	return nil
}

// AdminGetStats returns active (non-deleted) entity counts across users, bands,
// songs, and active sessions.
func (s *SQLiteStore) AdminGetStats(ctx context.Context) (AdminStats, error) {
	var stats AdminStats
	now := unixNow()
	err := s.db.QueryRowContext(ctx, `
		SELECT
			(SELECT COUNT(*) FROM users WHERE deleted_at IS NULL),
			(SELECT COUNT(*) FROM users WHERE is_admin != 0 AND deleted_at IS NULL),
			(SELECT COUNT(*) FROM bands WHERE deleted_at IS NULL),
			(SELECT COUNT(*) FROM songs s JOIN bands b ON b.id = s.band_id WHERE s.deleted_at IS NULL AND b.deleted_at IS NULL),
			(SELECT COUNT(*) FROM sessions s JOIN users u ON u.id = s.user_id WHERE s.expires_at > ? AND u.deleted_at IS NULL)
	`, now).Scan(&stats.Users, &stats.Admins, &stats.Bands, &stats.Songs, &stats.ActiveSessions)
	if err != nil {
		return AdminStats{}, fmt.Errorf("admin stats: %w", err)
	}
	return stats, nil
}

// AdminListUsers returns all registered users (including soft-deleted accounts)
// ordered newest-first, along with each user's active band membership count.
func (s *SQLiteStore) AdminListUsers(ctx context.Context) ([]AdminUser, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT u.id, u.email, u.phone, u.name, u.is_admin, u.created_at, u.updated_at, u.deleted_at,
		       COUNT(CASE WHEN bm.deleted_at IS NULL AND b.deleted_at IS NULL THEN bm.band_id END) AS band_count
		FROM users u
		LEFT JOIN band_members bm ON bm.user_id = u.id
		LEFT JOIN bands b ON b.id = bm.band_id
		GROUP BY u.id
		ORDER BY u.created_at DESC, u.id DESC
	`)
	if err != nil {
		return nil, fmt.Errorf("admin list users: %w", err)
	}
	defer rows.Close()

	out := make([]AdminUser, 0)
	for rows.Next() {
		var (
			u         AdminUser
			adminInt  int
			deletedAt sql.NullInt64
		)
		if err := rows.Scan(
			&u.ID, &u.Email, &u.Phone, &u.Name, &adminInt,
			&u.CreatedAt, &u.UpdatedAt, &deletedAt, &u.BandCount,
		); err != nil {
			return nil, fmt.Errorf("scan admin user: %w", err)
		}
		u.IsAdmin = adminInt != 0
		if deletedAt.Valid {
			u.DeletedAt = deletedAt.Int64
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// adminGetUserByID loads a single enriched AdminUser (active or soft-deleted) by primary key.
func (s *SQLiteStore) adminGetUserByID(ctx context.Context, id string) (AdminUser, error) {
	var (
		u         AdminUser
		adminInt  int
		deletedAt sql.NullInt64
	)
	err := s.db.QueryRowContext(ctx, `
		SELECT u.id, u.email, u.phone, u.name, u.is_admin, u.created_at, u.updated_at, u.deleted_at,
		       COUNT(CASE WHEN bm.deleted_at IS NULL AND b.deleted_at IS NULL THEN bm.band_id END) AS band_count
		FROM users u
		LEFT JOIN band_members bm ON bm.user_id = u.id
		LEFT JOIN bands b ON b.id = bm.band_id
		WHERE u.id = ?
		GROUP BY u.id
	`, id).Scan(
		&u.ID, &u.Email, &u.Phone, &u.Name, &adminInt,
		&u.CreatedAt, &u.UpdatedAt, &deletedAt, &u.BandCount,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return AdminUser{}, ErrNotFound
	}
	if err != nil {
		return AdminUser{}, fmt.Errorf("admin get user: %w", err)
	}
	u.IsAdmin = adminInt != 0
	if deletedAt.Valid {
		u.DeletedAt = deletedAt.Int64
	}
	return u, nil
}

// errInvalidPassword is returned when an admin leaves out a needed password.
var errInvalidPassword = &song.ValidationError{Field: "password", Key: "admin.err_password_invalid", Message: "Senha inválida."}

// checkAdminPassword applies the sign-up rules to a password set by an admin.
func checkAdminPassword(password string) error {
	if strings.TrimSpace(password) == "" {
		return errInvalidPassword
	}
	if err := auth.ValidatePassword(password); err != nil {
		return &song.ValidationError{Field: "password", Key: "signup.password_weak", Message: "A senha deve ter pelo menos 8 caracteres e incluir maiúscula, minúscula, número e símbolo."}
	}
	return nil
}

// validateAdminUser checks the normalized fields shared by the admin create
// and update forms.
func validateAdminUser(email, name string) error {
	if email == "" || !strings.Contains(email, "@") {
		return &song.ValidationError{Field: "email", Key: "admin.err_email_invalid", Message: "E-mail inválido."}
	}
	if name == "" {
		return &song.ValidationError{Field: "name", Key: "admin.err_name_required", Message: "O nome não pode ficar vazio."}
	}
	return nil
}

// AdminCreateUser validates and inserts a new user account, mapping duplicate
// active email constraints to ErrConflict so the API can return HTTP 409.
func (s *SQLiteStore) AdminCreateUser(ctx context.Context, in AdminUserCreateInput) (AdminUser, error) {
	// createUser returns plain errors for these, which the API would report as
	// an internal failure instead of pointing at the field.
	if err := validateAdminUser(strings.TrimSpace(in.Email), strings.TrimSpace(in.Name)); err != nil {
		return AdminUser{}, err
	}
	if err := checkAdminPassword(in.Password); err != nil {
		return AdminUser{}, err
	}
	u, err := s.createUser(ctx, in.Email, in.Phone, in.Name, in.Password, in.IsAdmin)
	if err != nil {
		if isUniqueConstraintErr(err) {
			return AdminUser{}, ErrConflict
		}
		return AdminUser{}, err
	}
	return s.adminGetUserByID(ctx, u.ID)
}

// AdminUpdateUser updates profile fields, admin status, updated_at, and
// optionally resets the password hash when in.Password is non-empty.
//
// A new password ends every session of the user, because it is how an admin
// shuts out someone who broke into the account. A new password or email also
// cancels the links sent earlier, which would let that person back in.
func (s *SQLiteStore) AdminUpdateUser(ctx context.Context, id string, in AdminUserUpdateInput) (AdminUser, error) {
	normEmail := strings.ToLower(strings.TrimSpace(in.Email))
	normName := strings.TrimSpace(in.Name)
	normPhone := strings.TrimSpace(in.Phone)

	if err := validateAdminUser(normEmail, normName); err != nil {
		return AdminUser{}, err
	}

	adminInt := 0
	if in.IsAdmin {
		adminInt = 1
	}
	now := unixNow()

	hash := ""
	if strings.TrimSpace(in.Password) != "" {
		if err := checkAdminPassword(in.Password); err != nil {
			return AdminUser{}, err
		}
		var err error
		if hash, err = auth.HashPassword(in.Password); err != nil {
			return AdminUser{}, err
		}
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return AdminUser{}, fmt.Errorf("begin admin update user tx: %w", err)
	}
	defer tx.Rollback()

	var oldEmail string
	err = tx.QueryRowContext(ctx, `SELECT email FROM users WHERE id = ?`, id).Scan(&oldEmail)
	if errors.Is(err, sql.ErrNoRows) {
		return AdminUser{}, ErrNotFound
	}
	if err != nil {
		return AdminUser{}, fmt.Errorf("lookup user email: %w", err)
	}

	if hash != "" {
		_, err = tx.ExecContext(ctx, `
			UPDATE users
			SET email = ?, phone = ?, name = ?, is_admin = ?, password_hash = ?, updated_at = ?
			WHERE id = ?
		`, normEmail, normPhone, normName, adminInt, hash, now, id)
	} else {
		_, err = tx.ExecContext(ctx, `
			UPDATE users
			SET email = ?, phone = ?, name = ?, is_admin = ?, updated_at = ?
			WHERE id = ?
		`, normEmail, normPhone, normName, adminInt, now, id)
	}
	if err != nil {
		if isUniqueConstraintErr(err) {
			return AdminUser{}, ErrConflict
		}
		return AdminUser{}, fmt.Errorf("admin update user: %w", err)
	}

	if hash != "" {
		if _, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ?`, id); err != nil {
			return AdminUser{}, fmt.Errorf("end user sessions: %w", err)
		}
	}
	if hash != "" || normEmail != oldEmail {
		if _, err := tx.ExecContext(ctx, `
			DELETE FROM password_resets WHERE user_id = ? AND used_at IS NULL
		`, id); err != nil {
			return AdminUser{}, fmt.Errorf("cancel password resets: %w", err)
		}
		if err := cancelEmailChanges(ctx, tx, id); err != nil {
			return AdminUser{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return AdminUser{}, fmt.Errorf("commit admin update user tx: %w", err)
	}
	return s.adminGetUserByID(ctx, id)
}

// Lookups for the most recent deleted_at among the rows that a user or band
// deletion cascades to, for use with cascadeDeletedAt.
const (
	latestUserCascadeSQL = `SELECT MAX(deleted_at) FROM band_members WHERE user_id = ?1`
	latestBandCascadeSQL = `
		SELECT MAX(deleted_at) FROM (
			SELECT deleted_at FROM band_members WHERE band_id = ?1
			UNION ALL
			SELECT deleted_at FROM songs WHERE band_id = ?1
		)`
)

// cascadeDeletedAt picks the deleted_at shared by a user or band and the rows
// soft-deleted along with it, given one of the latest*CascadeSQL lookups.
//
// Restores find cascade-deleted rows by matching this exact value, so it must
// differ from every earlier individual deletion. The current second can collide
// with one, in which case the next free second is used.
func cascadeDeletedAt(ctx context.Context, tx *sql.Tx, latestSQL, ownerID string) (int64, error) {
	var latest sql.NullInt64
	if err := tx.QueryRowContext(ctx, latestSQL, ownerID).Scan(&latest); err != nil {
		return 0, fmt.Errorf("lookup latest cascade deleted_at: %w", err)
	}
	now := unixNow()
	if latest.Valid && latest.Int64 >= now {
		return latest.Int64 + 1, nil
	}
	return now, nil
}

// AdminDeleteUser soft-deletes an active user, soft-deletes their active band
// memberships with the same timestamp (so AdminRestoreUser can revive them),
// and revokes their active sessions in a single transaction.
func (s *SQLiteStore) AdminDeleteUser(ctx context.Context, id string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin soft-delete user tx: %w", err)
	}
	defer tx.Rollback()

	now, err := cascadeDeletedAt(ctx, tx, latestUserCascadeSQL, id)
	if err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, `
		UPDATE users
		SET deleted_at = ?, updated_at = ?
		WHERE id = ? AND deleted_at IS NULL
	`, now, now, id)
	if err != nil {
		return fmt.Errorf("soft-delete user: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("soft-delete user rows affected: %w", err)
	}
	if affected == 0 {
		return ErrNotFound
	}

	if _, err := tx.ExecContext(ctx, `
		UPDATE band_members
		SET deleted_at = ?, updated_at = ?
		WHERE user_id = ? AND deleted_at IS NULL
	`, now, now, id); err != nil {
		return fmt.Errorf("soft-delete user band memberships: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ?`, id); err != nil {
		return fmt.Errorf("delete user sessions: %w", err)
	}
	// A restored user connects again; until then no key to their Drive is kept.
	if _, err := tx.ExecContext(ctx, `DELETE FROM google_connections WHERE user_id = ?`, id); err != nil {
		return fmt.Errorf("delete user google connection: %w", err)
	}
	return tx.Commit()
}

// AdminRestoreUser clears deleted_at on a soft-deleted user and restores any
// band memberships that were cascade-deleted at the same timestamp whose band
// is still active.
func (s *SQLiteStore) AdminRestoreUser(ctx context.Context, id string) (AdminUser, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return AdminUser{}, fmt.Errorf("begin restore user tx: %w", err)
	}
	defer tx.Rollback()

	var deletedAt sql.NullInt64
	err = tx.QueryRowContext(ctx, `SELECT deleted_at FROM users WHERE id = ?`, id).Scan(&deletedAt)
	if errors.Is(err, sql.ErrNoRows) || !deletedAt.Valid {
		return AdminUser{}, ErrNotFound
	}
	if err != nil {
		return AdminUser{}, fmt.Errorf("lookup user deleted_at: %w", err)
	}

	now := unixNow()
	if _, err := tx.ExecContext(ctx, `
		UPDATE users SET deleted_at = NULL, updated_at = ? WHERE id = ?
	`, now, id); err != nil {
		if isUniqueConstraintErr(err) {
			return AdminUser{}, ErrConflict
		}
		return AdminUser{}, fmt.Errorf("restore user: %w", err)
	}

	// Only memberships soft-deleted at the exact same timestamp as the user are
	// revived so memberships explicitly removed earlier remain deleted.
	if _, err := tx.ExecContext(ctx, `
		UPDATE band_members
		SET deleted_at = NULL, updated_at = ?
		WHERE user_id = ?
		  AND deleted_at = ?
		  AND band_id IN (SELECT id FROM bands WHERE deleted_at IS NULL)
	`, now, id, deletedAt.Int64); err != nil {
		return AdminUser{}, fmt.Errorf("restore user memberships: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return AdminUser{}, fmt.Errorf("commit restore user tx: %w", err)
	}
	return s.adminGetUserByID(ctx, id)
}

// AdminListBands returns all bands (including soft-deleted records) ordered
// newest-first with active member and song counts.
func (s *SQLiteStore) AdminListBands(ctx context.Context) ([]AdminBand, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT b.id, b.name, b.created_at, b.updated_at, b.deleted_at,
		       (SELECT COUNT(*) FROM band_members bm JOIN users u ON u.id = bm.user_id WHERE bm.band_id = b.id AND bm.deleted_at IS NULL AND u.deleted_at IS NULL) AS member_count,
		       (SELECT COUNT(*) FROM songs s WHERE s.band_id = b.id AND s.deleted_at IS NULL) AS song_count
		FROM bands b
		ORDER BY b.created_at DESC, b.id DESC
	`)
	if err != nil {
		return nil, fmt.Errorf("admin list bands: %w", err)
	}
	defer rows.Close()

	out := make([]AdminBand, 0)
	for rows.Next() {
		var (
			b         AdminBand
			deletedAt sql.NullInt64
		)
		if err := rows.Scan(
			&b.ID, &b.Name, &b.CreatedAt, &b.UpdatedAt, &deletedAt,
			&b.MemberCount, &b.SongCount,
		); err != nil {
			return nil, fmt.Errorf("scan admin band: %w", err)
		}
		if deletedAt.Valid {
			b.DeletedAt = deletedAt.Int64
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// adminGetBandByID fetches a single AdminBand (active or soft-deleted) with its
// active member and song counts.
func (s *SQLiteStore) adminGetBandByID(ctx context.Context, id string) (AdminBand, error) {
	var (
		b         AdminBand
		deletedAt sql.NullInt64
	)
	err := s.db.QueryRowContext(ctx, `
		SELECT b.id, b.name, b.created_at, b.updated_at, b.deleted_at,
		       (SELECT COUNT(*) FROM band_members bm JOIN users u ON u.id = bm.user_id WHERE bm.band_id = b.id AND bm.deleted_at IS NULL AND u.deleted_at IS NULL) AS member_count,
		       (SELECT COUNT(*) FROM songs s WHERE s.band_id = b.id AND s.deleted_at IS NULL) AS song_count
		FROM bands b
		WHERE b.id = ?
	`, id).Scan(
		&b.ID, &b.Name, &b.CreatedAt, &b.UpdatedAt, &deletedAt,
		&b.MemberCount, &b.SongCount,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return AdminBand{}, ErrNotFound
	}
	if err != nil {
		return AdminBand{}, fmt.Errorf("admin get band: %w", err)
	}
	if deletedAt.Valid {
		b.DeletedAt = deletedAt.Int64
	}
	return b, nil
}

// AdminCreateBand creates a band and optionally assigns an active ownerUserID
// as its initial owner.
func (s *SQLiteStore) AdminCreateBand(ctx context.Context, name, ownerUserID string) (AdminBand, error) {
	normName := strings.TrimSpace(name)
	if normName == "" {
		return AdminBand{}, &song.ValidationError{Field: "name", Key: "band.name_required", Message: "O nome da banda não pode ficar vazio."}
	}

	id, err := newID()
	if err != nil {
		return AdminBand{}, err
	}
	now := unixNow()

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return AdminBand{}, fmt.Errorf("begin admin create band tx: %w", err)
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO bands (id, name, created_at, updated_at)
		VALUES (?, ?, ?, ?)
	`, id, normName, now, now); err != nil {
		return AdminBand{}, fmt.Errorf("insert band: %w", err)
	}

	if strings.TrimSpace(ownerUserID) != "" {
		var exists int
		if err := tx.QueryRowContext(ctx, `
			SELECT 1 FROM users WHERE id = ? AND deleted_at IS NULL
		`, ownerUserID).Scan(&exists); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return AdminBand{}, &song.ValidationError{Field: "ownerUserId", Key: "admin.err_owner_not_found", Message: "Usuário proprietário não encontrado."}
			}
			return AdminBand{}, fmt.Errorf("check owner user: %w", err)
		}
		memberID, err := newID()
		if err != nil {
			return AdminBand{}, err
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO band_members (id, user_id, band_id, role, created_at, updated_at)
			VALUES (?, ?, ?, 'owner', ?, ?)
		`, memberID, ownerUserID, id, now, now); err != nil {
			return AdminBand{}, fmt.Errorf("insert band owner: %w", err)
		}
	}

	if err := tx.Commit(); err != nil {
		return AdminBand{}, fmt.Errorf("commit admin create band tx: %w", err)
	}
	return s.adminGetBandByID(ctx, id)
}

// AdminUpdateBand renames an existing band and updates its updated_at timestamp.
func (s *SQLiteStore) AdminUpdateBand(ctx context.Context, id, name string) (AdminBand, error) {
	normName := strings.TrimSpace(name)
	if normName == "" {
		return AdminBand{}, &song.ValidationError{Field: "name", Key: "band.name_required", Message: "O nome da banda não pode ficar vazio."}
	}

	now := unixNow()
	res, err := s.db.ExecContext(ctx, `
		UPDATE bands SET name = ?, updated_at = ? WHERE id = ?
	`, normName, now, id)
	if err != nil {
		return AdminBand{}, fmt.Errorf("admin update band: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return AdminBand{}, fmt.Errorf("admin update band rows affected: %w", err)
	}
	if affected == 0 {
		return AdminBand{}, ErrNotFound
	}
	return s.adminGetBandByID(ctx, id)
}

// AdminDeleteBand soft-deletes an active band along with its active memberships
// and active songs using a shared deleted_at timestamp so AdminRestoreBand can
// restore them atomically.
func (s *SQLiteStore) AdminDeleteBand(ctx context.Context, id string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin soft-delete band tx: %w", err)
	}
	defer tx.Rollback()

	now, err := cascadeDeletedAt(ctx, tx, latestBandCascadeSQL, id)
	if err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, `
		UPDATE bands
		SET deleted_at = ?, updated_at = ?
		WHERE id = ? AND deleted_at IS NULL
	`, now, now, id)
	if err != nil {
		return fmt.Errorf("soft-delete band: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("soft-delete band rows affected: %w", err)
	}
	if affected == 0 {
		return ErrNotFound
	}

	if _, err := tx.ExecContext(ctx, `
		UPDATE band_members
		SET deleted_at = ?, updated_at = ?
		WHERE band_id = ? AND deleted_at IS NULL
	`, now, now, id); err != nil {
		return fmt.Errorf("soft-delete band memberships: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE songs
		SET deleted_at = ?, updated_at = ?
		WHERE band_id = ? AND deleted_at IS NULL
	`, now, now, id); err != nil {
		return fmt.Errorf("soft-delete band songs: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE sessions SET current_band_id = NULL WHERE current_band_id = ?
	`, id); err != nil {
		return fmt.Errorf("clear session current_band_id: %w", err)
	}
	return tx.Commit()
}

// AdminRestoreBand clears deleted_at on a soft-deleted band and revives any
// songs and memberships (for active users) that were cascade-deleted at the
// same timestamp.
func (s *SQLiteStore) AdminRestoreBand(ctx context.Context, id string) (AdminBand, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return AdminBand{}, fmt.Errorf("begin restore band tx: %w", err)
	}
	defer tx.Rollback()

	var deletedAt sql.NullInt64
	err = tx.QueryRowContext(ctx, `SELECT deleted_at FROM bands WHERE id = ?`, id).Scan(&deletedAt)
	if errors.Is(err, sql.ErrNoRows) || !deletedAt.Valid {
		return AdminBand{}, ErrNotFound
	}
	if err != nil {
		return AdminBand{}, fmt.Errorf("lookup band deleted_at: %w", err)
	}

	now := unixNow()
	if _, err := tx.ExecContext(ctx, `
		UPDATE bands SET deleted_at = NULL, updated_at = ? WHERE id = ?
	`, now, id); err != nil {
		return AdminBand{}, fmt.Errorf("restore band: %w", err)
	}

	// Matching deleted_at ensures songs or memberships soft-deleted prior to the
	// band deletion are not inadvertently revived.
	if _, err := tx.ExecContext(ctx, `
		UPDATE songs
		SET deleted_at = NULL, updated_at = ?
		WHERE band_id = ? AND deleted_at = ?
	`, now, id, deletedAt.Int64); err != nil {
		return AdminBand{}, fmt.Errorf("restore band songs: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE band_members
		SET deleted_at = NULL, updated_at = ?
		WHERE band_id = ?
		  AND deleted_at = ?
		  AND user_id IN (SELECT id FROM users WHERE deleted_at IS NULL)
	`, now, id, deletedAt.Int64); err != nil {
		return AdminBand{}, fmt.Errorf("restore band memberships: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return AdminBand{}, fmt.Errorf("commit restore band tx: %w", err)
	}
	return s.adminGetBandByID(ctx, id)
}

// AdminListBandMembers returns all memberships (active and soft-deleted) for
// bandID, ordered with active rows and owners first.
func (s *SQLiteStore) AdminListBandMembers(ctx context.Context, bandID string) ([]AdminBandMember, error) {
	if _, err := s.adminGetBandByID(ctx, bandID); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT u.id, u.name, u.email, u.phone, bm.role, bm.stage_name, bm.instrument,
		       bm.created_at, bm.updated_at, bm.deleted_at
		FROM band_members bm
		JOIN users u ON u.id = bm.user_id
		WHERE bm.band_id = ?
		ORDER BY
			CASE WHEN bm.deleted_at IS NULL THEN 0 ELSE 1 END,
			CASE bm.role WHEN 'owner' THEN 0 ELSE 1 END,
			u.name ASC
	`, bandID)
	if err != nil {
		return nil, fmt.Errorf("admin list band members: %w", err)
	}
	defer rows.Close()

	out := make([]AdminBandMember, 0)
	for rows.Next() {
		var (
			m         AdminBandMember
			deletedAt sql.NullInt64
		)
		if err := rows.Scan(
			&m.UserID, &m.UserName, &m.UserEmail, &m.UserPhone, &m.Role, &m.StageName, &m.Instrument,
			&m.CreatedAt, &m.UpdatedAt, &deletedAt,
		); err != nil {
			return nil, fmt.Errorf("scan band member: %w", err)
		}
		if deletedAt.Valid {
			m.DeletedAt = deletedAt.Int64
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// AdminUpsertBandMember adds an active userID to an active bandID or updates
// their role ("owner" or "member"), clearing deleted_at if previously removed.
func (s *SQLiteStore) AdminUpsertBandMember(ctx context.Context, bandID, userID, role string) error {
	if role != "owner" && role != "member" {
		role = "member"
	}
	if err := s.requireActiveBand(ctx, bandID); err != nil {
		return err
	}
	if err := s.requireActiveUser(ctx, userID); err != nil {
		return err
	}
	memberID, err := newID()
	if err != nil {
		return err
	}
	now := unixNow()
	if _, err := s.db.ExecContext(ctx, `
		INSERT INTO band_members (id, user_id, band_id, role, created_at, updated_at, deleted_at)
		VALUES (?, ?, ?, ?, ?, ?, NULL)
		ON CONFLICT(user_id, band_id) WHERE deleted_at IS NULL DO UPDATE SET
			role = excluded.role,
			updated_at = excluded.updated_at
	`, memberID, userID, bandID, role, now, now); err != nil {
		return fmt.Errorf("upsert band member: %w", err)
	}
	return nil
}

// AdminRemoveBandMember soft-deletes an active membership connecting userID to bandID.
func (s *SQLiteStore) AdminRemoveBandMember(ctx context.Context, bandID, userID string) error {
	now := unixNow()
	res, err := s.db.ExecContext(ctx, `
		UPDATE band_members
		SET deleted_at = ?, updated_at = ?
		WHERE band_id = ? AND user_id = ? AND deleted_at IS NULL
	`, now, now, bandID, userID)
	if err != nil {
		return fmt.Errorf("soft-remove band member: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("soft-remove band member rows affected: %w", err)
	}
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}

// AdminRestoreBandMember clears deleted_at on the most recently ended membership
// when both the band and user remain active. It returns ErrConflict if the user
// has since rejoined, because only one membership may be active at a time.
func (s *SQLiteStore) AdminRestoreBandMember(ctx context.Context, bandID, userID string) error {
	if err := s.requireActiveBand(ctx, bandID); err != nil {
		return err
	}
	if err := s.requireActiveUser(ctx, userID); err != nil {
		return err
	}
	now := unixNow()
	res, err := s.db.ExecContext(ctx, `
		UPDATE band_members
		SET deleted_at = NULL, updated_at = ?
		WHERE id = (
			SELECT id FROM band_members
			WHERE band_id = ? AND user_id = ? AND deleted_at IS NOT NULL
			ORDER BY deleted_at DESC, id DESC
			LIMIT 1
		)
	`, now, bandID, userID)
	if isUniqueConstraintErr(err) {
		return ErrConflict
	}
	if err != nil {
		return fmt.Errorf("restore band member: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("restore band member rows affected: %w", err)
	}
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}

// AdminListSongs returns all songs across all bands (including soft-deleted
// rows) with joined band names.
func (s *SQLiteStore) AdminListSongs(ctx context.Context) ([]AdminSong, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT s.id, s.band_id, COALESCE(b.name, ''), s.name, s.duration, s.key_sig,
		       s.position, s.is_cover, s.cover_artist, s.bpm, s.tuning,
		       s.created_at, s.updated_at, s.deleted_at
		FROM songs s
		LEFT JOIN bands b ON b.id = s.band_id
		ORDER BY s.position ASC, s.created_at DESC, s.id DESC
	`)
	if err != nil {
		return nil, fmt.Errorf("admin list songs: %w", err)
	}
	defer rows.Close()

	out := make([]AdminSong, 0)
	for rows.Next() {
		var (
			item       AdminSong
			isCoverInt int
			deletedAt  sql.NullInt64
		)
		if err := rows.Scan(
			&item.ID, &item.BandID, &item.BandName, &item.Name, &item.Duration, &item.Key,
			&item.Position, &isCoverInt, &item.CoverArtist, &item.BPM, &item.Tuning,
			&item.CreatedAt, &item.UpdatedAt, &deletedAt,
		); err != nil {
			return nil, fmt.Errorf("scan admin song: %w", err)
		}
		item.IsCover = isCoverInt != 0
		if deletedAt.Valid {
			item.DeletedAt = deletedAt.Int64
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// adminGetSongByID fetches a single AdminSong (active or soft-deleted) with its joined band name.
func (s *SQLiteStore) adminGetSongByID(ctx context.Context, id string) (AdminSong, error) {
	var (
		item       AdminSong
		isCoverInt int
		deletedAt  sql.NullInt64
	)
	err := s.db.QueryRowContext(ctx, `
		SELECT s.id, s.band_id, COALESCE(b.name, ''), s.name, s.duration, s.key_sig,
		       s.position, s.is_cover, s.cover_artist, s.bpm, s.tuning,
		       s.created_at, s.updated_at, s.deleted_at
		FROM songs s
		LEFT JOIN bands b ON b.id = s.band_id
		WHERE s.id = ?
	`, id).Scan(
		&item.ID, &item.BandID, &item.BandName, &item.Name, &item.Duration, &item.Key,
		&item.Position, &isCoverInt, &item.CoverArtist, &item.BPM, &item.Tuning,
		&item.CreatedAt, &item.UpdatedAt, &deletedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return AdminSong{}, ErrNotFound
	}
	if err != nil {
		return AdminSong{}, fmt.Errorf("admin get song: %w", err)
	}
	item.IsCover = isCoverInt != 0
	if deletedAt.Valid {
		item.DeletedAt = deletedAt.Int64
	}
	return item, nil
}

// AdminCreateSong validates and inserts a new song record scoped to an active band.
func (s *SQLiteStore) AdminCreateSong(ctx context.Context, in AdminSongInput) (AdminSong, error) {
	clean, err := song.ValidateCreateInput(song.CreateInput{
		BandID:   in.BandID,
		Name:     in.Name,
		Duration: in.Duration,
		Key:      in.Key,
	})
	if err != nil {
		return AdminSong{}, err
	}

	if clean.BandID == "" {
		return AdminSong{}, &song.ValidationError{Field: "bandId", Key: "song.band_required", Message: "Selecione uma banda para a música."}
	}
	if err := s.requireActiveBand(ctx, clean.BandID); err != nil {
		return AdminSong{}, &song.ValidationError{Field: "bandId", Key: "song.band_not_found", Message: "Banda não encontrada."}
	}
	bandID := clean.BandID

	var maxPos int
	if err := s.db.QueryRowContext(ctx, `
		SELECT COALESCE(MAX(position), -1) FROM songs WHERE deleted_at IS NULL
	`).Scan(&maxPos); err != nil {
		return AdminSong{}, fmt.Errorf("read max position: %w", err)
	}

	id, err := newID()
	if err != nil {
		return AdminSong{}, err
	}
	now := unixNow()
	isCoverInt := 0
	coverArtist := ""
	if in.IsCover {
		isCoverInt = 1
		coverArtist = strings.TrimSpace(in.CoverArtist)
	}

	if _, err := s.db.ExecContext(ctx, `
		INSERT INTO songs (id, band_id, name, duration, key_sig, position, created_at, updated_at, is_cover, cover_artist, bpm, tuning)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, id, bandID, clean.Name, clean.Duration, clean.Key, maxPos+1, now, now,
		isCoverInt, coverArtist, strings.TrimSpace(in.BPM), strings.TrimSpace(in.Tuning)); err != nil {
		return AdminSong{}, fmt.Errorf("admin insert song: %w", err)
	}
	return s.adminGetSongByID(ctx, id)
}

// AdminUpdateSong updates core maintenance fields, band ownership, and
// updated_at for a song.
func (s *SQLiteStore) AdminUpdateSong(ctx context.Context, id string, in AdminSongInput) (AdminSong, error) {
	clean, err := song.ValidateCreateInput(song.CreateInput{
		BandID:   in.BandID,
		Name:     in.Name,
		Duration: in.Duration,
		Key:      in.Key,
	})
	if err != nil {
		return AdminSong{}, err
	}

	if clean.BandID == "" {
		return AdminSong{}, &song.ValidationError{Field: "bandId", Key: "song.band_required", Message: "Selecione uma banda para a música."}
	}
	if err := s.requireActiveBand(ctx, clean.BandID); err != nil {
		return AdminSong{}, &song.ValidationError{Field: "bandId", Key: "song.band_not_found", Message: "Banda não encontrada."}
	}
	bandID := clean.BandID

	isCoverInt := 0
	coverArtist := ""
	if in.IsCover {
		isCoverInt = 1
		coverArtist = strings.TrimSpace(in.CoverArtist)
	}

	now := unixNow()
	res, err := s.db.ExecContext(ctx, `
		UPDATE songs
		SET band_id = ?, name = ?, duration = ?, key_sig = ?,
		    is_cover = ?, cover_artist = ?, bpm = ?, tuning = ?,
		    updated_at = ?
		WHERE id = ?
	`, bandID, clean.Name, clean.Duration, clean.Key,
		isCoverInt, coverArtist, strings.TrimSpace(in.BPM), strings.TrimSpace(in.Tuning), now, id)
	if err != nil {
		return AdminSong{}, fmt.Errorf("admin update song: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return AdminSong{}, fmt.Errorf("admin update song rows affected: %w", err)
	}
	if affected == 0 {
		return AdminSong{}, ErrNotFound
	}
	return s.adminGetSongByID(ctx, id)
}

// AdminDeleteSong soft-deletes an active song by setting deleted_at and updated_at.
func (s *SQLiteStore) AdminDeleteSong(ctx context.Context, id string) error {
	now := unixNow()
	res, err := s.db.ExecContext(ctx, `
		UPDATE songs
		SET deleted_at = ?, updated_at = ?
		WHERE id = ? AND deleted_at IS NULL
	`, now, now, id)
	if err != nil {
		return fmt.Errorf("admin soft-delete song: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("admin soft-delete song rows affected: %w", err)
	}
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}

// AdminRestoreSong clears deleted_at on a soft-deleted song once its parent
// band has been verified to be active.
func (s *SQLiteStore) AdminRestoreSong(ctx context.Context, id string) (AdminSong, error) {
	existing, err := s.adminGetSongByID(ctx, id)
	if err != nil {
		return AdminSong{}, err
	}
	if existing.DeletedAt == 0 {
		return AdminSong{}, ErrNotFound
	}
	if err := s.requireActiveBand(ctx, existing.BandID); err != nil {
		return AdminSong{}, &song.ValidationError{
			Field:   "bandId",
			Key:     "admin.err_restore_band_first",
			Message: "Restaure a banda antes de restaurar esta música.",
		}
	}

	now := unixNow()
	res, err := s.db.ExecContext(ctx, `
		UPDATE songs
		SET deleted_at = NULL, updated_at = ?
		WHERE id = ? AND deleted_at IS NOT NULL
	`, now, id)
	if err != nil {
		return AdminSong{}, fmt.Errorf("admin restore song: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return AdminSong{}, fmt.Errorf("admin restore song rows affected: %w", err)
	}
	if affected == 0 {
		return AdminSong{}, ErrNotFound
	}
	return s.adminGetSongByID(ctx, id)
}
