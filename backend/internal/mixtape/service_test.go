package mixtape

import (
	"bytes"
	"context"
	"errors"
	"io"
	"sync"
	"testing"
)

type fakeRepo struct {
	mu       sync.Mutex
	mixtapes map[string]Mixtape
	tracks   map[string]Track
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{
		mixtapes: make(map[string]Mixtape),
		tracks:   make(map[string]Track),
	}
}

func (r *fakeRepo) CreateMixtape(_ context.Context, m Mixtape) (Mixtape, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	m.ID = "mix-1"
	r.mixtapes[m.ID] = m
	return m, nil
}

func (r *fakeRepo) GetMixtape(_ context.Context, id string) (Mixtape, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	m, ok := r.mixtapes[id]
	if !ok {
		return Mixtape{}, ErrNotFound
	}
	return m, nil
}

func (r *fakeRepo) ListPublished(_ context.Context, _ ListFilter) ([]Mixtape, error) {
	return nil, nil
}

func (r *fakeRepo) UpdateMixtapeStatus(_ context.Context, id, status string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	m := r.mixtapes[id]
	m.Status = status
	r.mixtapes[id] = m
	return nil
}

func (r *fakeRepo) UpdateMixtapeCover(_ context.Context, id, coverKey string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	m := r.mixtapes[id]
	m.CoverKey = coverKey
	r.mixtapes[id] = m
	return nil
}

func (r *fakeRepo) CreateTrack(_ context.Context, t Track) (Track, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	t.ID = "trk-1"
	r.tracks[t.ID] = t
	return t, nil
}

func (r *fakeRepo) MarkTrackProcessing(_ context.Context, trackID, rawKey string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	t := r.tracks[trackID]
	t.Status = "processing"
	t.RawStorageKey = rawKey
	r.tracks[trackID] = t
	return nil
}

func (r *fakeRepo) MarkTrackFailed(_ context.Context, trackID, _ string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	t := r.tracks[trackID]
	t.Status = "failed"
	r.tracks[trackID] = t
	return nil
}

type fakeStorage struct {
	mu    sync.Mutex
	files map[string][]byte
}

func newFakeStorage() *fakeStorage {
	return &fakeStorage{files: make(map[string][]byte)}
}

func (s *fakeStorage) Put(_ context.Context, key, _ string, r io.Reader) (int64, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return 0, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.files[key] = data
	return int64(len(data)), nil
}

type fakeQueue struct {
	mu       sync.Mutex
	enqueued []string
}

func (q *fakeQueue) EnqueueTranscode(_ context.Context, trackID, _ string) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.enqueued = append(q.enqueued, trackID)
	return nil
}

func TestSniffAudio(t *testing.T) {
	tests := []struct {
		name    string
		payload []byte
		wantExt string
		wantErr error
	}{
		{name: "mp3 ID3", payload: append([]byte("ID3"), make([]byte, 32)...), wantExt: ".mp3"},
		{name: "mp3 frame sync", payload: append([]byte{0xFF, 0xFB}, make([]byte, 32)...), wantExt: ".mp3"},
		{name: "wav RIFF", payload: append([]byte("RIFF\x00\x00\x00\x00WAVE"), make([]byte, 32)...), wantExt: ".wav"},
		{name: "flac", payload: append([]byte("fLaC"), make([]byte, 32)...), wantExt: ".flac"},
		{name: "invalid html", payload: []byte("<html>not audio</html>"), wantErr: ErrUnsupportedMedia},
		{name: "empty payload", payload: nil, wantErr: ErrUnsupportedMedia},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			format, stream, err := SniffAudio(bytes.NewReader(tc.payload))
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("err = %v, want %v", err, tc.wantErr)
			}
			if tc.wantErr != nil {
				return
			}
			if format.Ext != tc.wantExt {
				t.Errorf("ext = %q, want %q", format.Ext, tc.wantExt)
			}
			got, _ := io.ReadAll(stream)
			if !bytes.Equal(got, tc.payload) {
				t.Error("reconstructed stream did not match original bytes")
			}
		})
	}
}

func TestServiceUploadTrack(t *testing.T) {
	validMP3 := append([]byte("ID3"), bytes.Repeat([]byte{0x01}, 64)...)

	tests := []struct {
		name       string
		creatorID  string
		title      string
		trackNum   int
		payload    []byte
		maxSize    int64
		wantErr    error
		wantStatus string
		wantQueued int
	}{
		{
			name:       "valid upload streams to storage and queues transcode",
			creatorID:  "creator-1",
			title:      "Intro",
			trackNum:   1,
			payload:    validMP3,
			maxSize:    1024,
			wantStatus: "processing",
			wantQueued: 1,
		},
		{
			name:      "non-owner rejected",
			creatorID: "other-user",
			title:     "Intro",
			trackNum:  1,
			payload:   validMP3,
			maxSize:   1024,
			wantErr:   ErrForbidden,
		},
		{
			name:      "invalid media rejected",
			creatorID: "creator-1",
			title:     "Intro",
			trackNum:  1,
			payload:   []byte("plain text file"),
			maxSize:   1024,
			wantErr:   ErrUnsupportedMedia,
		},
		{
			name:      "oversized upload rejected",
			creatorID: "creator-1",
			title:     "Intro",
			trackNum:  1,
			payload:   validMP3,
			maxSize:   32,
			wantErr:   ErrFileTooLarge,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repo := newFakeRepo()
			storage := newFakeStorage()
			queue := &fakeQueue{}
			svc := NewService(repo, storage, queue)
			svc.maxSize = tc.maxSize

			m, err := svc.CreateMixtape(context.Background(), CreateMixtapeInput{
				CreatorID:      "creator-1",
				Title:          "Late Night Tape",
				AllowDownloads: true,
			})
			if err != nil {
				t.Fatal(err)
			}

			track, err := svc.UploadTrack(context.Background(), UploadTrackInput{
				CreatorID:   tc.creatorID,
				MixtapeID:   m.ID,
				Title:       tc.title,
				TrackNumber: tc.trackNum,
				Body:        bytes.NewReader(tc.payload),
			})
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("err = %v, want %v", err, tc.wantErr)
			}
			if tc.wantErr != nil {
				return
			}
			if track.Status != tc.wantStatus {
				t.Errorf("status = %q, want %q", track.Status, tc.wantStatus)
			}
			if len(queue.enqueued) != tc.wantQueued {
				t.Errorf("enqueued = %d, want %d", len(queue.enqueued), tc.wantQueued)
			}
		})
	}
}

func TestServiceMixtapeLifecycle(t *testing.T) {
	repo := newFakeRepo()
	svc := NewService(repo, newFakeStorage(), &fakeQueue{})

	if _, err := svc.CreateMixtape(context.Background(), CreateMixtapeInput{CreatorID: "u1", Title: "   "}); !errors.Is(err, ErrValidation) {
		t.Fatalf("empty title err = %v, want ErrValidation", err)
	}

	m, err := svc.CreateMixtape(context.Background(), CreateMixtapeInput{
		CreatorID:      "u1",
		Title:          "Midnight Tape",
		Genre:          "Hip-Hop",
		AllowDownloads: true,
	})
	if err != nil {
		t.Fatalf("CreateMixtape error: %v", err)
	}

	got, err := svc.GetMixtape(context.Background(), m.ID)
	if err != nil || got.Title != "Midnight Tape" {
		t.Fatalf("GetMixtape = %+v, %v", got, err)
	}

	publishTests := []struct {
		name    string
		id      string
		actor   string
		wantErr error
	}{
		{name: "unknown mixtape", id: "missing", actor: "u1", wantErr: ErrNotFound},
		{name: "non-owner rejected", id: m.ID, actor: "u2", wantErr: ErrForbidden},
		{name: "owner publishes", id: m.ID, actor: "u1", wantErr: nil},
	}

	for _, tc := range publishTests {
		t.Run(tc.name, func(t *testing.T) {
			err := svc.PublishMixtape(context.Background(), tc.id, tc.actor)
			if !errors.Is(err, tc.wantErr) {
				t.Errorf("PublishMixtape err = %v, want %v", err, tc.wantErr)
			}
		})
	}

	if _, err := svc.ListPublished(context.Background(), ListFilter{Genre: "hip-hop", Sort: "trending"}); err != nil {
		t.Fatalf("ListPublished error: %v", err)
	}
}

func TestSniffImageAndUploadCover(t *testing.T) {
	pngBytes := append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, 32)...)

	tests := []struct {
		name    string
		payload []byte
		wantExt string
		wantErr error
	}{
		{name: "jpeg", payload: append([]byte{0xFF, 0xD8, 0xFF}, make([]byte, 16)...), wantExt: ".jpg"},
		{name: "png", payload: pngBytes, wantExt: ".png"},
		{name: "webp", payload: append([]byte("RIFF\x00\x00\x00\x00WEBP"), make([]byte, 16)...), wantExt: ".webp"},
		{name: "invalid", payload: []byte("not an image"), wantErr: ErrUnsupportedMedia},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			fmtInfo, _, err := SniffImage(bytes.NewReader(tc.payload))
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("err = %v, want %v", err, tc.wantErr)
			}
			if tc.wantErr == nil && fmtInfo.Ext != tc.wantExt {
				t.Errorf("ext = %q, want %q", fmtInfo.Ext, tc.wantExt)
			}
		})
	}

	repo := newFakeRepo()
	svc := NewService(repo, newFakeStorage(), &fakeQueue{})
	m, _ := svc.CreateMixtape(context.Background(), CreateMixtapeInput{CreatorID: "u1", Title: "Cover Tape"})

	if _, err := svc.UploadCover(context.Background(), m.ID, "other", bytes.NewReader(pngBytes)); !errors.Is(err, ErrForbidden) {
		t.Fatalf("non-owner err = %v, want ErrForbidden", err)
	}
	key, err := svc.UploadCover(context.Background(), m.ID, "u1", bytes.NewReader(pngBytes))
	if err != nil || key != "covers/mix-1.png" {
		t.Fatalf("UploadCover = (%q, %v), want covers/mix-1.png", key, err)
	}
}
