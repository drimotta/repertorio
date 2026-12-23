// SPDX-License-Identifier: AGPL-3.0-or-later

package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"software.drimotta.dev/repertorio/internal/auth"
	"software.drimotta.dev/repertorio/internal/song"
)

// ErrConflict is returned when an insert or update violates a uniqueness
// constraint such as a duplicate user email address.
var ErrConflict = errors.New("resource already exists")

// AdminStats aggregates high-level entity counts for the admin overview panel.
type AdminStats struct {
	Users          int `json:"users"`
	Admins         int `json:"admins"`
	Bands          int `json:"bands"`
	Songs          int `json:"songs"`
	ActiveSessions int `json:"activeSessions"`
}

// AdminUser represents a user record enriched with maintenance metadata.
type AdminUser struct {
	ID        string `json:"id"`
	Email     string `json:"email"`
	Phone     string `json:"phone"`
	Name      string `json:"name"`
	IsAdmin   bool   `json:"isAdmin"`
	BandCount int    `json:"bandCount"`
	CreatedAt string `json:"createdAt"`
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

// AdminBand represents a band record enriched with member and song counts.
type AdminBand struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	MemberCount int    `json:"memberCount"`
	SongCount   int    `json:"songCount"`
	CreatedAt   string `json:"createdAt"`
}

// AdminBandMember represents a user's membership, persona, and role within a band.
type AdminBandMember struct {
	UserID     string `json:"userId"`
	UserName   string `json:"userName"`
	UserEmail  string `json:"userEmail"`
	UserPhone  string `json:"userPhone,omitempty"`
	Role       string `json:"role"`
	StageName  string `json:"stageName"`
	Instrument string `json:"instrument"`
}

// AdminSong represents a song record with its associated band metadata for admin maintenance.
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
	CreatedAt   string `json:"createdAt"`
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

// AdminGetStats returns entity counts across users, bands, songs, and active sessions.
func (s *SQLiteStore) AdminGetStats(ctx context.Context) (AdminStats, error) {
	var stats AdminStats
	now := time.Now().UTC().Format(time.RFC3339Nano)
	err := s.db.QueryRowContext(ctx, `
		SELECT
			(SELECT COUNT(*) FROM users),
			(SELECT COUNT(*) FROM users WHERE is_admin != 0),
			(SELECT COUNT(*) FROM bands),
			(SELECT COUNT(*) FROM songs),
			(SELECT COUNT(*) FROM sessions WHERE expires_at > ?)
	`, now).Scan(&stats.Users, &stats.Admins, &stats.Bands, &stats.Songs, &stats.ActiveSessions)
	if err != nil {
		return AdminStats{}, fmt.Errorf("admin stats: %w", err)
	}
	return stats, nil
}

// AdminListUsers returns all registered users ordered newest-first, along with
// how many bands each user belongs to.
func (s *SQLiteStore) AdminListUsers(ctx context.Context) ([]AdminUser, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT u.id, u.email, u.phone, u.name, u.is_admin, u.created_at,
		       COUNT(bm.band_id) AS band_count
		FROM users u
		LEFT JOIN band_members bm ON bm.user_id = u.id
		GROUP BY u.id
		ORDER BY u.created_at DESC, u.name ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("admin list users: %w", err)
	}
	defer rows.Close()

	out := make([]AdminUser, 0)
	for rows.Next() {
		var (
			u        AdminUser
			adminInt int
		)
		if err := rows.Scan(&u.ID, &u.Email, &u.Phone, &u.Name, &adminInt, &u.CreatedAt, &u.BandCount); err != nil {
			return nil, fmt.Errorf("scan admin user: %w", err)
		}
		u.IsAdmin = adminInt != 0
		out = append(out, u)
	}
	return out, rows.Err()
}

// adminGetUserByID loads a single enriched AdminUser by primary key.
func (s *SQLiteStore) adminGetUserByID(ctx context.Context, id string) (AdminUser, error) {
	var (
		u        AdminUser
		adminInt int
	)
	err := s.db.QueryRowContext(ctx, `
		SELECT u.id, u.email, u.phone, u.name, u.is_admin, u.created_at,
		       COUNT(bm.band_id) AS band_count
		FROM users u
		LEFT JOIN band_members bm ON bm.user_id = u.id
		WHERE u.id = ?
		GROUP BY u.id
	`, id).Scan(&u.ID, &u.Email, &u.Phone, &u.Name, &adminInt, &u.CreatedAt, &u.BandCount)
	if errors.Is(err, sql.ErrNoRows) {
		return AdminUser{}, ErrNotFound
	}
	if err != nil {
		return AdminUser{}, fmt.Errorf("admin get user: %w", err)
	}
	u.IsAdmin = adminInt != 0
	return u, nil
}

// AdminCreateUser validates and inserts a new user account, mapping duplicate
// email constraints to ErrConflict so the API can return HTTP 409.
func (s *SQLiteStore) AdminCreateUser(ctx context.Context, in AdminUserCreateInput) (AdminUser, error) {
	u, err := s.createUser(ctx, in.Email, in.Phone, in.Name, in.Password, in.IsAdmin)
	if err != nil {
		if isUniqueConstraintErr(err) {
			return AdminUser{}, ErrConflict
		}
		return AdminUser{}, err
	}
	return s.adminGetUserByID(ctx, u.ID)
}

// AdminUpdateUser updates profile fields, admin status, and optionally resets
// the password hash when in.Password is non-empty.
func (s *SQLiteStore) AdminUpdateUser(ctx context.Context, id string, in AdminUserUpdateInput) (AdminUser, error) {
	normEmail := strings.ToLower(strings.TrimSpace(in.Email))
	normName := strings.TrimSpace(in.Name)
	normPhone := strings.TrimSpace(in.Phone)

	if normEmail == "" || !strings.Contains(normEmail, "@") {
		return AdminUser{}, &song.ValidationError{Field: "email", Message: "E-mail inválido."}
	}
	if normName == "" {
		return AdminUser{}, &song.ValidationError{Field: "name", Message: "O nome não pode ficar vazio."}
	}

	adminInt := 0
	if in.IsAdmin {
		adminInt = 1
	}

	var (
		res sql.Result
		err error
	)
	if strings.TrimSpace(in.Password) != "" {
		hash, hashErr := auth.HashPassword(in.Password)
		if hashErr != nil {
			return AdminUser{}, &song.ValidationError{Field: "password", Message: "Senha inválida."}
		}
		res, err = s.db.ExecContext(ctx, `
			UPDATE users
			SET email = ?, phone = ?, name = ?, is_admin = ?, password_hash = ?
			WHERE id = ?
		`, normEmail, normPhone, normName, adminInt, hash, id)
	} else {
		res, err = s.db.ExecContext(ctx, `
			UPDATE users
			SET email = ?, phone = ?, name = ?, is_admin = ?
			WHERE id = ?
		`, normEmail, normPhone, normName, adminInt, id)
	}
	if err != nil {
		if isUniqueConstraintErr(err) {
			return AdminUser{}, ErrConflict
		}
		return AdminUser{}, fmt.Errorf("admin update user: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return AdminUser{}, fmt.Errorf("admin update user rows affected: %w", err)
	}
	if affected == 0 {
		return AdminUser{}, ErrNotFound
	}
	return s.adminGetUserByID(ctx, id)
}

// AdminDeleteUser removes a user and explicitly deletes dependent sessions and
// band memberships in a single transaction.
// Explicit cleanup ensures referential integrity even when SQLite PRAGMA
// foreign_keys is disabled on the connection.
func (s *SQLiteStore) AdminDeleteUser(ctx context.Context, id string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin delete user tx: %w", err)
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ?`, id); err != nil {
		return fmt.Errorf("delete user sessions: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM band_members WHERE user_id = ?`, id); err != nil {
		return fmt.Errorf("delete user band memberships: %w", err)
	}
	res, err := tx.ExecContext(ctx, `DELETE FROM users WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("delete user: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("delete user rows affected: %w", err)
	}
	if affected == 0 {
		return ErrNotFound
	}
	return tx.Commit()
}

// AdminListBands returns all bands ordered newest-first with member and song counts.
func (s *SQLiteStore) AdminListBands(ctx context.Context) ([]AdminBand, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT b.id, b.name, b.created_at,
		       (SELECT COUNT(*) FROM band_members bm WHERE bm.band_id = b.id) AS member_count,
		       (SELECT COUNT(*) FROM songs s WHERE s.band_id = b.id) AS song_count
		FROM bands b
		ORDER BY b.created_at DESC, b.name ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("admin list bands: %w", err)
	}
	defer rows.Close()

	out := make([]AdminBand, 0)
	for rows.Next() {
		var b AdminBand
		if err := rows.Scan(&b.ID, &b.Name, &b.CreatedAt, &b.MemberCount, &b.SongCount); err != nil {
			return nil, fmt.Errorf("scan admin band: %w", err)
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// adminGetBandByID fetches a single AdminBand with its member and song counts.
func (s *SQLiteStore) adminGetBandByID(ctx context.Context, id string) (AdminBand, error) {
	var b AdminBand
	err := s.db.QueryRowContext(ctx, `
		SELECT b.id, b.name, b.created_at,
		       (SELECT COUNT(*) FROM band_members bm WHERE bm.band_id = b.id) AS member_count,
		       (SELECT COUNT(*) FROM songs s WHERE s.band_id = b.id) AS song_count
		FROM bands b
		WHERE b.id = ?
	`, id).Scan(&b.ID, &b.Name, &b.CreatedAt, &b.MemberCount, &b.SongCount)
	if errors.Is(err, sql.ErrNoRows) {
		return AdminBand{}, ErrNotFound
	}
	if err != nil {
		return AdminBand{}, fmt.Errorf("admin get band: %w", err)
	}
	return b, nil
}

// AdminCreateBand creates a band and optionally assigns ownerUserID as its initial owner.
func (s *SQLiteStore) AdminCreateBand(ctx context.Context, name, ownerUserID string) (AdminBand, error) {
	normName := strings.TrimSpace(name)
	if normName == "" {
		return AdminBand{}, &song.ValidationError{Field: "name", Message: "O nome da banda não pode ficar vazio."}
	}

	id, err := newID()
	if err != nil {
		return AdminBand{}, err
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return AdminBand{}, fmt.Errorf("begin admin create band tx: %w", err)
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO bands (id, name, created_at)
		VALUES (?, ?, ?)
	`, id, normName, now); err != nil {
		return AdminBand{}, fmt.Errorf("insert band: %w", err)
	}

	if strings.TrimSpace(ownerUserID) != "" {
		var exists int
		if err := tx.QueryRowContext(ctx, `SELECT 1 FROM users WHERE id = ?`, ownerUserID).Scan(&exists); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return AdminBand{}, &song.ValidationError{Field: "ownerUserId", Message: "Usuário proprietário não encontrado."}
			}
			return AdminBand{}, fmt.Errorf("check owner user: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO band_members (user_id, band_id, role)
			VALUES (?, ?, 'owner')
		`, ownerUserID, id); err != nil {
			return AdminBand{}, fmt.Errorf("insert band owner: %w", err)
		}
	}

	if err := tx.Commit(); err != nil {
		return AdminBand{}, fmt.Errorf("commit admin create band tx: %w", err)
	}
	return s.adminGetBandByID(ctx, id)
}

// AdminUpdateBand renames an existing band.
func (s *SQLiteStore) AdminUpdateBand(ctx context.Context, id, name string) (AdminBand, error) {
	normName := strings.TrimSpace(name)
	if normName == "" {
		return AdminBand{}, &song.ValidationError{Field: "name", Message: "O nome da banda não pode ficar vazio."}
	}

	res, err := s.db.ExecContext(ctx, `UPDATE bands SET name = ? WHERE id = ?`, normName, id)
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

// AdminDeleteBand deletes a band along with its memberships and songs in a
// single transaction so no orphaned songs can remain.
func (s *SQLiteStore) AdminDeleteBand(ctx context.Context, id string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin delete band tx: %w", err)
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, `DELETE FROM band_members WHERE band_id = ?`, id); err != nil {
		return fmt.Errorf("delete band memberships: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM songs WHERE band_id = ?`, id); err != nil {
		return fmt.Errorf("delete band songs: %w", err)
	}
	res, err := tx.ExecContext(ctx, `DELETE FROM bands WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("delete band: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("delete band rows affected: %w", err)
	}
	if affected == 0 {
		return ErrNotFound
	}
	return tx.Commit()
}

// AdminListBandMembers returns all members of bandID ordered with owners first.
func (s *SQLiteStore) AdminListBandMembers(ctx context.Context, bandID string) ([]AdminBandMember, error) {
	if _, err := s.adminGetBandByID(ctx, bandID); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT u.id, u.name, u.email, u.phone, bm.role, bm.stage_name, bm.instrument
		FROM band_members bm
		JOIN users u ON u.id = bm.user_id
		WHERE bm.band_id = ?
		ORDER BY CASE bm.role WHEN 'owner' THEN 0 ELSE 1 END, u.name ASC
	`, bandID)
	if err != nil {
		return nil, fmt.Errorf("admin list band members: %w", err)
	}
	defer rows.Close()

	out := make([]AdminBandMember, 0)
	for rows.Next() {
		var m AdminBandMember
		if err := rows.Scan(&m.UserID, &m.UserName, &m.UserEmail, &m.UserPhone, &m.Role, &m.StageName, &m.Instrument); err != nil {
			return nil, fmt.Errorf("scan band member: %w", err)
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// AdminUpsertBandMember adds userID to bandID or updates their role ("owner" or "member").
func (s *SQLiteStore) AdminUpsertBandMember(ctx context.Context, bandID, userID, role string) error {
	if role != "owner" && role != "member" {
		role = "member"
	}
	if _, err := s.adminGetBandByID(ctx, bandID); err != nil {
		return err
	}
	if _, err := s.adminGetUserByID(ctx, userID); err != nil {
		return err
	}
	if _, err := s.db.ExecContext(ctx, `
		INSERT INTO band_members (user_id, band_id, role)
		VALUES (?, ?, ?)
		ON CONFLICT(user_id, band_id) DO UPDATE SET role = excluded.role
	`, userID, bandID, role); err != nil {
		return fmt.Errorf("upsert band member: %w", err)
	}
	return nil
}

// AdminRemoveBandMember removes userID from bandID.
func (s *SQLiteStore) AdminRemoveBandMember(ctx context.Context, bandID, userID string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM band_members WHERE band_id = ? AND user_id = ?`, bandID, userID)
	if err != nil {
		return fmt.Errorf("remove band member: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("remove band member rows affected: %w", err)
	}
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}

// AdminListSongs returns all songs across all bands with joined band names.
func (s *SQLiteStore) AdminListSongs(ctx context.Context) ([]AdminSong, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT s.id, s.band_id, COALESCE(b.name, ''), s.name, s.duration, s.key_sig,
		       s.position, s.is_cover, s.cover_artist, s.bpm, s.tuning, s.created_at
		FROM songs s
		LEFT JOIN bands b ON b.id = s.band_id
		ORDER BY s.position ASC, s.created_at DESC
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
		)
		if err := rows.Scan(
			&item.ID, &item.BandID, &item.BandName, &item.Name, &item.Duration, &item.Key,
			&item.Position, &isCoverInt, &item.CoverArtist, &item.BPM, &item.Tuning, &item.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan admin song: %w", err)
		}
		item.IsCover = isCoverInt != 0
		out = append(out, item)
	}
	return out, rows.Err()
}

// adminGetSongByID fetches a single AdminSong with its joined band name.
func (s *SQLiteStore) adminGetSongByID(ctx context.Context, id string) (AdminSong, error) {
	var (
		item       AdminSong
		isCoverInt int
	)
	err := s.db.QueryRowContext(ctx, `
		SELECT s.id, s.band_id, COALESCE(b.name, ''), s.name, s.duration, s.key_sig,
		       s.position, s.is_cover, s.cover_artist, s.bpm, s.tuning, s.created_at
		FROM songs s
		LEFT JOIN bands b ON b.id = s.band_id
		WHERE s.id = ?
	`, id).Scan(
		&item.ID, &item.BandID, &item.BandName, &item.Name, &item.Duration, &item.Key,
		&item.Position, &isCoverInt, &item.CoverArtist, &item.BPM, &item.Tuning, &item.CreatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return AdminSong{}, ErrNotFound
	}
	if err != nil {
		return AdminSong{}, fmt.Errorf("admin get song: %w", err)
	}
	item.IsCover = isCoverInt != 0
	return item, nil
}

// AdminCreateSong validates and inserts a new song record scoped to a valid band.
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
		return AdminSong{}, &song.ValidationError{Field: "bandId", Message: "Selecione uma banda para a música."}
	}
	if _, err := s.adminGetBandByID(ctx, clean.BandID); err != nil {
		return AdminSong{}, &song.ValidationError{Field: "bandId", Message: "Banda não encontrada."}
	}
	bandID := clean.BandID

	var maxPos int
	if err := s.db.QueryRowContext(ctx, `SELECT COALESCE(MAX(position), -1) FROM songs`).Scan(&maxPos); err != nil {
		return AdminSong{}, fmt.Errorf("read max position: %w", err)
	}

	id, err := newID()
	if err != nil {
		return AdminSong{}, err
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	isCoverInt := 0
	coverArtist := ""
	if in.IsCover {
		isCoverInt = 1
		coverArtist = strings.TrimSpace(in.CoverArtist)
	}

	if _, err := s.db.ExecContext(ctx, `
		INSERT INTO songs (id, band_id, name, duration, key_sig, position, created_at, is_cover, cover_artist, bpm, tuning)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, id, bandID, clean.Name, clean.Duration, clean.Key, maxPos+1, now,
		isCoverInt, coverArtist, strings.TrimSpace(in.BPM), strings.TrimSpace(in.Tuning)); err != nil {
		return AdminSong{}, fmt.Errorf("admin insert song: %w", err)
	}
	return s.adminGetSongByID(ctx, id)
}

// AdminUpdateSong updates core maintenance fields and band ownership for a song.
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
		return AdminSong{}, &song.ValidationError{Field: "bandId", Message: "Selecione uma banda para a música."}
	}
	if _, err := s.adminGetBandByID(ctx, clean.BandID); err != nil {
		return AdminSong{}, &song.ValidationError{Field: "bandId", Message: "Banda não encontrada."}
	}
	bandID := clean.BandID

	isCoverInt := 0
	coverArtist := ""
	if in.IsCover {
		isCoverInt = 1
		coverArtist = strings.TrimSpace(in.CoverArtist)
	}

	res, err := s.db.ExecContext(ctx, `
		UPDATE songs
		SET band_id = ?, name = ?, duration = ?, key_sig = ?,
		    is_cover = ?, cover_artist = ?, bpm = ?, tuning = ?
		WHERE id = ?
	`, bandID, clean.Name, clean.Duration, clean.Key,
		isCoverInt, coverArtist, strings.TrimSpace(in.BPM), strings.TrimSpace(in.Tuning), id)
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

// AdminDeleteSong removes a song by ID.
func (s *SQLiteStore) AdminDeleteSong(ctx context.Context, id string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM songs WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("admin delete song: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("admin delete song rows affected: %w", err)
	}
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}
