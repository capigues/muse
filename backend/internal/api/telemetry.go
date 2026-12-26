package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/muse/backend/internal/auth"
	"github.com/muse/backend/internal/mixtape"
	"github.com/muse/backend/internal/streamcount"
)

func (s *Server) handlePlaybackTelemetry(w http.ResponseWriter, r *http.Request) {
	var req struct {
		SessionID     string                `json:"session_id"`
		TrackID       string                `json:"track_id"`
		EventType     streamcount.EventType `json:"event_type"`
		PositionMS    int                   `json:"position_ms"`
		PlayedDeltaMS int                   `json:"played_delta_ms"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json body")
		return
	}
	if req.SessionID == "" || req.TrackID == "" || !validEventType(req.EventType) {
		writeError(w, http.StatusBadRequest, "session_id, track_id, and valid event_type required")
		return
	}
	if req.PositionMS < 0 || req.PlayedDeltaMS < 0 || req.PlayedDeltaMS > 120_000 {
		writeError(w, http.StatusBadRequest, "invalid playback timing")
		return
	}

	ev := streamcount.PlaybackEvent{
		SessionID:     req.SessionID,
		TrackID:       req.TrackID,
		UserID:        s.optionalUserID(r),
		IPHash:        hashClientIP(r),
		EventType:     req.EventType,
		PositionMS:    req.PositionMS,
		PlayedDeltaMS: req.PlayedDeltaMS,
		OccurredAt:    time.Now().UTC(),
	}

	if err := s.deps.Telemetry.InsertPlaybackEvent(r.Context(), ev); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to record playback event")
		return
	}
	if err := s.deps.StreamEngine.Process(r.Context(), ev); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to evaluate stream event")
		return
	}

	w.WriteHeader(http.StatusAccepted)
}

func (s *Server) handleMixtapeAnalytics(w http.ResponseWriter, r *http.Request) {
	id, ok := auth.IdentityFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	mixtapeID := r.PathValue("id")
	m, err := s.deps.MixtapeSvc.GetMixtape(r.Context(), mixtapeID)
	if err != nil {
		if errors.Is(err, mixtape.ErrNotFound) {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to load mixtape")
		return
	}
	if m.CreatorID != id.UserID && id.Role != "admin" {
		writeError(w, http.StatusForbidden, "forbidden")
		return
	}

	modelID := r.URL.Query().Get("model_id")
	if modelID == "" {
		activeID, err := s.deps.StreamEngine.ActiveModelID()
		if err != nil {
			writeError(w, http.StatusInternalServerError, "no active stream model")
			return
		}
		modelID = activeID
	}

	windowDays := parseRangeDays(r.URL.Query().Get("range"))
	stats, err := s.deps.Telemetry.GetMixtapeAnalytics(r.Context(), mixtapeID, modelID, windowDays)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load analytics")
		return
	}
	writeJSON(w, http.StatusOK, stats)
}

func (s *Server) handleListStreamModels(w http.ResponseWriter, r *http.Request) {
	id, ok := auth.IdentityFromContext(r.Context())
	if !ok || id.Role != "admin" {
		writeError(w, http.StatusForbidden, "admin role required")
		return
	}

	models, err := s.deps.Telemetry.ListStreamModels(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list stream models")
		return
	}
	writeJSON(w, http.StatusOK, models)
}

func (s *Server) handlePromoteStreamModel(w http.ResponseWriter, r *http.Request) {
	id, ok := auth.IdentityFromContext(r.Context())
	if !ok || id.Role != "admin" {
		writeError(w, http.StatusForbidden, "admin role required")
		return
	}

	modelID := r.PathValue("id")
	if err := s.deps.Telemetry.PromoteStreamModel(r.Context(), modelID); err != nil {
		if errors.Is(err, mixtape.ErrNotFound) {
			writeError(w, http.StatusNotFound, "stream model not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to promote stream model")
		return
	}
	if err := s.deps.StreamEngine.Promote(modelID); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to activate model in memory")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"active_model_id": modelID})
}

func validEventType(t streamcount.EventType) bool {
	return t == streamcount.EventStart || t == streamcount.EventHeartbeat || t == streamcount.EventEnd
}

func parseRangeDays(raw string) int {
	switch raw {
	case "7d":
		return 7
	case "30d":
		return 30
	default:
		return 0
	}
}
