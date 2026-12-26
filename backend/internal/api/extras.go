package api

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/muse/backend/internal/auth"
	"github.com/muse/backend/internal/mixtape"
)

func (s *Server) handleListTracks(w http.ResponseWriter, r *http.Request) {
	tracks, err := s.deps.Telemetry.ListTracksByMixtape(r.Context(), r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list tracks")
		return
	}
	if tracks == nil {
		tracks = []mixtape.Track{}
	}
	writeJSON(w, http.StatusOK, tracks)
}

func (s *Server) handleUploadCover(w http.ResponseWriter, r *http.Request) {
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

	for {
		part, err := mr.NextPart()
		if errors.Is(err, io.EOF) {
			writeError(w, http.StatusBadRequest, "missing cover file part")
			return
		}
		if err != nil {
			writeError(w, http.StatusBadRequest, "malformed multipart body")
			return
		}
		if part.FormName() != "cover" {
			_ = part.Close()
			continue
		}

		coverKey, uploadErr := s.deps.MixtapeSvc.UploadCover(r.Context(), r.PathValue("id"), id.UserID, part)
		_ = part.Close()
		if uploadErr != nil {
			writeUploadError(w, uploadErr)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"cover_key": coverKey})
		return
	}
}

func (s *Server) handleGetCover(w http.ResponseWriter, r *http.Request) {
	m, err := s.deps.MixtapeSvc.GetMixtape(r.Context(), r.PathValue("id"))
	if err != nil {
		if errors.Is(err, mixtape.ErrNotFound) {
			writeError(w, http.StatusNotFound, "mixtape not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to load mixtape")
		return
	}
	if m.CoverKey == "" {
		writeError(w, http.StatusNotFound, "cover not uploaded")
		return
	}

	rc, modTime, err := s.deps.Media.Open(r.Context(), m.CoverKey)
	if err != nil {
		writeError(w, http.StatusNotFound, "cover file unavailable")
		return
	}
	defer func() { _ = rc.Close() }()

	w.Header().Set("Cache-Control", "public, max-age=86400")
	http.ServeContent(w, r, filepath.Base(m.CoverKey), modTime, rc)
}

// handleDownloadMixtapeZip streams a ZIP archive on the fly to avoid storing duplicate ZIP files.
func (s *Server) handleDownloadMixtapeZip(w http.ResponseWriter, r *http.Request) {
	mixtapeID := r.PathValue("id")
	m, err := s.deps.MixtapeSvc.GetMixtape(r.Context(), mixtapeID)
	if err != nil {
		if errors.Is(err, mixtape.ErrNotFound) {
			writeError(w, http.StatusNotFound, "mixtape not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to load mixtape")
		return
	}
	if !m.AllowDownloads {
		writeError(w, http.StatusForbidden, "downloads disabled for this mixtape")
		return
	}

	tracks, err := s.deps.Telemetry.ListTracksByMixtape(r.Context(), mixtapeID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list tracks")
		return
	}

	var downloadable []mixtape.Track
	for _, t := range tracks {
		if t.Status == "ready" && t.AllowDownload && t.StreamKey != "" {
			downloadable = append(downloadable, t)
		}
	}
	if len(downloadable) == 0 {
		writeError(w, http.StatusConflict, "no downloadable tracks ready")
		return
	}

	_ = s.deps.Telemetry.RecordDownload(r.Context(), "mixtape", mixtapeID, s.optionalUserID(r), hashClientIP(r))

	safeTitle := strings.ReplaceAll(m.Title, `"`, "")
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s.zip"`, safeTitle))

	zw := zip.NewWriter(w)
	defer func() { _ = zw.Close() }()

	for _, t := range downloadable {
		rc, _, err := s.deps.Media.Open(r.Context(), t.StreamKey)
		if err != nil {
			continue
		}
		entryName := fmt.Sprintf("%02d - %s.mp3", t.TrackNumber, strings.ReplaceAll(t.Title, "/", "-"))
		// Use Store (no deflate) since MP3 is already compressed—saves CPU on the VPS.
		fh := &zip.FileHeader{Name: entryName, Method: zip.Store}
		ew, err := zw.CreateHeader(fh)
		if err == nil {
			_, _ = io.Copy(ew, rc)
		}
		_ = rc.Close()
	}
}

type likeRequest struct {
	TargetType string `json:"target_type"`
	TargetID   string `json:"target_id"`
}

func (s *Server) handleAddLike(w http.ResponseWriter, r *http.Request) {
	id, ok := auth.IdentityFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	var req likeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json body")
		return
	}
	if !validLikeTarget(req.TargetType) || req.TargetID == "" {
		writeError(w, http.StatusBadRequest, "target_type (track|mixtape) and target_id required")
		return
	}

	if err := s.deps.Telemetry.AddLike(r.Context(), id.UserID, req.TargetType, req.TargetID); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to save like")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleRemoveLike(w http.ResponseWriter, r *http.Request) {
	id, ok := auth.IdentityFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	var req likeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json body")
		return
	}
	if !validLikeTarget(req.TargetType) || req.TargetID == "" {
		writeError(w, http.StatusBadRequest, "target_type (track|mixtape) and target_id required")
		return
	}

	if err := s.deps.Telemetry.RemoveLike(r.Context(), id.UserID, req.TargetType, req.TargetID); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to remove like")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleListFavorites(w http.ResponseWriter, r *http.Request) {
	id, ok := auth.IdentityFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	mixtapes, err := s.deps.Telemetry.ListFavoriteMixtapes(r.Context(), id.UserID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load favorite mixtapes")
		return
	}
	trackIDs, err := s.deps.Telemetry.ListFavoriteTrackIDs(r.Context(), id.UserID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load favorite tracks")
		return
	}
	if mixtapes == nil {
		mixtapes = []mixtape.Mixtape{}
	}
	if trackIDs == nil {
		trackIDs = []string{}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"mixtapes":  mixtapes,
		"track_ids": trackIDs,
	})
}

func validLikeTarget(t string) bool {
	return t == "track" || t == "mixtape"
}
