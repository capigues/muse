package api

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"

	"github.com/muse/backend/internal/mixtape"
)

func (s *Server) handleStreamTrack(w http.ResponseWriter, r *http.Request) {
	track, err := s.deps.Telemetry.GetTrack(r.Context(), r.PathValue("id"))
	if err != nil {
		if errors.Is(err, mixtape.ErrNotFound) {
			writeError(w, http.StatusNotFound, "track not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to load track")
		return
	}
	if track.Status != "ready" || track.StreamKey == "" {
		writeError(w, http.StatusConflict, "track is not ready for playback")
		return
	}

	rc, modTime, err := s.deps.Media.Open(r.Context(), track.StreamKey)
	if err != nil {
		writeError(w, http.StatusNotFound, "audio file unavailable")
		return
	}
	defer func() { _ = rc.Close() }()

	w.Header().Set("Content-Type", "audio/mpeg")
	w.Header().Set("Accept-Ranges", "bytes")
	http.ServeContent(w, r, track.ID+".mp3", modTime, rc)
}

func (s *Server) handleDownloadTrack(w http.ResponseWriter, r *http.Request) {
	track, err := s.deps.Telemetry.GetTrack(r.Context(), r.PathValue("id"))
	if err != nil {
		if errors.Is(err, mixtape.ErrNotFound) {
			writeError(w, http.StatusNotFound, "track not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to load track")
		return
	}
	if track.Status != "ready" || track.StreamKey == "" {
		writeError(w, http.StatusConflict, "track is not ready")
		return
	}

	m, err := s.deps.MixtapeSvc.GetMixtape(r.Context(), track.MixtapeID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load mixtape")
		return
	}
	if !m.AllowDownloads || !track.AllowDownload {
		writeError(w, http.StatusForbidden, "downloads disabled for this track")
		return
	}

	rc, modTime, err := s.deps.Media.Open(r.Context(), track.StreamKey)
	if err != nil {
		writeError(w, http.StatusNotFound, "audio file unavailable")
		return
	}
	defer func() { _ = rc.Close() }()

	userID := s.optionalUserID(r)
	_ = s.deps.Telemetry.RecordDownload(r.Context(), "track", track.ID, userID, hashClientIP(r))

	safeName := strings.ReplaceAll(track.Title, `"`, "")
	w.Header().Set("Content-Type", "audio/mpeg")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s.mp3"`, safeName))
	http.ServeContent(w, r, safeName+".mp3", modTime, rc)
}

func (s *Server) optionalUserID(r *http.Request) string {
	raw := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	if raw == "" || raw == r.Header.Get("Authorization") || s.deps.Tokens == nil {
		return ""
	}
	claims, err := s.deps.Tokens.Parse(raw)
	if err != nil {
		return ""
	}
	return claims.UserID
}

func hashClientIP(r *http.Request) string {
	ip := strings.TrimSpace(strings.Split(r.Header.Get("X-Forwarded-For"), ",")[0])
	if ip == "" {
		host, _, err := net.SplitHostPort(r.RemoteAddr)
		if err == nil {
			ip = host
		} else {
			ip = r.RemoteAddr
		}
	}
	sum := sha256.Sum256([]byte(ip))
	return hex.EncodeToString(sum[:16])
}
