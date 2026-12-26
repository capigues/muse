package streamcount

import (
	"context"
	"encoding/json"
	"sync"
	"time"
)

type ThresholdConfig struct {
	MinPlayedMS     int `json:"min_played_ms"`
	CooldownSeconds int `json:"cooldown_seconds"`
}

// ThresholdEvaluator counts a stream once cumulative played_delta_ms in a session
// reaches MinPlayedMS, subject to a per-listener/track cooldown window.
type ThresholdEvaluator struct {
	cfg ThresholdConfig

	mu          sync.Mutex
	sessionPlay map[string]int
	countedAt   map[string]time.Time
}

func NewThresholdEvaluator(rawCfg json.RawMessage) (*ThresholdEvaluator, error) {
	cfg := ThresholdConfig{
		MinPlayedMS:     30000,
		CooldownSeconds: 1800,
	}
	if len(rawCfg) > 0 {
		if err := json.Unmarshal(rawCfg, &cfg); err != nil {
			return nil, err
		}
	}
	return &ThresholdEvaluator{
		cfg:         cfg,
		sessionPlay: make(map[string]int),
		countedAt:   make(map[string]time.Time),
	}, nil
}

func (t *ThresholdEvaluator) Name() string    { return "threshold_dedup" }
func (t *ThresholdEvaluator) Version() string { return "v1" }

func (t *ThresholdEvaluator) Evaluate(_ context.Context, event PlaybackEvent) (bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()

	sessionKey := event.SessionID + ":" + event.TrackID
	t.sessionPlay[sessionKey] += event.PlayedDeltaMS

	if t.sessionPlay[sessionKey] < t.cfg.MinPlayedMS {
		return false, nil
	}

	listenerKey := event.UserID
	if listenerKey == "" {
		listenerKey = event.IPHash
	}
	cooldownKey := listenerKey + ":" + event.TrackID

	if last, ok := t.countedAt[cooldownKey]; ok {
		if event.OccurredAt.Sub(last) < time.Duration(t.cfg.CooldownSeconds)*time.Second {
			return false, nil
		}
	}

	t.countedAt[cooldownKey] = event.OccurredAt
	return true, nil
}
