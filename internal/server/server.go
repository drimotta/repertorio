// SPDX-License-Identifier: AGPL-3.0-or-later

// Package server exposes the Repertório JSON API and serves static frontend
// assets via Go's standard net/http ServeMux.
package server

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/a-h/templ"

	"software.drimotta.dev/repertorio/internal/i18n"
	"software.drimotta.dev/repertorio/internal/mailer"
	"software.drimotta.dev/repertorio/internal/song"
	"software.drimotta.dev/repertorio/internal/store"
	"software.drimotta.dev/repertorio/internal/streaming"
	"software.drimotta.dev/repertorio/internal/view"
)

const langCookieName = "repertorio_lang"

// Repository defines the persistence operations required by the HTTP handlers.
type Repository interface {
	List(ctx context.Context) ([]song.Song, error)
	ListByBand(ctx context.Context, bandID string) ([]song.Song, error)
	// SongBandID returns the band owning a song, for access checks.
	SongBandID(ctx context.Context, id string) (string, error)
	Create(ctx context.Context, raw song.CreateInput) (song.Song, error)
	UpdateField(ctx context.Context, id, field, rawValue string) (song.Song, error)
	GetDetails(ctx context.Context, id string) (song.Details, error)
	UpdateDetails(ctx context.Context, id string, in song.Details) (song.Details, error)
	Delete(ctx context.Context, id string) (song.Song, error)
	Restore(ctx context.Context, item song.Song) error
}

// Server wires HTTP routes to a Repository and static web asset filesystem.
type Server struct {
	repo          Repository
	authRepo      AuthRepository
	adminRepo     AdminRepository
	inviteRepo    InviteRepository
	bandRepo      BandRepository
	projectRepo   ProjectRepository
	resetRepo     PasswordResetRepository
	accountRepo   AccountRepository
	linkRepo      LinkRepository
	connRepo      GoogleConnectionRepository
	drive         *driveIntegration
	mailer        mailer.Sender
	baseURL       string
	resetLimiter  *rateLimiter
	accountLimit  *rateLimiter
	loginIPs      *rateLimiter
	loginAccounts *rateLimiter
	authRequired  bool
	secureCookies bool
	bodyTimeout   time.Duration
	background    *backgroundJobs
	staticFS      fs.FS
	assets        *AssetManifest
}

// New creates a new Server instance. If repo also implements AuthRepository,
// AdminRepository, or PasswordResetRepository, those endpoints are enabled
// automatically.
func New(repo Repository, staticFS fs.FS) *Server {
	s := &Server{
		repo:          repo,
		resetLimiter:  newRateLimiter(resetRateMaxReqs, rateWindow),
		accountLimit:  newRateLimiter(resetRateMaxReqs, rateWindow),
		loginIPs:      newRateLimiter(loginMaxPerIP, rateWindow),
		loginAccounts: newRateLimiter(loginMaxPerAccount, rateWindow),
		secureCookies: true,
		bodyTimeout:   defaultBodyTimeout,
		background:    newBackgroundJobs(backgroundMaxJobs, backgroundTimeout),
		staticFS:      staticFS,
		assets:        NewAssetManifest(staticFS),
	}
	if ar, ok := repo.(AuthRepository); ok {
		s.authRepo = ar
	}
	if adm, ok := repo.(AdminRepository); ok {
		s.adminRepo = adm
	}
	if inv, ok := repo.(InviteRepository); ok {
		s.inviteRepo = inv
	}
	if br, ok := repo.(BandRepository); ok {
		s.bandRepo = br
	}
	if pr, ok := repo.(ProjectRepository); ok {
		s.projectRepo = pr
	}
	if pr, ok := repo.(PasswordResetRepository); ok {
		s.resetRepo = pr
	}
	if ac, ok := repo.(AccountRepository); ok {
		s.accountRepo = ac
	}
	if lr, ok := repo.(LinkRepository); ok {
		s.linkRepo = lr
	}
	if cr, ok := repo.(GoogleConnectionRepository); ok {
		s.connRepo = cr
	}
	return s
}

// WithMailer configures the transactional email sender used for password
// recovery emails.
func (s *Server) WithMailer(m mailer.Sender) *Server {
	s.mailer = m
	return s
}

// WithBaseURL configures the canonical public origin (e.g.
// https://repertorio.drimotta.dev) used when generating password reset links.
func (s *Server) WithBaseURL(baseURL string) *Server {
	s.baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	return s
}

// WithAuthRequired enables or disables session gating on /api/songs endpoints.
func (s *Server) WithAuthRequired(required bool) *Server {
	s.authRequired = required
	return s
}

// WithSecureCookies controls the Secure attribute on session cookies.
// Defaults to true; disable only when ENV=development or ENV=test.
func (s *Server) WithSecureCookies(secure bool) *Server {
	s.secureCookies = secure
	return s
}

// Handler returns the configured http.Handler for the Repertório web app.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("POST /api/auth/login", s.handleLogin)
	mux.HandleFunc("POST /api/auth/logout", s.handleLogout)
	mux.HandleFunc("GET /api/auth/me", s.handleMe)
	mux.HandleFunc("POST /api/auth/band", s.requireAuth(s.handleSwitchBand))
	mux.HandleFunc("POST /api/bands", s.requireAuth(s.handleCreateBand))
	mux.HandleFunc("POST /api/auth/signup/{token}", s.handleSignupSubmit)
	mux.HandleFunc("POST /api/auth/forgot-password", s.handleForgotPassword)
	mux.HandleFunc("POST /api/auth/reset-password", s.handleResetPassword)

	mux.HandleFunc("GET /api/songs", s.requireAuth(s.handleListSongs))
	mux.HandleFunc("POST /api/songs", s.requireAuth(s.handleCreateSong))
	mux.HandleFunc("POST /api/songs/restore", s.requireAuth(s.handleRestoreSong))
	mux.HandleFunc("GET /api/songs/{id}", s.requireSongAccess(s.handleGetSongDetails))
	mux.HandleFunc("PUT /api/songs/{id}/details", s.requireSongAccess(s.handleUpdateSongDetails))
	mux.HandleFunc("PATCH /api/songs/{id}", s.requireSongAccess(s.handleUpdateSongField))
	mux.HandleFunc("DELETE /api/songs/{id}", s.requireSongAccess(s.handleDeleteSong))

	mux.HandleFunc("GET /{$}", s.handleIndexPage)
	mux.HandleFunc("GET /details/{id}", s.handleDetailsPage)
	mux.HandleFunc("GET /details", handleLegacyDetails)
	mux.HandleFunc("GET /band", s.handleBandPage)
	mux.HandleFunc("GET /projects", s.handleProjectsPage)
	mux.HandleFunc("GET /login", s.handleLoginPage)
	mux.HandleFunc("GET /login/signup/{token}", s.handleInviteLoginPage)
	mux.HandleFunc("GET /signup/{token}", s.handleSignupPage)
	mux.HandleFunc("GET /forgot-password", s.handleForgotPasswordPage)
	mux.HandleFunc("GET /reset-password/{token}", s.handleResetPasswordPage)
	mux.HandleFunc("GET /reset-password", handleLegacyResetPassword)
	// Prevent http.FileServer from implicitly redirecting /index.html to /
	// so clean routes are enforced strictly.
	mux.HandleFunc("GET /index.html", http.NotFound)

	s.registerAccountRoutes(mux)
	s.registerBandRoutes(mux)
	s.registerProjectRoutes(mux)
	s.registerLinkRoutes(mux)
	s.registerDriveRoutes(mux)
	s.registerAdminRoutes(mux)

	if s.staticFS != nil {
		mux.Handle("/", s.assets.Middleware(http.FileServer(http.FS(s.staticFS))))
	}
	return s.securityHeaders(s.limitBodies(mux))
}

// requestLocale resolves the preferred UI language for a request.
func (s *Server) requestLocale(r *http.Request) string {
	return localeFromRequest(r)
}

// localeFromRequest prioritizes the repertorio_lang cookie, which i18n.js keeps
// equal to the language on screen, before falling back to the HTTP
// Accept-Language header.
func localeFromRequest(r *http.Request) string {
	if c, err := r.Cookie(langCookieName); err == nil && c.Value != "" {
		return i18n.ResolveLocale(c.Value)
	}
	return i18n.ResolveLocale(r.Header.Get("Accept-Language"))
}

// renderPage writes a templ.Component as an HTML5 UTF-8 HTTP response with
// the server's AssetManifest attached to the render context for cache busting.
func (s *Server) renderPage(w http.ResponseWriter, r *http.Request, page templ.Component) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	ctx := view.WithAssetResolver(r.Context(), s.assets.URL)
	if err := page.Render(ctx, w); err != nil {
		http.Error(w, reqMsg(r, "http.render_error"), http.StatusInternalServerError)
	}
}

func (s *Server) handleIndexPage(w http.ResponseWriter, r *http.Request) {
	s.renderPage(w, r, view.IndexPage(s.requestLocale(r)))
}

func (s *Server) handleDetailsPage(w http.ResponseWriter, r *http.Request) {
	s.renderPage(w, r, view.DetailsPage(s.requestLocale(r), r.PathValue("id")))
}

// handleLegacyDetails keeps links shared while songs were addressed as
// /details?id=... working.
func handleLegacyDetails(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	if id == "" {
		http.Redirect(w, r, "/", http.StatusMovedPermanently)
		return
	}
	http.Redirect(w, r, "/details/"+url.PathEscape(id), http.StatusMovedPermanently)
}

func (s *Server) handleBandPage(w http.ResponseWriter, r *http.Request) {
	s.renderPage(w, r, view.BandPage(s.requestLocale(r)))
}

func (s *Server) handleProjectsPage(w http.ResponseWriter, r *http.Request) {
	s.renderPage(w, r, view.ProjectsPage(s.requestLocale(r)))
}

func (s *Server) handleLoginPage(w http.ResponseWriter, r *http.Request) {
	s.renderPage(w, r, view.LoginPage(s.requestLocale(r), "/"))
}

// handleInviteLoginPage signs in someone who came from an invite and sends them
// back to it. Building the destination here means a crafted sign-in link can
// only ever lead to a page of this site.
func (s *Server) handleInviteLoginPage(w http.ResponseWriter, r *http.Request) {
	next := "/signup/" + url.PathEscape(r.PathValue("token"))
	s.renderPage(w, r, view.LoginPage(s.requestLocale(r), next))
}

func (s *Server) handleForgotPasswordPage(w http.ResponseWriter, r *http.Request) {
	s.renderPage(w, r, view.ForgotPasswordPage(s.requestLocale(r)))
}

func (s *Server) handleResetPasswordPage(w http.ResponseWriter, r *http.Request) {
	token := strings.TrimSpace(r.PathValue("token"))
	valid := false
	if token != "" && s.resetRepo != nil {
		if _, err := s.resetRepo.ValidatePasswordResetToken(r.Context(), token); err == nil {
			valid = true
		}
	}
	s.renderPage(w, r, view.ResetPasswordPage(s.requestLocale(r), token, valid))
}

// handleLegacyResetPassword keeps emails sent with /reset-password?token=...
// working.
func handleLegacyResetPassword(w http.ResponseWriter, r *http.Request) {
	token := r.URL.Query().Get("token")
	if token == "" {
		http.Redirect(w, r, "/forgot-password", http.StatusMovedPermanently)
		return
	}
	http.Redirect(w, r, "/reset-password/"+url.PathEscape(token), http.StatusMovedPermanently)
}

func (s *Server) handleListSongs(w http.ResponseWriter, r *http.Request) {
	var (
		items []song.Song
		err   error
	)
	if s.authRequired && s.authRepo != nil {
		if user, ok := s.currentUser(r); ok {
			bandID, _, berr := s.activeBandID(r, user)
			if berr != nil {
				writeError(w, http.StatusInternalServerError, "", reqMsg(r, "http.load_error"))
				return
			}
			if bandID == "" {
				items = []song.Song{}
			} else {
				items, err = s.repo.ListByBand(r.Context(), bandID)
			}
		} else {
			items = []song.Song{}
		}
	} else {
		items, err = s.repo.List(r.Context())
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "", reqMsg(r, "http.load_error"))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"songs":   items,
		"summary": song.ComputeSummary(items),
	})
}

func (s *Server) handleCreateSong(w http.ResponseWriter, r *http.Request) {
	var in song.CreateInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "", reqMsg(r, "http.bad_request"))
		return
	}
	// If the caller omitted bandId, default to the authenticated user's active band.
	if strings.TrimSpace(in.BandID) == "" && s.authRepo != nil {
		if user, ok := s.currentUser(r); ok {
			if bandID, _, err := s.activeBandID(r, user); err == nil && bandID != "" {
				in.BandID = bandID
			}
		}
	}
	// Without any band, the store rejects the song with a validation error.
	if strings.TrimSpace(in.BandID) != "" {
		if err := s.checkBandAccess(r, strings.TrimSpace(in.BandID)); err != nil {
			handleRepoError(w, r, err)
			return
		}
	}
	created, err := s.repo.Create(r.Context(), in)
	if err != nil {
		handleRepoError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

// songDetailsResponse is a song's details plus the player for its streaming
// link, which is null when the link has none.
type songDetailsResponse struct {
	song.Details
	Player *streaming.Player `json:"streamingPlayer"`
}

// withPlayer adds the player derived from the song's streaming link. It is
// worked out on every request, never stored, so supporting another service
// also covers links saved earlier.
func withPlayer(d song.Details) songDetailsResponse {
	return songDetailsResponse{Details: d, Player: streaming.PlayerFor(d.StreamingURL)}
}

func (s *Server) handleGetSongDetails(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	details, err := s.repo.GetDetails(r.Context(), id)
	if err != nil {
		handleRepoError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, withPlayer(details))
}

func (s *Server) handleUpdateSongDetails(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var payload song.Details
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeError(w, http.StatusBadRequest, "", reqMsg(r, "http.bad_request"))
		return
	}
	updated, err := s.repo.UpdateDetails(r.Context(), id, payload)
	if err != nil {
		handleRepoError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, withPlayer(updated))
}

func (s *Server) handleUpdateSongField(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var payload struct {
		Field string `json:"field"`
		Value string `json:"value"`
	}
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeError(w, http.StatusBadRequest, "", reqMsg(r, "http.bad_request"))
		return
	}
	updated, err := s.repo.UpdateField(r.Context(), id, payload.Field, payload.Value)
	if err != nil {
		handleRepoError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleDeleteSong(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	removed, err := s.repo.Delete(r.Context(), id)
	if err != nil {
		handleRepoError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, removed)
}

func (s *Server) handleRestoreSong(w http.ResponseWriter, r *http.Request) {
	var item song.Song
	if err := json.NewDecoder(r.Body).Decode(&item); err != nil {
		writeError(w, http.StatusBadRequest, "", reqMsg(r, "http.bad_request"))
		return
	}
	// The store refuses IDs owned by a band other than item.BandID.
	if err := s.checkBandAccess(r, strings.TrimSpace(item.BandID)); err != nil {
		handleRepoError(w, r, err)
		return
	}
	if err := s.repo.Restore(r.Context(), item); err != nil {
		handleRepoError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, item)
}

// handleRepoError maps song store errors to HTTP responses in the caller's
// language.
func handleRepoError(w http.ResponseWriter, r *http.Request, err error) {
	var valErr *song.ValidationError
	if errors.As(err, &valErr) {
		writeError(w, http.StatusBadRequest, valErr.Field, validationMsg(r, valErr))
		return
	}
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "", reqMsg(r, "song.not_found"))
		return
	}
	writeError(w, http.StatusInternalServerError, "", reqMsg(r, "http.internal_error"))
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, field, message string) {
	writeJSON(w, status, map[string]string{
		"field": field,
		"error": message,
	})
}
