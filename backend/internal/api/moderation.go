package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/muse/backend/internal/auth"
)

type Report struct {
	ID         string    `json:"id"`
	ReporterID string    `json:"reporter_id"`
	TargetType string    `json:"target_type"`
	TargetID   string    `json:"target_id"`
	Reason     string    `json:"reason"`
	Status     string    `json:"status"`
	CreatedAt  time.Time `json:"created_at"`
}

func (s *Server) handleCreateReport(w http.ResponseWriter, r *http.Request) {
	id, ok := auth.IdentityFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	var req struct {
		TargetType string `json:"target_type"`
		TargetID   string `json:"target_id"`
		Reason     string `json:"reason"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json body")
		return
	}

	reason := strings.TrimSpace(req.Reason)
	if !validReportTarget(req.TargetType) || req.TargetID == "" || len(reason) < 5 {
		writeError(w, http.StatusBadRequest, "target_type, target_id, and reason (>= 5 chars) required")
		return
	}

	report, err := s.deps.Telemetry.CreateReport(r.Context(), Report{
		ReporterID: id.UserID,
		TargetType: req.TargetType,
		TargetID:   req.TargetID,
		Reason:     reason,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to submit report")
		return
	}
	writeJSON(w, http.StatusCreated, report)
}

func (s *Server) handleListReports(w http.ResponseWriter, r *http.Request) {
	if !isAdmin(r) {
		writeError(w, http.StatusForbidden, "admin role required")
		return
	}

	reports, err := s.deps.Telemetry.ListOpenReports(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list reports")
		return
	}
	if reports == nil {
		reports = []Report{}
	}
	writeJSON(w, http.StatusOK, reports)
}

func (s *Server) handleResolveReport(w http.ResponseWriter, r *http.Request) {
	if !isAdmin(r) {
		writeError(w, http.StatusForbidden, "admin role required")
		return
	}

	var req struct {
		Status string `json:"status"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json body")
		return
	}
	if req.Status != "resolved" && req.Status != "dismissed" {
		writeError(w, http.StatusBadRequest, "status must be resolved or dismissed")
		return
	}

	if err := s.deps.Telemetry.UpdateReportStatus(r.Context(), r.PathValue("id"), req.Status); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to update report")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": req.Status})
}

func (s *Server) handleAdminUnpublishMixtape(w http.ResponseWriter, r *http.Request) {
	if !isAdmin(r) {
		writeError(w, http.StatusForbidden, "admin role required")
		return
	}
	if err := s.deps.Telemetry.UnpublishMixtape(r.Context(), r.PathValue("id")); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to unpublish mixtape")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "unpublished"})
}

func (s *Server) handleAdminSuspendUser(w http.ResponseWriter, r *http.Request) {
	if !isAdmin(r) {
		writeError(w, http.StatusForbidden, "admin role required")
		return
	}
	if err := s.deps.Telemetry.SuspendUser(r.Context(), r.PathValue("id")); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to suspend user")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "suspended"})
}

func isAdmin(r *http.Request) bool {
	id, ok := auth.IdentityFromContext(r.Context())
	return ok && id.Role == "admin"
}

func validReportTarget(t string) bool {
	return t == "track" || t == "mixtape" || t == "user"
}
