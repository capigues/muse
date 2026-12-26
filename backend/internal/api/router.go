package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/muse/backend/internal/auth"
	"github.com/muse/backend/internal/mixtape"
	"github.com/muse/backend/internal/streamcount"
)

type MediaReader interface {
	Open(ctx context.Context, key string) (io.ReadSeekCloser, time.Time, error)
}

type TelemetryStore interface {
	GetTrack(ctx context.Context, id string) (mixtape.Track, error)
	ListTracksByMixtape(ctx context.Context, mixtapeID string) ([]mixtape.Track, error)
	RecordDownload(ctx context.Context, targetType, targetID, userID, ipHash string) error
	InsertPlaybackEvent(ctx context.Context, ev streamcount.PlaybackEvent) error
	ListStreamModels(ctx context.Context) ([]streamcount.ModelSpec, error)
	PromoteStreamModel(ctx context.Context, modelID string) error
	GetMixtapeAnalytics(ctx context.Context, mixtapeID, modelID string, windowDays int) (streamcount.MixtapeAnalytics, error)
	AddLike(ctx context.Context, userID, targetType, targetID string) error
	RemoveLike(ctx context.Context, userID, targetType, targetID string) error
	ListFavoriteMixtapes(ctx context.Context, userID string) ([]mixtape.Mixtape, error)
	ListFavoriteTrackIDs(ctx context.Context, userID string) ([]string, error)
	CreateReport(ctx context.Context, r Report) (Report, error)
	ListOpenReports(ctx context.Context) ([]Report, error)
	UpdateReportStatus(ctx context.Context, id, status string) error
	UnpublishMixtape(ctx context.Context, id string) error
	SuspendUser(ctx context.Context, id string) error
	GetArtistProfile(ctx context.Context, username, activeModelID string) (ArtistProfile, error)
	ListMixtapesByCreator(ctx context.Context, creatorID string) ([]mixtape.Mixtape, error)
	UpdateUserProfile(ctx context.Context, userID, displayName, bio string) (auth.User, error)
	CreateStreamModel(ctx context.Context, spec streamcount.ModelSpec) (streamcount.ModelSpec, error)
	GetStreamModel(ctx context.Context, id string) (streamcount.ModelSpec, error)
	ListPlaybackEvents(ctx context.Context) ([]streamcount.PlaybackEvent, error)
	RecordAttribution(ctx context.Context, attr streamcount.Attribution) (bool, error)
	GetAdminOverview(ctx context.Context, activeModelID string, windowDays int) (AdminOverview, error)
}

type Deps struct {
	AuthSvc      *auth.Service
	Tokens       *auth.TokenManager
	MixtapeSvc   *mixtape.Service
	Media        MediaReader
	Telemetry    TelemetryStore
	StreamEngine *streamcount.Engine
}

type Server struct {
	deps Deps
}

func NewRouter(deps Deps) http.Handler {
	s := &Server{deps: deps}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", s.handleHealth)
	mux.HandleFunc("GET /api/health", s.handleHealth)
	mux.HandleFunc("POST /api/auth/register", s.handleRegister)
	mux.HandleFunc("POST /api/auth/login", s.handleLogin)

	mux.HandleFunc("GET /api/mixtapes", s.handleListMixtapes)
	mux.HandleFunc("GET /api/mixtapes/{id}", s.handleGetMixtape)
	mux.HandleFunc("GET /api/mixtapes/{id}/tracks", s.handleListTracks)
	mux.HandleFunc("GET /api/mixtapes/{id}/cover", s.handleGetCover)
	mux.HandleFunc("GET /api/mixtapes/{id}/download", s.handleDownloadMixtapeZip)
	mux.HandleFunc("GET /api/artists/{username}", s.handleGetArtistProfile)
	mux.HandleFunc("GET /api/tracks/{id}/stream", s.handleStreamTrack)
	mux.HandleFunc("GET /api/tracks/{id}/download", s.handleDownloadTrack)
	mux.HandleFunc("POST /api/telemetry/playback", s.handlePlaybackTelemetry)

	mux.Handle("POST /api/auth/upgrade-artist", auth.RequireAuth(deps.Tokens, http.HandlerFunc(s.handleUpgradeArtist)))
	mux.Handle("POST /api/mixtapes", auth.RequireAuth(deps.Tokens, http.HandlerFunc(s.handleCreateMixtape)))
	mux.Handle("POST /api/mixtapes/{id}/publish", auth.RequireAuth(deps.Tokens, http.HandlerFunc(s.handlePublishMixtape)))
	mux.Handle("POST /api/mixtapes/{id}/tracks", auth.RequireAuth(deps.Tokens, http.HandlerFunc(s.handleUploadTrack)))
	mux.Handle("POST /api/mixtapes/{id}/cover", auth.RequireAuth(deps.Tokens, http.HandlerFunc(s.handleUploadCover)))
	mux.Handle("POST /api/likes", auth.RequireAuth(deps.Tokens, http.HandlerFunc(s.handleAddLike)))
	mux.Handle("DELETE /api/likes", auth.RequireAuth(deps.Tokens, http.HandlerFunc(s.handleRemoveLike)))
	mux.Handle("GET /api/me/favorites", auth.RequireAuth(deps.Tokens, http.HandlerFunc(s.handleListFavorites)))
	mux.Handle("PATCH /api/me/profile", auth.RequireAuth(deps.Tokens, http.HandlerFunc(s.handleUpdateProfile)))
	mux.Handle("GET /api/studio/mixtapes", auth.RequireAuth(deps.Tokens, http.HandlerFunc(s.handleStudioMixtapes)))
	mux.Handle("GET /api/analytics/mixtapes/{id}", auth.RequireAuth(deps.Tokens, http.HandlerFunc(s.handleMixtapeAnalytics)))
	mux.Handle("GET /api/stream-models", auth.RequireAuth(deps.Tokens, http.HandlerFunc(s.handleListStreamModels)))
	mux.Handle("POST /api/stream-models/{id}/promote", auth.RequireAuth(deps.Tokens, http.HandlerFunc(s.handlePromoteStreamModel)))
	mux.Handle("POST /api/reports", auth.RequireAuth(deps.Tokens, http.HandlerFunc(s.handleCreateReport)))
	mux.Handle("GET /api/admin/overview", auth.RequireAuth(deps.Tokens, http.HandlerFunc(s.handleAdminOverview)))
	mux.Handle("POST /api/admin/stream-models", auth.RequireAuth(deps.Tokens, http.HandlerFunc(s.handleCreateShadowModel)))
	mux.Handle("POST /api/admin/stream-models/{id}/replay", auth.RequireAuth(deps.Tokens, http.HandlerFunc(s.handleReplayStreamModel)))
	mux.Handle("GET /api/admin/reports", auth.RequireAuth(deps.Tokens, http.HandlerFunc(s.handleListReports)))
	mux.Handle("POST /api/admin/reports/{id}/resolve", auth.RequireAuth(deps.Tokens, http.HandlerFunc(s.handleResolveReport)))
	mux.Handle("POST /api/admin/mixtapes/{id}/unpublish", auth.RequireAuth(deps.Tokens, http.HandlerFunc(s.handleAdminUnpublishMixtape)))
	mux.Handle("POST /api/admin/users/{id}/suspend", auth.RequireAuth(deps.Tokens, http.HandlerFunc(s.handleAdminSuspendUser)))

	return mux
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status": "ok",
		"time":   time.Now().UTC(),
	})
}

func (s *Server) handleRegister(w http.ResponseWriter, r *http.Request) {
	var in auth.RegisterInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json body")
		return
	}

	res, err := s.deps.AuthSvc.Register(r.Context(), in)
	if err != nil {
		switch {
		case errors.Is(err, auth.ErrValidation):
			writeError(w, http.StatusBadRequest, err.Error())
		case errors.Is(err, auth.ErrDuplicateUser):
			writeError(w, http.StatusConflict, err.Error())
		default:
			writeError(w, http.StatusInternalServerError, "registration failed")
		}
		return
	}
	writeJSON(w, http.StatusCreated, res)
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var in auth.LoginInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json body")
		return
	}

	res, err := s.deps.AuthSvc.Login(r.Context(), in)
	if err != nil {
		switch {
		case errors.Is(err, auth.ErrInvalidCredentials):
			writeError(w, http.StatusUnauthorized, err.Error())
		case errors.Is(err, auth.ErrAccountSuspended):
			writeError(w, http.StatusForbidden, err.Error())
		default:
			writeError(w, http.StatusInternalServerError, "login failed")
		}
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleUpgradeArtist(w http.ResponseWriter, r *http.Request) {
	id, ok := auth.IdentityFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	res, err := s.deps.AuthSvc.UpgradeToArtist(r.Context(), id.UserID)
	if err != nil {
		if errors.Is(err, auth.ErrNotFound) {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to upgrade account")
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleListMixtapes(w http.ResponseWriter, r *http.Request) {
	genre := r.URL.Query().Get("genre")
	query := r.URL.Query().Get("q")
	sortBy := r.URL.Query().Get("sort")
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	activeModelID, _ := s.deps.StreamEngine.ActiveModelID()

	list, err := s.deps.MixtapeSvc.ListPublished(r.Context(), mixtape.ListFilter{
		Genre:         genre,
		Query:         query,
		Sort:          sortBy,
		ActiveModelID: activeModelID,
		Limit:         limit,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list mixtapes")
		return
	}
	if list == nil {
		list = []mixtape.Mixtape{}
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleGetMixtape(w http.ResponseWriter, r *http.Request) {
	m, err := s.deps.MixtapeSvc.GetMixtape(r.Context(), r.PathValue("id"))
	if err != nil {
		if errors.Is(err, mixtape.ErrNotFound) {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to load mixtape")
		return
	}
	writeJSON(w, http.StatusOK, m)
}

func (s *Server) handleCreateMixtape(w http.ResponseWriter, r *http.Request) {
	id, ok := auth.IdentityFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if id.Role != "artist" && id.Role != "admin" {
		writeError(w, http.StatusForbidden, "artist account required")
		return
	}

	var req struct {
		Title          string   `json:"title"`
		Description    string   `json:"description"`
		Genre          string   `json:"genre"`
		Tags           []string `json:"tags"`
		AllowDownloads bool     `json:"allow_downloads"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json body")
		return
	}

	created, err := s.deps.MixtapeSvc.CreateMixtape(r.Context(), mixtape.CreateMixtapeInput{
		CreatorID:      id.UserID,
		Title:          req.Title,
		Description:    req.Description,
		Genre:          req.Genre,
		Tags:           req.Tags,
		AllowDownloads: req.AllowDownloads,
	})
	if err != nil {
		if errors.Is(err, mixtape.ErrValidation) {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to create mixtape")
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) handlePublishMixtape(w http.ResponseWriter, r *http.Request) {
	id, ok := auth.IdentityFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	err := s.deps.MixtapeSvc.PublishMixtape(r.Context(), r.PathValue("id"), id.UserID)
	if err != nil {
		switch {
		case errors.Is(err, mixtape.ErrNotFound):
			writeError(w, http.StatusNotFound, err.Error())
		case errors.Is(err, mixtape.ErrForbidden):
			writeError(w, http.StatusForbidden, err.Error())
		default:
			writeError(w, http.StatusInternalServerError, "failed to publish mixtape")
		}
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "published"})
}

// handleUploadTrack streams multipart fields directly so large audio files are never buffered in RAM.
func (s *Server) handleUploadTrack(w http.ResponseWriter, r *http.Request) {
	id, ok := auth.IdentityFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	mr, err := r.MultipartReader()
	if err != nil {
		writeError(w, http.StatusBadRequest, "expected multipart/form-data")
		return
	}

	in := mixtape.UploadTrackInput{
		CreatorID:     id.UserID,
		MixtapeID:     r.PathValue("id"),
		AllowDownload: true,
	}

	for {
		part, err := mr.NextPart()
		if errors.Is(err, io.EOF) {
			writeError(w, http.StatusBadRequest, "missing audio file part")
			return
		}
		if err != nil {
			writeError(w, http.StatusBadRequest, "malformed multipart body")
			return
		}

		if part.FormName() == "audio" {
			in.Body = part
			track, uploadErr := s.deps.MixtapeSvc.UploadTrack(r.Context(), in)
			_ = part.Close()
			if uploadErr != nil {
				writeUploadError(w, uploadErr)
				return
			}
			writeJSON(w, http.StatusCreated, track)
			return
		}

		val, _ := io.ReadAll(io.LimitReader(part, 64<<10))
		_ = part.Close()
		switch part.FormName() {
		case "title":
			in.Title = string(val)
		case "track_number":
			in.TrackNumber, _ = strconv.Atoi(string(val))
		case "featured_artists":
			in.FeaturedArtists = string(val)
		case "lyrics":
			in.Lyrics = string(val)
		case "explicit":
			in.Explicit = string(val) == "true"
		case "allow_download":
			in.AllowDownload = string(val) != "false"
		}
	}
}

func writeUploadError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, mixtape.ErrValidation), errors.Is(err, mixtape.ErrUnsupportedMedia):
		writeError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, mixtape.ErrFileTooLarge):
		writeError(w, http.StatusRequestEntityTooLarge, err.Error())
	case errors.Is(err, mixtape.ErrForbidden):
		writeError(w, http.StatusForbidden, err.Error())
	case errors.Is(err, mixtape.ErrNotFound):
		writeError(w, http.StatusNotFound, err.Error())
	default:
		writeError(w, http.StatusInternalServerError, "track upload failed")
	}
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
