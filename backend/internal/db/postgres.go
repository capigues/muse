package db

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/muse/backend/internal/api"
	"github.com/muse/backend/internal/auth"
	"github.com/muse/backend/internal/mixtape"
	"github.com/muse/backend/internal/streamcount"
)

const pgUniqueViolation = "23505"

func Connect(ctx context.Context, url string) (*pgxpool.Pool, error) {
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return nil, fmt.Errorf("create pg pool: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping postgres: %w", err)
	}
	return pool, nil
}

type PostgresStore struct {
	pool *pgxpool.Pool
}

func NewPostgresStore(pool *pgxpool.Pool) *PostgresStore {
	return &PostgresStore{pool: pool}
}

func (s *PostgresStore) CreateUser(ctx context.Context, u auth.User) (auth.User, error) {
	const q = `
		INSERT INTO users (email, password_hash, username, display_name, role, status)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id, created_at`

	err := s.pool.QueryRow(ctx, q,
		u.Email, u.PasswordHash, u.Username, u.DisplayName, u.Role, u.Status,
	).Scan(&u.ID, &u.CreatedAt)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == pgUniqueViolation {
			return auth.User{}, auth.ErrDuplicateUser
		}
		return auth.User{}, fmt.Errorf("insert user: %w", err)
	}
	return u, nil
}

func (s *PostgresStore) GetUserByEmail(ctx context.Context, email string) (auth.User, error) {
	const q = `
		SELECT id, email, password_hash, username, display_name, role, status, created_at
		FROM users
		WHERE email = $1`

	var u auth.User
	err := s.pool.QueryRow(ctx, q, email).Scan(
		&u.ID, &u.Email, &u.PasswordHash, &u.Username, &u.DisplayName, &u.Role, &u.Status, &u.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return auth.User{}, auth.ErrNotFound
		}
		return auth.User{}, fmt.Errorf("select user by email: %w", err)
	}
	return u, nil
}

func (s *PostgresStore) UpgradeUserToArtist(ctx context.Context, userID string) (auth.User, error) {
	const q = `
		UPDATE users
		SET role = CASE WHEN role = 'admin' THEN 'admin' ELSE 'artist' END
		WHERE id = $1
		RETURNING id, email, password_hash, username, display_name, role, status, created_at`

	var u auth.User
	err := s.pool.QueryRow(ctx, q, userID).Scan(
		&u.ID, &u.Email, &u.PasswordHash, &u.Username, &u.DisplayName, &u.Role, &u.Status, &u.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return auth.User{}, auth.ErrNotFound
		}
		return auth.User{}, fmt.Errorf("upgrade user role: %w", err)
	}
	return u, nil
}

func (s *PostgresStore) CreateMixtape(ctx context.Context, m mixtape.Mixtape) (mixtape.Mixtape, error) {
	const q = `
		INSERT INTO mixtapes (creator_id, title, slug, description, genre, tags, status, allow_downloads)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id, created_at, updated_at`

	err := s.pool.QueryRow(ctx, q,
		m.CreatorID, m.Title, m.Slug, m.Description, m.Genre, m.Tags, m.Status, m.AllowDownloads,
	).Scan(&m.ID, &m.CreatedAt, &m.UpdatedAt)
	if err != nil {
		return mixtape.Mixtape{}, fmt.Errorf("insert mixtape: %w", err)
	}
	return m, nil
}

func (s *PostgresStore) GetMixtape(ctx context.Context, id string) (mixtape.Mixtape, error) {
	const q = `
		SELECT m.id, m.creator_id, u.username, m.title, m.slug, m.description, COALESCE(m.cover_key, ''),
		       m.genre, m.tags, m.release_date, m.status, m.allow_downloads, m.created_at, m.updated_at
		FROM mixtapes m
		JOIN users u ON u.id = m.creator_id
		WHERE m.id = $1`

	var m mixtape.Mixtape
	err := s.pool.QueryRow(ctx, q, id).Scan(
		&m.ID, &m.CreatorID, &m.CreatorUsername, &m.Title, &m.Slug, &m.Description, &m.CoverKey, &m.Genre, &m.Tags,
		&m.ReleaseDate, &m.Status, &m.AllowDownloads, &m.CreatedAt, &m.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return mixtape.Mixtape{}, mixtape.ErrNotFound
		}
		return mixtape.Mixtape{}, fmt.Errorf("select mixtape: %w", err)
	}
	return m, nil
}

func (s *PostgresStore) ListPublished(ctx context.Context, filter mixtape.ListFilter) ([]mixtape.Mixtape, error) {
	const q = `
		SELECT m.id, m.creator_id, u.username, m.title, m.slug, m.description, COALESCE(m.cover_key, ''),
		       m.genre, m.tags, m.release_date, m.status, m.allow_downloads, m.created_at, m.updated_at
		FROM mixtapes m
		JOIN users u ON u.id = m.creator_id
		LEFT JOIN (
			SELECT t.mixtape_id, COALESCE(SUM(d.stream_count), 0) AS total_streams
			FROM tracks t
			LEFT JOIN daily_stream_stats d
			  ON d.track_id = t.id
			 AND d.model_id = NULLIF($4, '')::uuid
			GROUP BY t.mixtape_id
		) st ON st.mixtape_id = m.id
		WHERE m.status = 'published'
		  AND ($1 = '' OR m.genre = $1)
		  AND ($2 = '' OR m.title ILIKE '%' || $2 || '%' OR u.username ILIKE '%' || $2 || '%' OR m.genre ILIKE '%' || $2 || '%')
		ORDER BY
		  CASE WHEN $3 = 'trending' THEN COALESCE(st.total_streams, 0) END DESC,
		  m.created_at DESC
		LIMIT $5`

	rows, err := s.pool.Query(ctx, q, filter.Genre, filter.Query, filter.Sort, filter.ActiveModelID, filter.Limit)
	if err != nil {
		return nil, fmt.Errorf("list published mixtapes: %w", err)
	}
	defer rows.Close()

	var list []mixtape.Mixtape
	for rows.Next() {
		var m mixtape.Mixtape
		if err := rows.Scan(
			&m.ID, &m.CreatorID, &m.CreatorUsername, &m.Title, &m.Slug, &m.Description, &m.CoverKey, &m.Genre, &m.Tags,
			&m.ReleaseDate, &m.Status, &m.AllowDownloads, &m.CreatedAt, &m.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan mixtape: %w", err)
		}
		list = append(list, m)
	}
	return list, rows.Err()
}

func (s *PostgresStore) UpdateMixtapeStatus(ctx context.Context, id, status string) error {
	const q = `UPDATE mixtapes SET status = $1, updated_at = now() WHERE id = $2`
	if _, err := s.pool.Exec(ctx, q, status, id); err != nil {
		return fmt.Errorf("update mixtape status: %w", err)
	}
	return nil
}

func (s *PostgresStore) UpdateMixtapeCover(ctx context.Context, id, coverKey string) error {
	const q = `UPDATE mixtapes SET cover_key = $1, updated_at = now() WHERE id = $2`
	if _, err := s.pool.Exec(ctx, q, coverKey, id); err != nil {
		return fmt.Errorf("update mixtape cover: %w", err)
	}
	return nil
}

func (s *PostgresStore) ListTracksByMixtape(ctx context.Context, mixtapeID string) ([]mixtape.Track, error) {
	const q = `
		SELECT id, mixtape_id, title, track_number, featured_artists, lyrics, explicit,
		       duration_ms, allow_download, status, COALESCE(raw_storage_key, ''),
		       COALESCE(stream_storage_key, ''), created_at
		FROM tracks
		WHERE mixtape_id = $1
		ORDER BY track_number ASC`

	rows, err := s.pool.Query(ctx, q, mixtapeID)
	if err != nil {
		return nil, fmt.Errorf("list tracks: %w", err)
	}
	defer rows.Close()

	var list []mixtape.Track
	for rows.Next() {
		var t mixtape.Track
		if err := rows.Scan(
			&t.ID, &t.MixtapeID, &t.Title, &t.TrackNumber, &t.FeaturedArtists, &t.Lyrics, &t.Explicit,
			&t.DurationMS, &t.AllowDownload, &t.Status, &t.RawStorageKey, &t.StreamKey, &t.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan track: %w", err)
		}
		list = append(list, t)
	}
	return list, rows.Err()
}

func (s *PostgresStore) AddLike(ctx context.Context, userID, targetType, targetID string) error {
	const q = `
		INSERT INTO likes (user_id, target_type, target_id)
		VALUES ($1, $2, $3)
		ON CONFLICT DO NOTHING`
	if _, err := s.pool.Exec(ctx, q, userID, targetType, targetID); err != nil {
		return fmt.Errorf("insert like: %w", err)
	}
	return nil
}

func (s *PostgresStore) RemoveLike(ctx context.Context, userID, targetType, targetID string) error {
	const q = `DELETE FROM likes WHERE user_id = $1 AND target_type = $2 AND target_id = $3`
	if _, err := s.pool.Exec(ctx, q, userID, targetType, targetID); err != nil {
		return fmt.Errorf("delete like: %w", err)
	}
	return nil
}

func (s *PostgresStore) ListFavoriteMixtapes(ctx context.Context, userID string) ([]mixtape.Mixtape, error) {
	const q = `
		SELECT m.id, m.creator_id, m.title, m.slug, m.description, COALESCE(m.cover_key, ''),
		       m.genre, m.tags, m.release_date, m.status, m.allow_downloads, m.created_at, m.updated_at
		FROM likes l
		JOIN mixtapes m ON m.id = l.target_id
		WHERE l.user_id = $1 AND l.target_type = 'mixtape'
		ORDER BY l.created_at DESC`

	rows, err := s.pool.Query(ctx, q, userID)
	if err != nil {
		return nil, fmt.Errorf("list favorite mixtapes: %w", err)
	}
	defer rows.Close()

	var list []mixtape.Mixtape
	for rows.Next() {
		var m mixtape.Mixtape
		if err := rows.Scan(
			&m.ID, &m.CreatorID, &m.Title, &m.Slug, &m.Description, &m.CoverKey, &m.Genre, &m.Tags,
			&m.ReleaseDate, &m.Status, &m.AllowDownloads, &m.CreatedAt, &m.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan favorite mixtape: %w", err)
		}
		list = append(list, m)
	}
	return list, rows.Err()
}

func (s *PostgresStore) ListFavoriteTrackIDs(ctx context.Context, userID string) ([]string, error) {
	const q = `SELECT target_id FROM likes WHERE user_id = $1 AND target_type = 'track'`
	rows, err := s.pool.Query(ctx, q, userID)
	if err != nil {
		return nil, fmt.Errorf("list favorite track ids: %w", err)
	}
	defer rows.Close()

	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan track id: %w", err)
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (s *PostgresStore) CreateReport(ctx context.Context, r api.Report) (api.Report, error) {
	const q = `
		INSERT INTO reports (reporter_id, target_type, target_id, reason)
		VALUES ($1, $2, $3, $4)
		RETURNING id, status, created_at`

	err := s.pool.QueryRow(ctx, q, r.ReporterID, r.TargetType, r.TargetID, r.Reason).Scan(&r.ID, &r.Status, &r.CreatedAt)
	if err != nil {
		return api.Report{}, fmt.Errorf("insert report: %w", err)
	}
	return r, nil
}

func (s *PostgresStore) ListOpenReports(ctx context.Context) ([]api.Report, error) {
	const q = `
		SELECT id, reporter_id, target_type, target_id, reason, status, created_at
		FROM reports
		WHERE status = 'open'
		ORDER BY created_at DESC`

	rows, err := s.pool.Query(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("list open reports: %w", err)
	}
	defer rows.Close()

	var list []api.Report
	for rows.Next() {
		var r api.Report
		if err := rows.Scan(&r.ID, &r.ReporterID, &r.TargetType, &r.TargetID, &r.Reason, &r.Status, &r.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan report: %w", err)
		}
		list = append(list, r)
	}
	return list, rows.Err()
}

func (s *PostgresStore) UpdateReportStatus(ctx context.Context, id, status string) error {
	const q = `UPDATE reports SET status = $1 WHERE id = $2`
	if _, err := s.pool.Exec(ctx, q, status, id); err != nil {
		return fmt.Errorf("update report status: %w", err)
	}
	return nil
}

func (s *PostgresStore) UnpublishMixtape(ctx context.Context, id string) error {
	return s.UpdateMixtapeStatus(ctx, id, "unpublished")
}

func (s *PostgresStore) SuspendUser(ctx context.Context, id string) error {
	const q = `UPDATE users SET status = 'suspended' WHERE id = $1`
	if _, err := s.pool.Exec(ctx, q, id); err != nil {
		return fmt.Errorf("suspend user: %w", err)
	}
	return nil
}

func (s *PostgresStore) UpdateUserProfile(ctx context.Context, userID, displayName, bio string) (auth.User, error) {
	const q = `
		UPDATE users SET display_name = $1, bio = $2
		WHERE id = $3
		RETURNING id, email, password_hash, username, display_name, role, status, created_at`

	var u auth.User
	err := s.pool.QueryRow(ctx, q, displayName, bio, userID).Scan(
		&u.ID, &u.Email, &u.PasswordHash, &u.Username, &u.DisplayName, &u.Role, &u.Status, &u.CreatedAt,
	)
	if err != nil {
		return auth.User{}, fmt.Errorf("update user profile: %w", err)
	}
	return u, nil
}

func (s *PostgresStore) ListMixtapesByCreator(ctx context.Context, creatorID string) ([]mixtape.Mixtape, error) {
	const q = `
		SELECT m.id, m.creator_id, u.username, m.title, m.slug, m.description, COALESCE(m.cover_key, ''),
		       m.genre, m.tags, m.release_date, m.status, m.allow_downloads, m.created_at, m.updated_at
		FROM mixtapes m
		JOIN users u ON u.id = m.creator_id
		WHERE m.creator_id = $1
		ORDER BY m.created_at DESC`

	rows, err := s.pool.Query(ctx, q, creatorID)
	if err != nil {
		return nil, fmt.Errorf("list creator mixtapes: %w", err)
	}
	defer rows.Close()

	var list []mixtape.Mixtape
	for rows.Next() {
		var m mixtape.Mixtape
		if err := rows.Scan(
			&m.ID, &m.CreatorID, &m.CreatorUsername, &m.Title, &m.Slug, &m.Description, &m.CoverKey, &m.Genre, &m.Tags,
			&m.ReleaseDate, &m.Status, &m.AllowDownloads, &m.CreatedAt, &m.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan creator mixtape: %w", err)
		}
		list = append(list, m)
	}
	return list, rows.Err()
}

func (s *PostgresStore) GetArtistProfile(ctx context.Context, username, activeModelID string) (api.ArtistProfile, error) {
	var p api.ArtistProfile
	err := s.pool.QueryRow(ctx, `
		SELECT id, username, display_name, bio
		FROM users
		WHERE username = $1 AND status = 'active'`, username,
	).Scan(&p.ID, &p.Username, &p.DisplayName, &p.Bio)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return api.ArtistProfile{}, auth.ErrNotFound
		}
		return api.ArtistProfile{}, fmt.Errorf("select artist: %w", err)
	}

	rows, err := s.pool.Query(ctx, `
		SELECT id, creator_id, title, slug, description, COALESCE(cover_key, ''), genre, tags,
		       release_date, status, allow_downloads, created_at, updated_at
		FROM mixtapes
		WHERE creator_id = $1 AND status = 'published'
		ORDER BY created_at DESC`, p.ID)
	if err != nil {
		return api.ArtistProfile{}, fmt.Errorf("list artist mixtapes: %w", err)
	}
	defer rows.Close()

	p.Mixtapes = []mixtape.Mixtape{}
	for rows.Next() {
		var m mixtape.Mixtape
		m.CreatorUsername = p.Username
		if err := rows.Scan(
			&m.ID, &m.CreatorID, &m.Title, &m.Slug, &m.Description, &m.CoverKey, &m.Genre, &m.Tags,
			&m.ReleaseDate, &m.Status, &m.AllowDownloads, &m.CreatedAt, &m.UpdatedAt,
		); err != nil {
			return api.ArtistProfile{}, fmt.Errorf("scan artist mixtape: %w", err)
		}
		p.Mixtapes = append(p.Mixtapes, m)
	}
	p.MixtapeCount = len(p.Mixtapes)

	tRows, err := s.pool.Query(ctx, `
		SELECT t.id, t.mixtape_id, m.title, t.title, t.duration_ms,
		       COALESCE((SELECT SUM(d.stream_count) FROM daily_stream_stats d WHERE d.track_id = t.id AND d.model_id = NULLIF($2, '')::uuid), 0) AS streams
		FROM tracks t
		JOIN mixtapes m ON m.id = t.mixtape_id
		WHERE m.creator_id = $1 AND m.status = 'published' AND t.status = 'ready'
		ORDER BY streams DESC, t.created_at DESC
		LIMIT 10`, p.ID, activeModelID)
	if err != nil {
		return api.ArtistProfile{}, fmt.Errorf("list popular tracks: %w", err)
	}
	defer tRows.Close()

	p.PopularTracks = []api.PopularTrack{}
	for tRows.Next() {
		var pt api.PopularTrack
		if err := tRows.Scan(&pt.ID, &pt.MixtapeID, &pt.MixtapeTitle, &pt.Title, &pt.DurationMS, &pt.Streams); err != nil {
			return api.ArtistProfile{}, fmt.Errorf("scan popular track: %w", err)
		}
		p.TotalStreams += pt.Streams
		p.PopularTracks = append(p.PopularTracks, pt)
	}
	return p, tRows.Err()
}

func (s *PostgresStore) CreateStreamModel(ctx context.Context, spec streamcount.ModelSpec) (streamcount.ModelSpec, error) {
	const q = `
		INSERT INTO stream_models (name, version, mode, config)
		VALUES ($1, $2, $3, $4)
		RETURNING id`
	if err := s.pool.QueryRow(ctx, q, spec.Name, spec.Version, string(spec.Mode), spec.Config).Scan(&spec.ID); err != nil {
		return streamcount.ModelSpec{}, fmt.Errorf("insert stream model: %w", err)
	}
	return spec, nil
}

func (s *PostgresStore) GetStreamModel(ctx context.Context, id string) (streamcount.ModelSpec, error) {
	const q = `SELECT id, name, version, mode, config FROM stream_models WHERE id = $1`
	var m streamcount.ModelSpec
	if err := s.pool.QueryRow(ctx, q, id).Scan(&m.ID, &m.Name, &m.Version, &m.Mode, &m.Config); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return streamcount.ModelSpec{}, mixtape.ErrNotFound
		}
		return streamcount.ModelSpec{}, fmt.Errorf("select stream model: %w", err)
	}
	return m, nil
}

func (s *PostgresStore) ListPlaybackEvents(ctx context.Context) ([]streamcount.PlaybackEvent, error) {
	const q = `
		SELECT session_id, track_id, COALESCE(user_id::text, ''), ip_hash, event_type,
		       position_ms, played_delta_ms, occurred_at
		FROM playback_events
		ORDER BY occurred_at ASC, id ASC`

	rows, err := s.pool.Query(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("list playback events: %w", err)
	}
	defer rows.Close()

	var events []streamcount.PlaybackEvent
	for rows.Next() {
		var ev streamcount.PlaybackEvent
		if err := rows.Scan(
			&ev.SessionID, &ev.TrackID, &ev.UserID, &ev.IPHash, &ev.EventType,
			&ev.PositionMS, &ev.PlayedDeltaMS, &ev.OccurredAt,
		); err != nil {
			return nil, fmt.Errorf("scan playback event: %w", err)
		}
		events = append(events, ev)
	}
	return events, rows.Err()
}

func (s *PostgresStore) GetAdminOverview(ctx context.Context, activeModelID string, windowDays int) (api.AdminOverview, error) {
	res := api.AdminOverview{
		WindowDays:    windowDays,
		ActiveModelID: activeModelID,
		Models:        []api.AdminModelComparison{},
		TopMixtapes:   []api.TopMixtapeStat{},
	}

	_ = s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM mixtapes WHERE status = 'published'`).Scan(&res.TotalMixtapes)
	_ = s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM users WHERE role = 'listener'`).Scan(&res.ListenersCount)
	_ = s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM users WHERE role IN ('artist', 'admin')`).Scan(&res.ArtistsCount)
	_ = s.pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM download_events
		WHERE ($1 <= 0 OR created_at >= now() - make_interval(days => $1))`, windowDays,
	).Scan(&res.TotalDownloads)

	mRows, err := s.pool.Query(ctx, `
		SELECT sm.id, sm.name, sm.version, sm.mode, sm.config,
		       COALESCE((
		           SELECT SUM(d.stream_count)
		           FROM daily_stream_stats d
		           WHERE d.model_id = sm.id
		             AND ($1 <= 0 OR d.date >= CURRENT_DATE - ($1::int))
		       ), 0) AS total_streams
		FROM stream_models sm
		ORDER BY sm.created_at ASC`, windowDays)
	if err != nil {
		return api.AdminOverview{}, fmt.Errorf("query model comparisons: %w", err)
	}
	defer mRows.Close()

	for mRows.Next() {
		var mc api.AdminModelComparison
		if err := mRows.Scan(&mc.ID, &mc.Name, &mc.Version, &mc.Mode, &mc.Config, &mc.TotalStreams); err != nil {
			return api.AdminOverview{}, fmt.Errorf("scan model comparison: %w", err)
		}
		if mc.ID == activeModelID {
			res.TotalStreams = mc.TotalStreams
		}
		res.Models = append(res.Models, mc)
	}
	for i := range res.Models {
		if res.TotalStreams > 0 {
			res.Models[i].DeltaPct = float64(res.Models[i].TotalStreams-res.TotalStreams) * 100.0 / float64(res.TotalStreams)
		}
	}

	topRows, err := s.pool.Query(ctx, `
		SELECT m.id, m.title, u.username,
		       COALESCE((
		           SELECT SUM(d.stream_count)
		           FROM tracks t
		           JOIN daily_stream_stats d ON d.track_id = t.id
		           WHERE t.mixtape_id = m.id
		             AND d.model_id = $1::uuid
		             AND ($2 <= 0 OR d.date >= CURRENT_DATE - ($2::int))
		       ), 0) AS streams,
		       COALESCE((
		           SELECT COUNT(*)
		           FROM download_events de
		           WHERE ((de.target_type = 'mixtape' AND de.target_id = m.id)
		               OR (de.target_type = 'track' AND de.target_id IN (SELECT id FROM tracks WHERE mixtape_id = m.id)))
		             AND ($2 <= 0 OR de.created_at >= now() - make_interval(days => $2))
		       ), 0) AS downloads
		FROM mixtapes m
		JOIN users u ON u.id = m.creator_id
		WHERE m.status = 'published'
		ORDER BY streams DESC, downloads DESC
		LIMIT 10`, activeModelID, windowDays)
	if err != nil {
		return api.AdminOverview{}, fmt.Errorf("query top mixtapes: %w", err)
	}
	defer topRows.Close()

	for topRows.Next() {
		var tm api.TopMixtapeStat
		if err := topRows.Scan(&tm.ID, &tm.Title, &tm.Artist, &tm.Streams, &tm.Downloads); err != nil {
			return api.AdminOverview{}, fmt.Errorf("scan top mixtape: %w", err)
		}
		res.TopMixtapes = append(res.TopMixtapes, tm)
	}
	return res, topRows.Err()
}

func (s *PostgresStore) CreateTrack(ctx context.Context, t mixtape.Track) (mixtape.Track, error) {
	const q = `
		INSERT INTO tracks (mixtape_id, title, track_number, featured_artists, lyrics, explicit, allow_download, status)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id, created_at`

	err := s.pool.QueryRow(ctx, q,
		t.MixtapeID, t.Title, t.TrackNumber, t.FeaturedArtists, t.Lyrics, t.Explicit, t.AllowDownload, t.Status,
	).Scan(&t.ID, &t.CreatedAt)
	if err != nil {
		return mixtape.Track{}, fmt.Errorf("insert track: %w", err)
	}
	return t, nil
}

func (s *PostgresStore) GetTrack(ctx context.Context, id string) (mixtape.Track, error) {
	const q = `
		SELECT id, mixtape_id, title, track_number, featured_artists, lyrics, explicit,
		       duration_ms, allow_download, status, COALESCE(raw_storage_key, ''),
		       COALESCE(stream_storage_key, ''), created_at
		FROM tracks
		WHERE id = $1`

	var t mixtape.Track
	err := s.pool.QueryRow(ctx, q, id).Scan(
		&t.ID, &t.MixtapeID, &t.Title, &t.TrackNumber, &t.FeaturedArtists, &t.Lyrics, &t.Explicit,
		&t.DurationMS, &t.AllowDownload, &t.Status, &t.RawStorageKey, &t.StreamKey, &t.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return mixtape.Track{}, mixtape.ErrNotFound
		}
		return mixtape.Track{}, fmt.Errorf("select track: %w", err)
	}
	return t, nil
}

func (s *PostgresStore) MarkTrackProcessing(ctx context.Context, trackID, rawKey string) error {
	const q = `UPDATE tracks SET status = 'processing', raw_storage_key = $1 WHERE id = $2`
	if _, err := s.pool.Exec(ctx, q, rawKey, trackID); err != nil {
		return fmt.Errorf("mark track processing: %w", err)
	}
	return nil
}

func (s *PostgresStore) MarkTrackReady(ctx context.Context, trackID, streamKey string, durationMS int) error {
	const q = `
		UPDATE tracks
		SET status = 'ready', stream_storage_key = $1, duration_ms = $2, raw_storage_key = NULL, error_message = NULL
		WHERE id = $3`
	if _, err := s.pool.Exec(ctx, q, streamKey, durationMS, trackID); err != nil {
		return fmt.Errorf("mark track ready: %w", err)
	}
	return nil
}

func (s *PostgresStore) MarkTrackFailed(ctx context.Context, trackID, reason string) error {
	const q = `UPDATE tracks SET status = 'failed', error_message = $1 WHERE id = $2`
	if _, err := s.pool.Exec(ctx, q, reason, trackID); err != nil {
		return fmt.Errorf("mark track failed: %w", err)
	}
	return nil
}

func (s *PostgresStore) RecordDownload(ctx context.Context, targetType, targetID, userID, ipHash string) error {
	const q = `
		INSERT INTO download_events (target_type, target_id, user_id, ip_hash)
		VALUES ($1, $2, NULLIF($3, '')::uuid, $4)`
	if _, err := s.pool.Exec(ctx, q, targetType, targetID, userID, ipHash); err != nil {
		return fmt.Errorf("insert download event: %w", err)
	}
	return nil
}

func (s *PostgresStore) InsertPlaybackEvent(ctx context.Context, ev streamcount.PlaybackEvent) error {
	const q = `
		INSERT INTO playback_events (session_id, track_id, user_id, ip_hash, event_type, position_ms, played_delta_ms, occurred_at)
		VALUES ($1, $2, NULLIF($3, '')::uuid, $4, $5, $6, $7, $8)`
	if _, err := s.pool.Exec(ctx, q,
		ev.SessionID, ev.TrackID, ev.UserID, ev.IPHash, string(ev.EventType), ev.PositionMS, ev.PlayedDeltaMS, ev.OccurredAt,
	); err != nil {
		return fmt.Errorf("insert playback event: %w", err)
	}
	return nil
}

func (s *PostgresStore) RecordAttribution(ctx context.Context, attr streamcount.Attribution) (bool, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return false, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	const insertLedger = `
		INSERT INTO counted_streams (model_id, track_id, session_id, user_id, ip_hash, counted_at)
		VALUES ($1, $2, $3, NULLIF($4, '')::uuid, $5, $6)
		ON CONFLICT (model_id, track_id, session_id) DO NOTHING`

	tag, err := tx.Exec(ctx, insertLedger,
		attr.ModelID, attr.TrackID, attr.SessionID, attr.UserID, attr.IPHash, attr.CountedAt,
	)
	if err != nil {
		return false, fmt.Errorf("insert counted stream: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return false, nil
	}

	const upsertDaily = `
		INSERT INTO daily_stream_stats (model_id, track_id, date, stream_count)
		VALUES ($1, $2, $3::date, 1)
		ON CONFLICT (model_id, track_id, date)
		DO UPDATE SET stream_count = daily_stream_stats.stream_count + 1`

	if _, err := tx.Exec(ctx, upsertDaily, attr.ModelID, attr.TrackID, attr.CountedAt.UTC().Format(time.DateOnly)); err != nil {
		return false, fmt.Errorf("upsert daily stream stats: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return false, fmt.Errorf("commit stream attribution: %w", err)
	}
	return true, nil
}

func (s *PostgresStore) ListStreamModels(ctx context.Context) ([]streamcount.ModelSpec, error) {
	const q = `SELECT id, name, version, mode, config FROM stream_models ORDER BY created_at ASC`
	rows, err := s.pool.Query(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("list stream models: %w", err)
	}
	defer rows.Close()

	var models []streamcount.ModelSpec
	for rows.Next() {
		var m streamcount.ModelSpec
		if err := rows.Scan(&m.ID, &m.Name, &m.Version, &m.Mode, &m.Config); err != nil {
			return nil, fmt.Errorf("scan stream model: %w", err)
		}
		models = append(models, m)
	}
	return models, rows.Err()
}

func (s *PostgresStore) PromoteStreamModel(ctx context.Context, modelID string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin promote tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `UPDATE stream_models SET mode = 'shadow' WHERE mode = 'active'`); err != nil {
		return fmt.Errorf("demote active model: %w", err)
	}
	tag, err := tx.Exec(ctx, `UPDATE stream_models SET mode = 'active' WHERE id = $1`, modelID)
	if err != nil {
		return fmt.Errorf("activate model %s: %w", modelID, err)
	}
	if tag.RowsAffected() == 0 {
		return mixtape.ErrNotFound
	}
	return tx.Commit(ctx)
}

func (s *PostgresStore) GetMixtapeAnalytics(ctx context.Context, mixtapeID, modelID string, windowDays int) (streamcount.MixtapeAnalytics, error) {
	const q = `
		SELECT
			t.id,
			t.title,
			COALESCE((
				SELECT SUM(d.stream_count)
				FROM daily_stream_stats d
				WHERE d.track_id = t.id
				  AND d.model_id = $2
				  AND ($3 <= 0 OR d.date >= CURRENT_DATE - ($3::int))
			), 0) AS streams,
			COALESCE((
				SELECT COUNT(*)
				FROM download_events de
				WHERE de.target_type = 'track'
				  AND de.target_id = t.id
				  AND ($3 <= 0 OR de.created_at >= now() - make_interval(days => $3))
			), 0) AS downloads,
			COALESCE((
				SELECT COUNT(*)
				FROM likes l
				WHERE l.target_type = 'track'
				  AND l.target_id = t.id
			), 0) AS likes
		FROM tracks t
		WHERE t.mixtape_id = $1
		ORDER BY t.track_number ASC`

	rows, err := s.pool.Query(ctx, q, mixtapeID, modelID, windowDays)
	if err != nil {
		return streamcount.MixtapeAnalytics{}, fmt.Errorf("query mixtape analytics: %w", err)
	}
	defer rows.Close()

	res := streamcount.MixtapeAnalytics{
		MixtapeID:  mixtapeID,
		ModelID:    modelID,
		WindowDays: windowDays,
		Tracks:     []streamcount.TrackStats{},
	}
	for rows.Next() {
		var ts streamcount.TrackStats
		if err := rows.Scan(&ts.TrackID, &ts.Title, &ts.Streams, &ts.Downloads, &ts.Likes); err != nil {
			return streamcount.MixtapeAnalytics{}, fmt.Errorf("scan track stats: %w", err)
		}
		res.TotalStreams += ts.Streams
		res.TotalDownloads += ts.Downloads
		res.TotalLikes += ts.Likes
		res.Tracks = append(res.Tracks, ts)
	}
	return res, rows.Err()
}
