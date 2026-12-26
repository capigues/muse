package mixtape

import (
	"context"
	"errors"
	"io"
	"time"
)

const (
	MaxTrackBytes int64 = 100 << 20 // 100 MB
	MaxCoverBytes int64 = 10 << 20  // 10 MB
)

var (
	ErrNotFound         = errors.New("mixtape not found")
	ErrForbidden        = errors.New("forbidden")
	ErrValidation       = errors.New("validation failed")
	ErrUnsupportedMedia = errors.New("unsupported media type")
	ErrFileTooLarge     = errors.New("file exceeds size limit")
)

type Mixtape struct {
	ID              string     `json:"id"`
	CreatorID       string     `json:"creator_id"`
	CreatorUsername string     `json:"creator_username,omitempty"`
	Title           string     `json:"title"`
	Slug            string     `json:"slug"`
	Description     string     `json:"description"`
	CoverKey        string     `json:"cover_key,omitempty"`
	Genre           string     `json:"genre"`
	Tags            []string   `json:"tags"`
	ReleaseDate     *time.Time `json:"release_date,omitempty"`
	Status          string     `json:"status"`
	AllowDownloads  bool       `json:"allow_downloads"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

type Track struct {
	ID              string    `json:"id"`
	MixtapeID       string    `json:"mixtape_id"`
	Title           string    `json:"title"`
	TrackNumber     int       `json:"track_number"`
	FeaturedArtists string    `json:"featured_artists"`
	Lyrics          string    `json:"lyrics"`
	Explicit        bool      `json:"explicit"`
	DurationMS      int       `json:"duration_ms"`
	AllowDownload   bool      `json:"allow_download"`
	Status          string    `json:"status"`
	RawStorageKey   string    `json:"-"`
	StreamKey       string    `json:"stream_key,omitempty"`
	CreatedAt       time.Time `json:"created_at"`
}

type CreateMixtapeInput struct {
	CreatorID      string
	Title          string
	Description    string
	Genre          string
	Tags           []string
	AllowDownloads bool
}

type UploadTrackInput struct {
	CreatorID       string
	MixtapeID       string
	Title           string
	TrackNumber     int
	FeaturedArtists string
	Lyrics          string
	Explicit        bool
	AllowDownload   bool
	Body            io.Reader
}

type ListFilter struct {
	Genre         string
	Query         string
	Sort          string // "latest" | "trending"
	ActiveModelID string
	Limit         int
}

type Repository interface {
	CreateMixtape(ctx context.Context, m Mixtape) (Mixtape, error)
	GetMixtape(ctx context.Context, id string) (Mixtape, error)
	ListPublished(ctx context.Context, filter ListFilter) ([]Mixtape, error)
	UpdateMixtapeStatus(ctx context.Context, id, status string) error
	UpdateMixtapeCover(ctx context.Context, id, coverKey string) error
	CreateTrack(ctx context.Context, t Track) (Track, error)
	MarkTrackProcessing(ctx context.Context, trackID, rawKey string) error
	MarkTrackFailed(ctx context.Context, trackID, reason string) error
}

type ObjectStorage interface {
	Put(ctx context.Context, key string, contentType string, r io.Reader) (int64, error)
}

type TranscodeQueue interface {
	EnqueueTranscode(ctx context.Context, trackID, rawKey string) error
}
