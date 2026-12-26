package api

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/muse/backend/internal/auth"
	"github.com/muse/backend/internal/mixtape"
	"github.com/muse/backend/internal/streamcount"
)

type bytesRSC struct{ *bytes.Reader }

func (bytesRSC) Close() error { return nil }

type stubMedia struct {
	files map[string][]byte
}

func (m *stubMedia) Put(_ context.Context, key, _ string, r io.Reader) (int64, error) {
	b, _ := io.ReadAll(r)
	m.files[key] = b
	return int64(len(b)), nil
}

func (m *stubMedia) Open(_ context.Context, key string) (io.ReadSeekCloser, time.Time, error) {
	b, ok := m.files[key]
	if !ok {
		return nil, time.Time{}, os.ErrNotExist
	}
	return bytesRSC{bytes.NewReader(b)}, time.Unix(1_700_000_000, 0), nil
}

type stubStore struct {
	mu        sync.Mutex
	mixtapes  map[string]mixtape.Mixtape
	tracks    map[string]mixtape.Track
	downloads int
	events    []streamcount.PlaybackEvent
	models    []streamcount.ModelSpec
	counts    map[string]int64
	likes     map[string]bool
	reports   []Report
}

func (s *stubStore) CreateMixtape(_ context.Context, m mixtape.Mixtape) (mixtape.Mixtape, error) {
	s.mixtapes[m.ID] = m
	return m, nil
}
func (s *stubStore) GetMixtape(_ context.Context, id string) (mixtape.Mixtape, error) {
	m, ok := s.mixtapes[id]
	if !ok {
		return mixtape.Mixtape{}, mixtape.ErrNotFound
	}
	return m, nil
}
func (s *stubStore) ListPublished(_ context.Context, _ mixtape.ListFilter) ([]mixtape.Mixtape, error) {
	return nil, nil
}
func (s *stubStore) UpdateMixtapeStatus(_ context.Context, _, _ string) error { return nil }
func (s *stubStore) UpdateMixtapeCover(_ context.Context, id, coverKey string) error {
	m := s.mixtapes[id]
	m.CoverKey = coverKey
	s.mixtapes[id] = m
	return nil
}
func (s *stubStore) ListTracksByMixtape(_ context.Context, mixtapeID string) ([]mixtape.Track, error) {
	var list []mixtape.Track
	for _, t := range s.tracks {
		if t.MixtapeID == mixtapeID {
			list = append(list, t)
		}
	}
	return list, nil
}
func (s *stubStore) AddLike(_ context.Context, userID, targetType, targetID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.likes == nil {
		s.likes = make(map[string]bool)
	}
	s.likes[userID+":"+targetType+":"+targetID] = true
	return nil
}
func (s *stubStore) RemoveLike(_ context.Context, userID, targetType, targetID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.likes, userID+":"+targetType+":"+targetID)
	return nil
}
func (s *stubStore) ListFavoriteMixtapes(_ context.Context, userID string) ([]mixtape.Mixtape, error) {
	var list []mixtape.Mixtape
	for id, m := range s.mixtapes {
		if s.likes[userID+":mixtape:"+id] {
			list = append(list, m)
		}
	}
	return list, nil
}
func (s *stubStore) ListFavoriteTrackIDs(_ context.Context, userID string) ([]string, error) {
	var ids []string
	for id := range s.tracks {
		if s.likes[userID+":track:"+id] {
			ids = append(ids, id)
		}
	}
	return ids, nil
}
func (s *stubStore) CreateReport(_ context.Context, r Report) (Report, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r.ID = "rep-1"
	r.Status = "open"
	s.reports = append(s.reports, r)
	return r, nil
}
func (s *stubStore) ListOpenReports(_ context.Context) ([]Report, error) { return s.reports, nil }
func (s *stubStore) UpdateReportStatus(_ context.Context, _, _ string) error {
	return nil
}
func (s *stubStore) UnpublishMixtape(_ context.Context, _ string) error { return nil }
func (s *stubStore) SuspendUser(_ context.Context, _ string) error      { return nil }
func (s *stubStore) GetArtistProfile(_ context.Context, username, _ string) (ArtistProfile, error) {
	if username != "dj_muse" {
		return ArtistProfile{}, auth.ErrNotFound
	}
	return ArtistProfile{ID: "creator-1", Username: "dj_muse", DisplayName: "DJ Muse", MixtapeCount: 1}, nil
}
func (s *stubStore) ListMixtapesByCreator(_ context.Context, creatorID string) ([]mixtape.Mixtape, error) {
	var list []mixtape.Mixtape
	for _, m := range s.mixtapes {
		if m.CreatorID == creatorID {
			list = append(list, m)
		}
	}
	return list, nil
}
func (s *stubStore) UpdateUserProfile(_ context.Context, userID, displayName, _ string) (auth.User, error) {
	return auth.User{ID: userID, DisplayName: displayName, Role: "artist"}, nil
}
func (s *stubStore) CreateStreamModel(_ context.Context, spec streamcount.ModelSpec) (streamcount.ModelSpec, error) {
	spec.ID = "m-shadow-new"
	s.models = append(s.models, spec)
	return spec, nil
}
func (s *stubStore) GetStreamModel(_ context.Context, id string) (streamcount.ModelSpec, error) {
	for _, m := range s.models {
		if m.ID == id {
			return m, nil
		}
	}
	return streamcount.ModelSpec{}, mixtape.ErrNotFound
}
func (s *stubStore) ListPlaybackEvents(_ context.Context) ([]streamcount.PlaybackEvent, error) {
	return s.events, nil
}
func (s *stubStore) GetAdminOverview(_ context.Context, activeModelID string, windowDays int) (AdminOverview, error) {
	return AdminOverview{WindowDays: windowDays, ActiveModelID: activeModelID, TotalMixtapes: 2}, nil
}
func (s *stubStore) CreateTrack(_ context.Context, t mixtape.Track) (mixtape.Track, error) {
	return t, nil
}
func (s *stubStore) MarkTrackProcessing(_ context.Context, _, _ string) error { return nil }
func (s *stubStore) MarkTrackFailed(_ context.Context, _, _ string) error     { return nil }

func (s *stubStore) GetTrack(_ context.Context, id string) (mixtape.Track, error) {
	t, ok := s.tracks[id]
	if !ok {
		return mixtape.Track{}, mixtape.ErrNotFound
	}
	return t, nil
}

func (s *stubStore) RecordDownload(_ context.Context, _, _, _, _ string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.downloads++
	return nil
}

func (s *stubStore) InsertPlaybackEvent(_ context.Context, ev streamcount.PlaybackEvent) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.events = append(s.events, ev)
	return nil
}

func (s *stubStore) RecordAttribution(_ context.Context, attr streamcount.Attribution) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.counts[attr.ModelID]++
	return true, nil
}

func (s *stubStore) ListStreamModels(_ context.Context) ([]streamcount.ModelSpec, error) {
	return s.models, nil
}

func (s *stubStore) PromoteStreamModel(_ context.Context, modelID string) error {
	for _, m := range s.models {
		if m.ID == modelID {
			return nil
		}
	}
	return mixtape.ErrNotFound
}

func (s *stubStore) GetMixtapeAnalytics(_ context.Context, mixtapeID, modelID string, days int) (streamcount.MixtapeAnalytics, error) {
	return streamcount.MixtapeAnalytics{
		MixtapeID:    mixtapeID,
		ModelID:      modelID,
		WindowDays:   days,
		TotalStreams: s.counts[modelID],
	}, nil
}

type noopQueue struct{}

func (noopQueue) EnqueueTranscode(_ context.Context, _, _ string) error { return nil }

func setupTestRouter(t *testing.T) (http.Handler, *stubStore, *auth.TokenManager) {
	t.Helper()
	store := &stubStore{
		mixtapes: map[string]mixtape.Mixtape{
			"mix-1": {ID: "mix-1", CreatorID: "creator-1", Title: "Tape 1", AllowDownloads: true},
			"mix-2": {ID: "mix-2", CreatorID: "creator-1", Title: "Locked Tape", AllowDownloads: false},
		},
		tracks: map[string]mixtape.Track{
			"trk-ready":   {ID: "trk-ready", MixtapeID: "mix-1", Title: "Track 1", Status: "ready", AllowDownload: true, StreamKey: "streams/trk-ready.mp3"},
			"trk-pending": {ID: "trk-pending", MixtapeID: "mix-1", Title: "Pending", Status: "processing"},
			"trk-nodl":    {ID: "trk-nodl", MixtapeID: "mix-2", Title: "NoDL", Status: "ready", AllowDownload: true, StreamKey: "streams/trk-ready.mp3"},
		},
		models: []streamcount.ModelSpec{
			{ID: "m-v1", Name: "threshold_dedup", Version: "v1", Mode: streamcount.ModeActive},
			{ID: "m-v2", Name: "threshold_dedup", Version: "v2", Mode: streamcount.ModeShadow},
		},
		counts: make(map[string]int64),
	}
	media := &stubMedia{files: map[string][]byte{"streams/trk-ready.mp3": []byte("0123456789ABCDEF")}}
	tokens := auth.NewTokenManager("test-secret", time.Hour)

	engine := streamcount.NewEngine(store)
	v1, _ := streamcount.NewThresholdEvaluator(json.RawMessage(`{"min_played_ms":30000,"cooldown_seconds":1800}`))
	v2, _ := streamcount.NewThresholdEvaluator(json.RawMessage(`{"min_played_ms":10000,"cooldown_seconds":1800}`))
	_ = engine.Register(store.models[0], v1)
	_ = engine.Register(store.models[1], v2)

	router := NewRouter(Deps{
		Tokens:       tokens,
		MixtapeSvc:   mixtape.NewService(store, media, noopQueue{}),
		Media:        media,
		Telemetry:    store,
		StreamEngine: engine,
	})
	return router, store, tokens
}

func TestStreamAndDownloadEndpoints(t *testing.T) {
	router, store, _ := setupTestRouter(t)

	tests := []struct {
		name       string
		path       string
		rangeHdr   string
		wantStatus int
		wantBody   string
	}{
		{name: "root healthcheck", path: "/health", wantStatus: http.StatusOK},
		{name: "api healthcheck", path: "/api/health", wantStatus: http.StatusOK},
		{name: "full stream", path: "/api/tracks/trk-ready/stream", wantStatus: http.StatusOK, wantBody: "0123456789ABCDEF"},
		{name: "range request seek", path: "/api/tracks/trk-ready/stream", rangeHdr: "bytes=0-3", wantStatus: http.StatusPartialContent, wantBody: "0123"},
		{name: "not ready track", path: "/api/tracks/trk-pending/stream", wantStatus: http.StatusConflict},
		{name: "missing track", path: "/api/tracks/missing/stream", wantStatus: http.StatusNotFound},
		{name: "allowed download", path: "/api/tracks/trk-ready/download", wantStatus: http.StatusOK, wantBody: "0123456789ABCDEF"},
		{name: "disabled download", path: "/api/tracks/trk-nodl/download", wantStatus: http.StatusForbidden},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tc.path, nil)
			if tc.rangeHdr != "" {
				req.Header.Set("Range", tc.rangeHdr)
			}
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)

			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d (body=%s)", rec.Code, tc.wantStatus, rec.Body.String())
			}
			if tc.wantBody != "" && rec.Body.String() != tc.wantBody {
				t.Errorf("body = %q, want %q", rec.Body.String(), tc.wantBody)
			}
		})
	}

	if store.downloads != 1 {
		t.Errorf("downloads recorded = %d, want 1", store.downloads)
	}
}

func TestTelemetryAnalyticsAndPromote(t *testing.T) {
	router, store, tokens := setupTestRouter(t)
	creatorTok, _ := tokens.Issue("creator-1", "user", time.Now())
	otherTok, _ := tokens.Issue("other-1", "user", time.Now())
	adminTok, _ := tokens.Issue("admin-1", "admin", time.Now())

	// 15s heartbeat triggers shadow (10s) but not active (30s).
	body := `{"session_id":"s1","track_id":"trk-ready","event_type":"heartbeat","position_ms":15000,"played_delta_ms":15000}`
	req := httptest.NewRequest(http.MethodPost, "/api/telemetry/playback", bytes.NewBufferString(body))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("telemetry status = %d, want 202", rec.Code)
	}
	if store.counts["m-v1"] != 0 || store.counts["m-v2"] != 1 {
		t.Fatalf("counts = %v, want v1=0 v2=1", store.counts)
	}

	// Non-owner cannot view creator analytics.
	req = httptest.NewRequest(http.MethodGet, "/api/analytics/mixtapes/mix-1?range=7d", nil)
	req.Header.Set("Authorization", "Bearer "+otherTok)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("non-owner analytics status = %d, want 403", rec.Code)
	}

	// Creator can query shadow model explicitly.
	req = httptest.NewRequest(http.MethodGet, "/api/analytics/mixtapes/mix-1?range=7d&model_id=m-v2", nil)
	req.Header.Set("Authorization", "Bearer "+creatorTok)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("creator analytics status = %d, want 200", rec.Code)
	}
	var stats streamcount.MixtapeAnalytics
	_ = json.NewDecoder(rec.Body).Decode(&stats)
	if stats.TotalStreams != 1 || stats.WindowDays != 7 {
		t.Errorf("stats = %+v, want streams=1 window=7", stats)
	}

	// Non-admin cannot promote; admin can.
	req = httptest.NewRequest(http.MethodPost, "/api/stream-models/m-v2/promote", nil)
	req.Header.Set("Authorization", "Bearer "+creatorTok)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("non-admin promote status = %d, want 403", rec.Code)
	}

	req = httptest.NewRequest(http.MethodPost, "/api/stream-models/m-v2/promote", nil)
	req.Header.Set("Authorization", "Bearer "+adminTok)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("admin promote status = %d, want 200", rec.Code)
	}
}

func TestMixtapeTracksZipAndLikes(t *testing.T) {
	router, _, tokens := setupTestRouter(t)
	userTok, _ := tokens.Issue("creator-1", "user", time.Now())

	// List tracks for mix-1.
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/mixtapes/mix-1/tracks", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("list tracks status = %d, want 200", rec.Code)
	}

	// Stream mixtape ZIP on the fly and validate archive contents.
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/mixtapes/mix-1/download", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("zip download status = %d, want 200 (body=%s)", rec.Code, rec.Body.String())
	}
	zr, err := zip.NewReader(bytes.NewReader(rec.Body.Bytes()), int64(rec.Body.Len()))
	if err != nil || len(zr.File) != 1 {
		t.Fatalf("expected valid zip with 1 ready track, err=%v files=%d", err, len(zr.File))
	}

	// Add like, fetch favorites, then remove like.
	req := httptest.NewRequest(http.MethodPost, "/api/likes", bytes.NewBufferString(`{"target_type":"mixtape","target_id":"mix-1"}`))
	req.Header.Set("Authorization", "Bearer "+userTok)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("add like status = %d, want 204", rec.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/api/me/favorites", nil)
	req.Header.Set("Authorization", "Bearer "+userTok)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("favorites status = %d, want 200", rec.Code)
	}
	var favs struct {
		Mixtapes []mixtape.Mixtape `json:"mixtapes"`
		TrackIDs []string          `json:"track_ids"`
	}
	_ = json.NewDecoder(rec.Body).Decode(&favs)
	if len(favs.Mixtapes) != 1 || favs.Mixtapes[0].ID != "mix-1" {
		t.Fatalf("favorites = %+v, want mix-1", favs)
	}

	req = httptest.NewRequest(http.MethodDelete, "/api/likes", bytes.NewBufferString(`{"target_type":"mixtape","target_id":"mix-1"}`))
	req.Header.Set("Authorization", "Bearer "+userTok)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("remove like status = %d, want 204", rec.Code)
	}
}

func TestModerationEndpoints(t *testing.T) {
	router, _, tokens := setupTestRouter(t)
	listenerTok, _ := tokens.Issue("u1", "listener", time.Now())
	adminTok, _ := tokens.Issue("admin-1", "admin", time.Now())

	tests := []struct {
		name       string
		method     string
		path       string
		token      string
		body       string
		wantStatus int
	}{
		{
			name:       "listener submits valid report",
			method:     http.MethodPost,
			path:       "/api/reports",
			token:      listenerTok,
			body:       `{"target_type":"mixtape","target_id":"mix-1","reason":"DMCA copyright infringement"}`,
			wantStatus: http.StatusCreated,
		},
		{
			name:       "short reason rejected",
			method:     http.MethodPost,
			path:       "/api/reports",
			token:      listenerTok,
			body:       `{"target_type":"mixtape","target_id":"mix-1","reason":"bad"}`,
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "listener blocked from admin reports",
			method:     http.MethodGet,
			path:       "/api/admin/reports",
			token:      listenerTok,
			wantStatus: http.StatusForbidden,
		},
		{
			name:       "admin lists open reports",
			method:     http.MethodGet,
			path:       "/api/admin/reports",
			token:      adminTok,
			wantStatus: http.StatusOK,
		},
		{
			name:       "admin resolves report",
			method:     http.MethodPost,
			path:       "/api/admin/reports/rep-1/resolve",
			token:      adminTok,
			body:       `{"status":"resolved"}`,
			wantStatus: http.StatusOK,
		},
		{
			name:       "admin unpublishes mixtape",
			method:     http.MethodPost,
			path:       "/api/admin/mixtapes/mix-1/unpublish",
			token:      adminTok,
			wantStatus: http.StatusOK,
		},
		{
			name:       "admin suspends user",
			method:     http.MethodPost,
			path:       "/api/admin/users/u1/suspend",
			token:      adminTok,
			wantStatus: http.StatusOK,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.path, bytes.NewBufferString(tc.body))
			req.Header.Set("Authorization", "Bearer "+tc.token)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			if rec.Code != tc.wantStatus {
				t.Errorf("status = %d, want %d (body=%s)", rec.Code, tc.wantStatus, rec.Body.String())
			}
		})
	}
}

func TestArtistStudioAndAdminEndpoints(t *testing.T) {
	router, _, tokens := setupTestRouter(t)
	listenerTok, _ := tokens.Issue("u1", "listener", time.Now())
	artistTok, _ := tokens.Issue("creator-1", "artist", time.Now())
	adminTok, _ := tokens.Issue("admin-1", "admin", time.Now())

	tests := []struct {
		name       string
		method     string
		path       string
		token      string
		body       string
		wantStatus int
	}{
		{name: "public artist profile", method: http.MethodGet, path: "/api/artists/dj_muse", wantStatus: http.StatusOK},
		{name: "unknown artist 404", method: http.MethodGet, path: "/api/artists/nobody", wantStatus: http.StatusNotFound},
		{name: "listener blocked from studio releases", method: http.MethodGet, path: "/api/studio/mixtapes", token: listenerTok, wantStatus: http.StatusForbidden},
		{name: "artist lists studio releases", method: http.MethodGet, path: "/api/studio/mixtapes", token: artistTok, wantStatus: http.StatusOK},
		{name: "user updates profile", method: http.MethodPatch, path: "/api/me/profile", token: artistTok, body: `{"display_name":"DJ Muse Live","bio":"Late night tapes"}`, wantStatus: http.StatusOK},
		{name: "artist blocked from admin overview", method: http.MethodGet, path: "/api/admin/overview", token: artistTok, wantStatus: http.StatusForbidden},
		{name: "admin fetches overview", method: http.MethodGet, path: "/api/admin/overview?range=7d", token: adminTok, wantStatus: http.StatusOK},
		{name: "admin creates shadow model", method: http.MethodPost, path: "/api/admin/stream-models", token: adminTok, body: `{"name":"threshold_dedup","version":"v3","min_played_ms":45000,"cooldown_seconds":3600}`, wantStatus: http.StatusCreated},
		{name: "admin replays shadow model", method: http.MethodPost, path: "/api/admin/stream-models/m-v2/replay", token: adminTok, wantStatus: http.StatusOK},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.path, bytes.NewBufferString(tc.body))
			if tc.token != "" {
				req.Header.Set("Authorization", "Bearer "+tc.token)
			}
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			if rec.Code != tc.wantStatus {
				t.Errorf("status = %d, want %d (body=%s)", rec.Code, tc.wantStatus, rec.Body.String())
			}
		})
	}
}
