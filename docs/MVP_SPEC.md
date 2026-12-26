# Muse — MVP Specification

## 1. Functional Requirements

### Accounts & Auth
- Sign up, log in, log out, password reset (email/password; Google & Apple OAuth).
- Single login with explicit **Listener → Artist upgrade** (default `listener` role; one-time activation unlocks `artist` role and the separate Muse Studio workspace).
- Basic profile: username, display name, avatar, bio, published mixtapes.

### Publishing (Creator)
- Create, edit, and delete mixtapes (title, description, release date, genre/tags, cover artwork, draft/published status).
- Upload audio tracks (MP3/WAV/FLAC), set track order, metadata (title, featured artists, explicit flag), and plain-text lyrics.
- Toggle downloads on/off per mixtape or per track.

### Listening & Discovery
- Persistent root-level audio player: play/pause, seek, next/prev, volume, progress bar, up-next queue.
- Mixtape page: cover art, tracklist, lyrics viewer, stream/download/like counts, creator link.
- Like/favorite tracks and mixtapes; saved Favorites library view.
- Download individual tracks or full mixtape (ZIP) when enabled by creator.
- Discovery & search: browse by latest, trending (most streamed), genre; keyword search across mixtapes, tracks, and artists.

### Analytics & Tracking
- Track streams via modular counting models (active + shadow mode).
- Track downloads (per track and full mixtape) and likes.
- Creator dashboard: total streams, downloads, and likes per mixtape and per track with date-range filters (`7d`, `30d`, `all`).

### Moderation (Baseline)
- Report content (DMCA/copyright, abuse).
- Admin controls to unpublish content or suspend accounts.

---

## 2. Design-Driving Non-Functional Requirements

1. **Backend-proxied streaming uploads:** Client uploads audio/artwork via streaming multipart upload to Go API; backend validates magic bytes/size limits and streams to object storage.
2. **Async media processing:** Track states (`uploading` → `processing` → `ready` | `failed`) handled by background jobs (FFmpeg transcoding, duration extraction). Raw uploads deleted after transcoding unless lossless downloads are enabled; mixtape ZIPs generated lazily on first download request.
3. **Seekable streaming delivery:** Transcoded audio served via CDN/object storage with HTTP Range Request support (or HLS).
4. **SPA persistent player:** Root-mounted `<audio>` player survives route changes without interrupting playback.
5. **Event-sourced, modular stream counting:** Raw playback telemetry is stored append-only and evaluated by pluggable, versioned models supporting simultaneous **active** and **shadow** modes plus historical replay.

---

## 3. Tech Stack & Architecture

- **Reverse Proxy & Static Host:** Nginx (serves static React SPA, routes `/api/*` to Go instances for zero-downtime deploys)
- **Frontend:** React + Vite + TypeScript + Tailwind CSS
- **Backend API & Worker:** Go + FFmpeg
- **API Contract:** OpenAPI (`huma` / `oapi-codegen` in Go) → auto-generated TypeScript types/client (`openapi-typescript`)
- **Database & Job Queue:** PostgreSQL + River (Postgres-backed job queue; no Redis needed)
- **Media Storage & Delivery:** Cloudflare R2 (zero egress fees) + Cloudflare CDN; MinIO for local dev
- **Hosting:** Single VPS (Docker Compose: Nginx, Go API/Worker, PostgreSQL)

---

## 4. Core Data Model

### Users & Content
- **`users`**: `id`, `email`, `password_hash`, `username`, `display_name`, `avatar_url`, `bio`, `role` (`user` | `admin`), `status` (`active` | `suspended`), `created_at`
- **`mixtapes`**: `id`, `creator_id`, `title`, `slug`, `description`, `cover_key`, `genre`, `tags[]`, `release_date`, `status` (`draft` | `published` | `unpublished`), `allow_downloads`, `zip_key`, `zip_status` (`none` | `building` | `ready` | `stale`), `created_at`, `updated_at`
- **`tracks`**: `id`, `mixtape_id`, `title`, `track_number`, `featured_artists`, `lyrics`, `explicit`, `duration_ms`, `allow_download`, `status` (`uploading` | `processing` | `ready` | `failed`), `error_message`, `raw_storage_key`, `stream_storage_key`, `created_at`

### Engagement & Moderation
- **`likes`**: `user_id`, `target_type` (`track` | `mixtape`), `target_id`, `created_at` *(composite PK)*
- **`download_events`**: `id`, `target_type` (`track` | `mixtape`), `target_id`, `user_id` *(nullable)*, `ip_hash`, `created_at`
- **`reports`**: `id`, `reporter_id`, `target_type`, `target_id`, `reason`, `status` (`open` | `resolved` | `dismissed`), `created_at`

### Modular Stream Counting (Active + Shadow)
- **`playback_events`** *(append-only raw telemetry)*:
  `id`, `session_id`, `track_id`, `user_id` *(nullable)*, `ip_hash`, `event_type` (`start` | `heartbeat` | `end`), `position_ms`, `played_delta_ms`, `occurred_at`
- **`stream_models`**:
  `id`, `name`, `version`, `mode` (`active` | `shadow` | `disabled`), `config` (`jsonb`), `created_at` *(partial unique index: at most one `active` row)*
- **`counted_streams`** *(per-model attribution ledger for deduplication & audit)*:
  `id`, `model_id`, `track_id`, `session_id`, `user_id` *(nullable)*, `ip_hash`, `counted_at`
- **`daily_stream_stats`** *(per-model aggregates for dashboards & trending)*:
  `model_id`, `track_id`, `date`, `stream_count` *(composite PK: `model_id, track_id, date`)*

#### Active / Shadow Flow
1. Client posts granular `playback_events` to `/api/telemetry/playback`.
2. Worker evaluates events against all models where `mode IN ('active', 'shadow')`, recording attributions in `counted_streams` and incrementing `daily_stream_stats` by `model_id`.
3. New shadow models can backfill by replaying `playback_events` via a River job.
4. Public counts and creator dashboards read `daily_stream_stats` filtered by the single `active` model. Promoting a shadow model is a single DB update.

---

## 5. Out of Scope for MVP
Comments, user-created playlists, social follows/feeds, DMs, synced (LRC) lyrics, monetization/payouts, and native mobile apps.
