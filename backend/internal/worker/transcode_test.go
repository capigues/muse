package worker

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"sync"
	"testing"
	"time"
)

type memMediaStore struct {
	mu      sync.Mutex
	files   map[string][]byte
	deleted []string
}

func newMemMediaStore() *memMediaStore {
	return &memMediaStore{files: make(map[string][]byte)}
}

type bytesReadSeekCloser struct {
	*bytes.Reader
}

func (bytesReadSeekCloser) Close() error { return nil }

func (m *memMediaStore) Put(_ context.Context, key, _ string, r io.Reader) (int64, error) {
	b, err := io.ReadAll(r)
	if err != nil {
		return 0, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.files[key] = b
	return int64(len(b)), nil
}

func (m *memMediaStore) Open(_ context.Context, key string) (io.ReadSeekCloser, time.Time, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	b, ok := m.files[key]
	if !ok {
		return nil, time.Time{}, os.ErrNotExist
	}
	return bytesReadSeekCloser{bytes.NewReader(b)}, time.Now(), nil
}

func (m *memMediaStore) Delete(_ context.Context, key string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.files, key)
	m.deleted = append(m.deleted, key)
	return nil
}

type fakeTrackUpdater struct {
	mu       sync.Mutex
	readyKey string
	duration int
	failed   string
}

func (f *fakeTrackUpdater) MarkTrackReady(_ context.Context, _, streamKey string, durationMS int) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.readyKey = streamKey
	f.duration = durationMS
	return nil
}

func (f *fakeTrackUpdater) MarkTrackFailed(_ context.Context, _, reason string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.failed = reason
	return nil
}

type fakeConverter struct {
	durationMS int
	err        error
}

func (c *fakeConverter) Convert(_ context.Context, _, outPath string) (int, error) {
	if c.err != nil {
		return 0, c.err
	}
	if err := os.WriteFile(outPath, []byte("transcoded-mp3"), 0o600); err != nil {
		return 0, err
	}
	return c.durationMS, nil
}

func TestTranscodeProcessor(t *testing.T) {
	tests := []struct {
		name        string
		seedRaw     bool
		convErr     error
		wantErr     bool
		wantReady   string
		wantDur     int
		wantDeleted bool
	}{
		{
			name:        "success transcodes, marks ready, and deletes raw",
			seedRaw:     true,
			wantReady:   "streams/trk-1.mp3",
			wantDur:     185000,
			wantDeleted: true,
		},
		{
			name:    "missing raw file marks track failed",
			seedRaw: false,
			wantErr: true,
		},
		{
			name:    "converter error marks track failed",
			seedRaw: true,
			convErr: errors.New("bad codec"),
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			store := newMemMediaStore()
			if tc.seedRaw {
				store.files["raw/m1/trk-1.wav"] = []byte("RIFF-data")
			}
			updater := &fakeTrackUpdater{}
			conv := &fakeConverter{durationMS: 185000, err: tc.convErr}

			proc := NewTranscodeProcessor(store, updater, conv)
			err := proc(context.Background(), TranscodeJob{TrackID: "trk-1", RawKey: "raw/m1/trk-1.wav"})

			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tc.wantErr)
			}
			if tc.wantErr {
				if updater.failed == "" {
					t.Error("expected MarkTrackFailed to be called")
				}
				return
			}
			if updater.readyKey != tc.wantReady || updater.duration != tc.wantDur {
				t.Errorf("ready=(%q,%d), want (%q,%d)", updater.readyKey, updater.duration, tc.wantReady, tc.wantDur)
			}
			if tc.wantDeleted && len(store.deleted) != 1 {
				t.Errorf("expected raw file deleted, got %v", store.deleted)
			}
		})
	}
}

func TestTranscodePoolLifecycle(t *testing.T) {
	done := make(chan string, 1)
	pool := NewTranscodePool(1, 2, func(_ context.Context, job TranscodeJob) error {
		done <- job.TrackID
		return nil
	})

	ctx, cancel := context.WithCancel(context.Background())
	pool.Start(ctx)

	if err := pool.EnqueueTranscode(ctx, "trk-9", "raw/trk-9.mp3"); err != nil {
		t.Fatalf("EnqueueTranscode error: %v", err)
	}

	select {
	case got := <-done:
		if got != "trk-9" {
			t.Fatalf("processed track = %q, want trk-9", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for job")
	}

	cancel()
	pool.Wait()
}
