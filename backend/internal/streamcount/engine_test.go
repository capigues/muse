package streamcount

import (
	"context"
	"encoding/json"
	"sync"
	"testing"
	"time"
)

type memoryStore struct {
	mu     sync.Mutex
	counts map[string]map[string]int
	seen   map[string]bool
}

func newMemoryStore() *memoryStore {
	return &memoryStore{
		counts: make(map[string]map[string]int),
		seen:   make(map[string]bool),
	}
}

func (m *memoryStore) RecordAttribution(_ context.Context, attr Attribution) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	key := attr.ModelID + ":" + attr.TrackID + ":" + attr.SessionID
	if m.seen[key] {
		return false, nil
	}
	m.seen[key] = true
	if m.counts[attr.ModelID] == nil {
		m.counts[attr.ModelID] = make(map[string]int)
	}
	m.counts[attr.ModelID][attr.TrackID]++
	return true, nil
}

func TestEngineActiveAndShadowEvaluation(t *testing.T) {
	now := time.Now()

	tests := []struct {
		name       string
		events     []PlaybackEvent
		wantActive int
		wantShadow int
	}{
		{
			name: "below both thresholds",
			events: []PlaybackEvent{
				{SessionID: "s1", TrackID: "t1", UserID: "u1", EventType: EventHeartbeat, PlayedDeltaMS: 5000, OccurredAt: now},
			},
			wantActive: 0,
			wantShadow: 0,
		},
		{
			name: "meets shadow threshold only",
			events: []PlaybackEvent{
				{SessionID: "s1", TrackID: "t1", UserID: "u1", EventType: EventHeartbeat, PlayedDeltaMS: 15000, OccurredAt: now},
			},
			wantActive: 0,
			wantShadow: 1,
		},
		{
			name: "meets both thresholds across heartbeats",
			events: []PlaybackEvent{
				{SessionID: "s1", TrackID: "t1", UserID: "u1", EventType: EventHeartbeat, PlayedDeltaMS: 15000, OccurredAt: now},
				{SessionID: "s1", TrackID: "t1", UserID: "u1", EventType: EventHeartbeat, PlayedDeltaMS: 15000, OccurredAt: now.Add(15 * time.Second)},
			},
			wantActive: 1,
			wantShadow: 1,
		},
		{
			name: "cooldown deduplicates rapid repeat sessions",
			events: []PlaybackEvent{
				{SessionID: "s1", TrackID: "t1", UserID: "u1", EventType: EventHeartbeat, PlayedDeltaMS: 30000, OccurredAt: now},
				{SessionID: "s2", TrackID: "t1", UserID: "u1", EventType: EventHeartbeat, PlayedDeltaMS: 30000, OccurredAt: now.Add(5 * time.Minute)},
			},
			wantActive: 1,
			wantShadow: 1,
		},
		{
			name: "counts again after cooldown expires",
			events: []PlaybackEvent{
				{SessionID: "s1", TrackID: "t1", UserID: "u1", EventType: EventHeartbeat, PlayedDeltaMS: 30000, OccurredAt: now},
				{SessionID: "s2", TrackID: "t1", UserID: "u1", EventType: EventHeartbeat, PlayedDeltaMS: 30000, OccurredAt: now.Add(31 * time.Minute)},
			},
			wantActive: 2,
			wantShadow: 2,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			store := newMemoryStore()
			engine := NewEngine(store)

			v1, err := NewThresholdEvaluator(json.RawMessage(`{"min_played_ms": 30000, "cooldown_seconds": 1800}`))
			if err != nil {
				t.Fatal(err)
			}
			v2, err := NewThresholdEvaluator(json.RawMessage(`{"min_played_ms": 10000, "cooldown_seconds": 1800}`))
			if err != nil {
				t.Fatal(err)
			}

			if err := engine.Register(ModelSpec{ID: "v1", Name: "threshold_dedup", Version: "v1", Mode: ModeActive}, v1); err != nil {
				t.Fatal(err)
			}
			if err := engine.Register(ModelSpec{ID: "v2", Name: "threshold_dedup", Version: "v2", Mode: ModeShadow}, v2); err != nil {
				t.Fatal(err)
			}

			for _, ev := range tc.events {
				if err := engine.Process(context.Background(), ev); err != nil {
					t.Fatal(err)
				}
			}

			if got := store.counts["v1"]["t1"]; got != tc.wantActive {
				t.Errorf("active model count = %d, want %d", got, tc.wantActive)
			}
			if got := store.counts["v2"]["t1"]; got != tc.wantShadow {
				t.Errorf("shadow model count = %d, want %d", got, tc.wantShadow)
			}
		})
	}
}

func TestEnginePromote(t *testing.T) {
	engine := NewEngine(newMemoryStore())
	v1, _ := NewThresholdEvaluator(nil)
	v2, _ := NewThresholdEvaluator(nil)

	_ = engine.Register(ModelSpec{ID: "v1", Mode: ModeActive}, v1)
	_ = engine.Register(ModelSpec{ID: "v2", Mode: ModeShadow}, v2)

	if err := engine.Promote("v2"); err != nil {
		t.Fatalf("Promote(v2) error: %v", err)
	}
	got, err := engine.ActiveModelID()
	if err != nil || got != "v2" {
		t.Fatalf("ActiveModelID() = %q, %v; want v2", got, err)
	}
}
