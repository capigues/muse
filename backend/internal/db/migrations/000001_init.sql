-- 000001_init.sql
-- Muse MVP Initial Schema

CREATE EXTENSION IF NOT EXISTS "pgcrypto";

-- Users
CREATE TABLE users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email TEXT NOT NULL UNIQUE,
    password_hash TEXT NOT NULL,
    username TEXT NOT NULL UNIQUE,
    display_name TEXT NOT NULL,
    avatar_url TEXT,
    bio TEXT NOT NULL DEFAULT '',
    role TEXT NOT NULL DEFAULT 'listener' CHECK (role IN ('listener', 'artist', 'admin')),
    status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'suspended')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Mixtapes
CREATE TABLE mixtapes (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    creator_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    title TEXT NOT NULL,
    slug TEXT NOT NULL UNIQUE,
    description TEXT NOT NULL DEFAULT '',
    cover_key TEXT,
    genre TEXT NOT NULL DEFAULT '',
    tags TEXT[] NOT NULL DEFAULT '{}',
    release_date DATE,
    status TEXT NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'published', 'unpublished')),
    allow_downloads BOOLEAN NOT NULL DEFAULT TRUE,
    zip_key TEXT,
    zip_status TEXT NOT NULL DEFAULT 'none' CHECK (zip_status IN ('none', 'building', 'ready', 'stale')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_mixtapes_creator_id ON mixtapes(creator_id);
CREATE INDEX idx_mixtapes_status_created ON mixtapes(status, created_at DESC);
CREATE INDEX idx_mixtapes_genre ON mixtapes(genre) WHERE status = 'published';

-- Tracks
CREATE TABLE tracks (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    mixtape_id UUID NOT NULL REFERENCES mixtapes(id) ON DELETE CASCADE,
    title TEXT NOT NULL,
    track_number INT NOT NULL,
    featured_artists TEXT NOT NULL DEFAULT '',
    lyrics TEXT NOT NULL DEFAULT '',
    explicit BOOLEAN NOT NULL DEFAULT FALSE,
    duration_ms INT NOT NULL DEFAULT 0,
    allow_download BOOLEAN NOT NULL DEFAULT TRUE,
    status TEXT NOT NULL DEFAULT 'uploading' CHECK (status IN ('uploading', 'processing', 'ready', 'failed')),
    error_message TEXT,
    raw_storage_key TEXT,
    stream_storage_key TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (mixtape_id, track_number)
);

CREATE INDEX idx_tracks_mixtape_id ON tracks(mixtape_id);

-- Likes (tracks & mixtapes)
CREATE TABLE likes (
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    target_type TEXT NOT NULL CHECK (target_type IN ('track', 'mixtape')),
    target_id UUID NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, target_type, target_id)
);

CREATE INDEX idx_likes_target ON likes(target_type, target_id);

-- Download Events
CREATE TABLE download_events (
    id BIGSERIAL PRIMARY KEY,
    target_type TEXT NOT NULL CHECK (target_type IN ('track', 'mixtape')),
    target_id UUID NOT NULL,
    user_id UUID REFERENCES users(id) ON DELETE SET NULL,
    ip_hash TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_download_events_target ON download_events(target_type, target_id, created_at DESC);

-- Moderation Reports
CREATE TABLE reports (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    reporter_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    target_type TEXT NOT NULL CHECK (target_type IN ('track', 'mixtape', 'user')),
    target_id UUID NOT NULL,
    reason TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'resolved', 'dismissed')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_reports_status ON reports(status, created_at DESC);

-- ============================================================
-- Modular Stream Counting (Active + Shadow Models)
-- ============================================================

-- Append-only raw playback telemetry
CREATE TABLE playback_events (
    id BIGSERIAL PRIMARY KEY,
    session_id UUID NOT NULL,
    track_id UUID NOT NULL REFERENCES tracks(id) ON DELETE CASCADE,
    user_id UUID REFERENCES users(id) ON DELETE SET NULL,
    ip_hash TEXT NOT NULL,
    event_type TEXT NOT NULL CHECK (event_type IN ('start', 'heartbeat', 'end')),
    position_ms INT NOT NULL DEFAULT 0,
    played_delta_ms INT NOT NULL DEFAULT 0,
    occurred_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_playback_events_session_track ON playback_events(session_id, track_id, occurred_at);
CREATE INDEX idx_playback_events_occurred ON playback_events(occurred_at);

-- Registered counting models (at most one active model at a time)
CREATE TABLE stream_models (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name TEXT NOT NULL,
    version TEXT NOT NULL,
    mode TEXT NOT NULL DEFAULT 'shadow' CHECK (mode IN ('active', 'shadow', 'disabled')),
    config JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (name, version)
);

CREATE UNIQUE INDEX idx_stream_models_single_active ON stream_models(mode) WHERE mode = 'active';

-- Seed default v1 active model (30s threshold, 30m session/user cooldown)
INSERT INTO stream_models (name, version, mode, config)
VALUES ('threshold_dedup', 'v1', 'active', '{"min_played_ms": 30000, "cooldown_seconds": 1800}'::jsonb);

-- Per-model attribution ledger (idempotency, deduplication, audit/comparison)
CREATE TABLE counted_streams (
    id BIGSERIAL PRIMARY KEY,
    model_id UUID NOT NULL REFERENCES stream_models(id) ON DELETE CASCADE,
    track_id UUID NOT NULL REFERENCES tracks(id) ON DELETE CASCADE,
    session_id UUID NOT NULL,
    user_id UUID REFERENCES users(id) ON DELETE SET NULL,
    ip_hash TEXT NOT NULL,
    counted_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (model_id, track_id, session_id)
);

CREATE INDEX idx_counted_streams_model_track_time ON counted_streams(model_id, track_id, counted_at DESC);

-- Per-model daily aggregates (fast reads for public counts, trending, creator dashboard)
CREATE TABLE daily_stream_stats (
    model_id UUID NOT NULL REFERENCES stream_models(id) ON DELETE CASCADE,
    track_id UUID NOT NULL REFERENCES tracks(id) ON DELETE CASCADE,
    date DATE NOT NULL,
    stream_count BIGINT NOT NULL DEFAULT 0,
    PRIMARY KEY (model_id, track_id, date)
);

CREATE INDEX idx_daily_stream_stats_model_date ON daily_stream_stats(model_id, date DESC);
