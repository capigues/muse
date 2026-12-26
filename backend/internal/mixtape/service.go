package mixtape

import (
	"context"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"

	"github.com/google/uuid"
)

var nonAlnum = regexp.MustCompile(`[^a-z0-9]+`)

type Service struct {
	repo    Repository
	storage ObjectStorage
	queue   TranscodeQueue
	maxSize int64
}

func NewService(repo Repository, storage ObjectStorage, queue TranscodeQueue) *Service {
	return &Service{
		repo:    repo,
		storage: storage,
		queue:   queue,
		maxSize: MaxTrackBytes,
	}
}

func (s *Service) CreateMixtape(ctx context.Context, in CreateMixtapeInput) (Mixtape, error) {
	title := strings.TrimSpace(in.Title)
	if title == "" || len(title) > 120 {
		return Mixtape{}, fmt.Errorf("%w: title must be 1-120 characters", ErrValidation)
	}

	tags := in.Tags
	if tags == nil {
		tags = []string{}
	}

	created, err := s.repo.CreateMixtape(ctx, Mixtape{
		CreatorID:      in.CreatorID,
		Title:          title,
		Slug:           makeSlug(title),
		Description:    strings.TrimSpace(in.Description),
		Genre:          strings.ToLower(strings.TrimSpace(in.Genre)),
		Tags:           tags,
		Status:         "draft",
		AllowDownloads: in.AllowDownloads,
	})
	if err != nil {
		return Mixtape{}, fmt.Errorf("create mixtape: %w", err)
	}
	return created, nil
}

func (s *Service) GetMixtape(ctx context.Context, id string) (Mixtape, error) {
	return s.repo.GetMixtape(ctx, id)
}

func (s *Service) ListPublished(ctx context.Context, filter ListFilter) ([]Mixtape, error) {
	if filter.Limit <= 0 || filter.Limit > 100 {
		filter.Limit = 20
	}
	filter.Genre = strings.ToLower(strings.TrimSpace(filter.Genre))
	filter.Query = strings.TrimSpace(filter.Query)
	if filter.Sort != "trending" {
		filter.Sort = "latest"
	}
	return s.repo.ListPublished(ctx, filter)
}

func (s *Service) PublishMixtape(ctx context.Context, mixtapeID, actorID string) error {
	m, err := s.repo.GetMixtape(ctx, mixtapeID)
	if err != nil {
		return err
	}
	if m.CreatorID != actorID {
		return ErrForbidden
	}
	return s.repo.UpdateMixtapeStatus(ctx, mixtapeID, "published")
}

func (s *Service) UploadTrack(ctx context.Context, in UploadTrackInput) (Track, error) {
	title := strings.TrimSpace(in.Title)
	if title == "" || in.TrackNumber < 1 {
		return Track{}, fmt.Errorf("%w: title and track_number >= 1 required", ErrValidation)
	}

	m, err := s.repo.GetMixtape(ctx, in.MixtapeID)
	if err != nil {
		return Track{}, err
	}
	if m.CreatorID != in.CreatorID {
		return Track{}, ErrForbidden
	}

	format, stream, err := SniffAudio(in.Body)
	if err != nil {
		return Track{}, err
	}

	track, err := s.repo.CreateTrack(ctx, Track{
		MixtapeID:       in.MixtapeID,
		Title:           title,
		TrackNumber:     in.TrackNumber,
		FeaturedArtists: strings.TrimSpace(in.FeaturedArtists),
		Lyrics:          in.Lyrics,
		Explicit:        in.Explicit,
		AllowDownload:   in.AllowDownload,
		Status:          "uploading",
	})
	if err != nil {
		return Track{}, fmt.Errorf("create track record: %w", err)
	}

	rawKey := fmt.Sprintf("raw/%s/%s%s", in.MixtapeID, track.ID, format.Ext)
	limited := newStrictLimitReader(stream, s.maxSize)

	if _, err := s.storage.Put(ctx, rawKey, format.ContentType, limited); err != nil {
		_ = s.repo.MarkTrackFailed(ctx, track.ID, err.Error())
		if errors.Is(err, ErrFileTooLarge) || limited.exceeded {
			return Track{}, ErrFileTooLarge
		}
		return Track{}, fmt.Errorf("store raw audio: %w", err)
	}

	if err := s.repo.MarkTrackProcessing(ctx, track.ID, rawKey); err != nil {
		return Track{}, fmt.Errorf("mark track processing: %w", err)
	}
	if err := s.queue.EnqueueTranscode(ctx, track.ID, rawKey); err != nil {
		return Track{}, fmt.Errorf("enqueue transcode: %w", err)
	}

	track.Status = "processing"
	track.RawStorageKey = rawKey
	return track, nil
}

func (s *Service) UploadCover(ctx context.Context, mixtapeID, actorID string, body io.Reader) (string, error) {
	m, err := s.repo.GetMixtape(ctx, mixtapeID)
	if err != nil {
		return "", err
	}
	if m.CreatorID != actorID {
		return "", ErrForbidden
	}

	format, stream, err := SniffImage(body)
	if err != nil {
		return "", err
	}

	coverKey := fmt.Sprintf("covers/%s%s", mixtapeID, format.Ext)
	limited := newStrictLimitReader(stream, MaxCoverBytes)
	if _, err := s.storage.Put(ctx, coverKey, format.ContentType, limited); err != nil {
		if errors.Is(err, ErrFileTooLarge) || limited.exceeded {
			return "", ErrFileTooLarge
		}
		return "", fmt.Errorf("store cover image: %w", err)
	}

	if err := s.repo.UpdateMixtapeCover(ctx, mixtapeID, coverKey); err != nil {
		return "", fmt.Errorf("update mixtape cover: %w", err)
	}
	return coverKey, nil
}

func makeSlug(title string) string {
	base := nonAlnum.ReplaceAllString(strings.ToLower(title), "-")
	base = strings.Trim(base, "-")
	if base == "" {
		base = "mixtape"
	}
	return base + "-" + uuid.NewString()[:8]
}
