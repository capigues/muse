package streamcount

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"
)

type Mode string

const (
	ModeActive   Mode = "active"
	ModeShadow   Mode = "shadow"
	ModeDisabled Mode = "disabled"
)

type EventType string

const (
	EventStart     EventType = "start"
	EventHeartbeat EventType = "heartbeat"
	EventEnd       EventType = "end"
)

// PlaybackEvent is a raw, immutable telemetry event sent by the client.
type PlaybackEvent struct {
	SessionID     string    `json:"session_id"`
	TrackID       string    `json:"track_id"`
	UserID        string    `json:"user_id,omitempty"`
	IPHash        string    `json:"ip_hash"`
	EventType     EventType `json:"event_type"`
	PositionMS    int       `json:"position_ms"`
	PlayedDeltaMS int       `json:"played_delta_ms"`
	OccurredAt    time.Time `json:"occurred_at"`
}

// Attribution represents a counted stream emitted by a specific model.
type Attribution struct {
	ModelID   string
	TrackID   string
	SessionID string
	UserID    string
	IPHash    string
	CountedAt time.Time
}

// ModelSpec configures a registered counting model instance.
type ModelSpec struct {
	ID      string          `json:"id"`
	Name    string          `json:"name"`
	Version string          `json:"version"`
	Mode    Mode            `json:"mode"`
	Config  json.RawMessage `json:"config"`
}

// Evaluator decides whether an incoming playback event qualifies as a counted stream.
type Evaluator interface {
	Name() string
	Version() string
	Evaluate(ctx context.Context, event PlaybackEvent) (counted bool, err error)
}

// Store persists counted streams and daily aggregates scoped by model_id.
type Store interface {
	RecordAttribution(ctx context.Context, attr Attribution) (inserted bool, err error)
}

type registeredModel struct {
	spec      ModelSpec
	evaluator Evaluator
}

// Engine fans out playback events to the active model and all shadow models.
type Engine struct {
	mu     sync.RWMutex
	models map[string]*registeredModel
	store  Store
}

func NewEngine(store Store) *Engine {
	return &Engine{
		models: make(map[string]*registeredModel),
		store:  store,
	}
}

func (e *Engine) Register(spec ModelSpec, eval Evaluator) error {
	e.mu.Lock()
	defer e.mu.Unlock()

	if spec.Mode == ModeActive {
		for _, m := range e.models {
			if m.spec.Mode == ModeActive && m.spec.ID != spec.ID {
				return fmt.Errorf("active model already registered: %s", m.spec.ID)
			}
		}
	}

	e.models[spec.ID] = &registeredModel{spec: spec, evaluator: eval}
	return nil
}

// Promote switches a registered shadow model to active and demotes the prior active model to shadow.
func (e *Engine) Promote(modelID string) error {
	e.mu.Lock()
	defer e.mu.Unlock()

	target, ok := e.models[modelID]
	if !ok {
		return fmt.Errorf("model not found: %s", modelID)
	}
	for _, m := range e.models {
		if m.spec.Mode == ModeActive {
			m.spec.Mode = ModeShadow
		}
	}
	target.spec.Mode = ModeActive
	return nil
}

// ActiveModelID returns the ID of the currently active model.
func (e *Engine) ActiveModelID() (string, error) {
	e.mu.RLock()
	defer e.mu.RUnlock()

	for _, m := range e.models {
		if m.spec.Mode == ModeActive {
			return m.spec.ID, nil
		}
	}
	return "", errors.New("no active stream model configured")
}

// Process evaluates an event against all active and shadow models.
func (e *Engine) Process(ctx context.Context, event PlaybackEvent) error {
	e.mu.RLock()
	targets := make([]*registeredModel, 0, len(e.models))
	for _, m := range e.models {
		if m.spec.Mode == ModeActive || m.spec.Mode == ModeShadow {
			targets = append(targets, m)
		}
	}
	e.mu.RUnlock()

	var errs []error
	for _, m := range targets {
		counted, err := m.evaluator.Evaluate(ctx, event)
		if err != nil {
			errs = append(errs, fmt.Errorf("model %s: %w", m.spec.ID, err))
			continue
		}
		if !counted {
			continue
		}
		_, err = e.store.RecordAttribution(ctx, Attribution{
			ModelID:   m.spec.ID,
			TrackID:   event.TrackID,
			SessionID: event.SessionID,
			UserID:    event.UserID,
			IPHash:    event.IPHash,
			CountedAt: event.OccurredAt,
		})
		if err != nil {
			errs = append(errs, fmt.Errorf("store model %s: %w", m.spec.ID, err))
		}
	}

	return errors.Join(errs...)
}
