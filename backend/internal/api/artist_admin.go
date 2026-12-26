package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/muse/backend/internal/auth"
	"github.com/muse/backend/internal/mixtape"
	"github.com/muse/backend/internal/streamcount"
)

type ArtistProfile struct {
	ID            string            `json:"id"`
	Username      string            `json:"username"`
	DisplayName   string            `json:"display_name"`
	Bio           string            `json:"bio"`
	TotalStreams  int64             `json:"total_streams"`
	MixtapeCount  int               `json:"mixtape_count"`
	Mixtapes      []mixtape.Mixtape `json:"mixtapes"`
	PopularTracks []PopularTrack    `json:"popular_tracks"`
}

type PopularTrack struct {
	ID           string `json:"id"`
	MixtapeID    string `json:"mixtape_id"`
	MixtapeTitle string `json:"mixtape_title"`
	Title        string `json:"title"`
	DurationMS   int    `json:"duration_ms"`
	Streams      int64  `json:"streams"`
}

type AdminModelComparison struct {
	ID           string           `json:"id"`
	Name         string           `json:"name"`
	Version      string           `json:"version"`
	Mode         streamcount.Mode `json:"mode"`
	Config       json.RawMessage  `json:"config"`
	TotalStreams int64            `json:"total_streams"`
	DeltaPct     float64          `json:"delta_pct"`
}

type TopMixtapeStat struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Artist    string `json:"artist"`
	Streams   int64  `json:"streams"`
	Downloads int64  `json:"downloads"`
}

type AdminOverview struct {
	WindowDays     int                    `json:"window_days"`
	ActiveModelID  string                 `json:"active_model_id"`
	TotalStreams   int64                  `json:"total_streams"`
	TotalDownloads int64                  `json:"total_downloads"`
	TotalMixtapes  int64                  `json:"total_mixtapes"`
	ListenersCount int64                  `json:"listeners_count"`
	ArtistsCount   int64                  `json:"artists_count"`
	Models         []AdminModelComparison `json:"models"`
	TopMixtapes    []TopMixtapeStat       `json:"top_mixtapes"`
}

func (s *Server) handleGetArtistProfile(w http.ResponseWriter, r *http.Request) {
	activeModelID, _ := s.deps.StreamEngine.ActiveModelID()
	profile, err := s.deps.Telemetry.GetArtistProfile(r.Context(), r.PathValue("username"), activeModelID)
	if err != nil {
		if errors.Is(err, mixtape.ErrNotFound) || errors.Is(err, auth.ErrNotFound) {
			writeError(w, http.StatusNotFound, "artist not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to load artist profile")
		return
	}
	writeJSON(w, http.StatusOK, profile)
}

func (s *Server) handleStudioMixtapes(w http.ResponseWriter, r *http.Request) {
	id, ok := auth.IdentityFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if id.Role != "artist" && id.Role != "admin" {
		writeError(w, http.StatusForbidden, "artist account required")
		return
	}

	list, err := s.deps.Telemetry.ListMixtapesByCreator(r.Context(), id.UserID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load studio releases")
		return
	}
	if list == nil {
		list = []mixtape.Mixtape{}
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleUpdateProfile(w http.ResponseWriter, r *http.Request) {
	id, ok := auth.IdentityFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	var req struct {
		DisplayName string `json:"display_name"`
		Bio         string `json:"bio"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json body")
		return
	}
	name := strings.TrimSpace(req.DisplayName)
	if name == "" || len(name) > 60 {
		writeError(w, http.StatusBadRequest, "display_name must be 1-60 characters")
		return
	}

	updated, err := s.deps.Telemetry.UpdateUserProfile(r.Context(), id.UserID, name, strings.TrimSpace(req.Bio))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to update profile")
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleAdminOverview(w http.ResponseWriter, r *http.Request) {
	if !isAdmin(r) {
		writeError(w, http.StatusForbidden, "admin role required")
		return
	}

	activeModelID, err := s.deps.StreamEngine.ActiveModelID()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "no active stream model")
		return
	}

	days := parseRangeDays(r.URL.Query().Get("range"))
	overview, err := s.deps.Telemetry.GetAdminOverview(r.Context(), activeModelID, days)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load admin overview")
		return
	}
	writeJSON(w, http.StatusOK, overview)
}

func (s *Server) handleCreateShadowModel(w http.ResponseWriter, r *http.Request) {
	if !isAdmin(r) {
		writeError(w, http.StatusForbidden, "admin role required")
		return
	}

	var req struct {
		Name            string `json:"name"`
		Version         string `json:"version"`
		MinPlayedMS     int    `json:"min_played_ms"`
		CooldownSeconds int    `json:"cooldown_seconds"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json body")
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	req.Version = strings.TrimSpace(req.Version)
	if req.Name == "" || req.Version == "" || req.MinPlayedMS < 1000 || req.CooldownSeconds < 0 {
		writeError(w, http.StatusBadRequest, "name, version, min_played_ms >= 1000, cooldown_seconds >= 0 required")
		return
	}

	cfgBytes, _ := json.Marshal(streamcount.ThresholdConfig{
		MinPlayedMS:     req.MinPlayedMS,
		CooldownSeconds: req.CooldownSeconds,
	})
	spec, err := s.deps.Telemetry.CreateStreamModel(r.Context(), streamcount.ModelSpec{
		Name:    req.Name,
		Version: req.Version,
		Mode:    streamcount.ModeShadow,
		Config:  cfgBytes,
	})
	if err != nil {
		writeError(w, http.StatusConflict, "could not create stream model (duplicate name/version?)")
		return
	}

	eval, err := streamcount.NewThresholdEvaluator(spec.Config)
	if err == nil {
		_ = s.deps.StreamEngine.Register(spec, eval)
	}
	writeJSON(w, http.StatusCreated, spec)
}

func (s *Server) handleReplayStreamModel(w http.ResponseWriter, r *http.Request) {
	if !isAdmin(r) {
		writeError(w, http.StatusForbidden, "admin role required")
		return
	}

	modelID := r.PathValue("id")
	spec, err := s.deps.Telemetry.GetStreamModel(r.Context(), modelID)
	if err != nil {
		if errors.Is(err, mixtape.ErrNotFound) {
			writeError(w, http.StatusNotFound, "stream model not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to load stream model")
		return
	}

	eval, err := streamcount.NewThresholdEvaluator(spec.Config)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "invalid model config")
		return
	}

	events, err := s.deps.Telemetry.ListPlaybackEvents(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load playback events")
		return
	}

	var counted int
	for _, ev := range events {
		ok, err := eval.Evaluate(r.Context(), ev)
		if err != nil || !ok {
			continue
		}
		inserted, err := s.deps.Telemetry.RecordAttribution(r.Context(), streamcount.Attribution{
			ModelID:   spec.ID,
			TrackID:   ev.TrackID,
			SessionID: ev.SessionID,
			UserID:    ev.UserID,
			IPHash:    ev.IPHash,
			CountedAt: ev.OccurredAt,
		})
		if err == nil && inserted {
			counted++
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"model_id":         spec.ID,
		"events_processed": len(events),
		"streams_counted":  counted,
	})
}
