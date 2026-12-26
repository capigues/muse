package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/muse/backend/internal/auth"
	"github.com/muse/backend/internal/config"
	"github.com/muse/backend/internal/db"
	"github.com/muse/backend/internal/mixtape"
	"github.com/muse/backend/internal/storage"
	"github.com/muse/backend/internal/streamcount"
)

const (
	audiusBaseURL = "https://api.audius.co/v1"
	maxSeedBytes  = 15 << 20 // cap per-track download for fast demo seeding
)

type audiusTrack struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Genre    string `json:"genre"`
	Duration int    `json:"duration"`
	Artwork  struct {
		Medium string `json:"480x480"`
	} `json:"artwork"`
	User struct {
		Name   string `json:"name"`
		Handle string `json:"handle"`
	} `json:"user"`
}

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	cfg := config.Load()
	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("connect db: %v", err)
	}
	defer pool.Close()

	store := db.NewPostgresStore(pool)
	media := storage.NewLocalStore("./data/media")
	httpClient := &http.Client{Timeout: 25 * time.Second}

	adminUser := ensureUser(ctx, store, "admin@muse.local", "muse_admin", "Muse Admin", "admin", "Platform operator")
	log.Printf("admin ready: email=%s password=password123 username=%s (id=%s)", adminUser.Email, adminUser.Username, adminUser.ID)

	models, err := store.ListStreamModels(ctx)
	if err != nil || len(models) == 0 {
		log.Fatalf("load stream models: %v", err)
	}
	activeModel := models[0]
	for _, m := range models {
		if m.Mode == streamcount.ModeActive {
			activeModel = m
		}
	}

	tracks, err := fetchAudiusTrending(ctx, httpClient, 6)
	if err != nil {
		log.Printf("audius unavailable (%v); using offline ffmpeg fallback tracks", err)
	}

	tapes := []struct {
		username    string
		displayName string
		bio         string
		title       string
		genre       string
		desc        string
		tracks      []audiusTrack
	}{
		{
			username:    "dj_muse",
			displayName: "DJ Muse",
			bio:         "Late-night tape curator. Analog dubs & basement beats.",
			title:       "Late Night Tape Vol. 4",
			genre:       "hip-hop",
			desc:        "Curated open-catalog session from Audius trending cuts.",
			tracks:      sliceSafe(tracks, 0, 3),
		},
		{
			username:    "kairo_fm",
			displayName: "Kairo FM",
			bio:         "Nocturnal electronic & lo-fi transmissions.",
			title:       "TDK Chrome Sessions",
			genre:       "electronic",
			desc:        "High-bias dubs recorded for continuous playback.",
			tracks:      sliceSafe(tracks, 3, 6),
		},
	}

	for _, spec := range tapes {
		artist := ensureUser(ctx, store, spec.username+"@muse.local", spec.username, spec.displayName, "artist", spec.bio)

		existing, _ := store.ListMixtapesByCreator(ctx, artist.ID)
		if len(existing) > 0 {
			log.Printf("skipping %s (already has %d mixtape(s))", artist.Username, len(existing))
			continue
		}

		m, err := store.CreateMixtape(ctx, mixtape.Mixtape{
			CreatorID:      artist.ID,
			Title:          spec.title,
			Slug:           strings.ToLower(strings.ReplaceAll(spec.title, " ", "-")) + "-" + uuid.NewString()[:6],
			Description:    spec.desc,
			Genre:          spec.genre,
			Tags:           []string{spec.genre, "audius", "demo"},
			Status:         "published",
			AllowDownloads: true,
		})
		if err != nil {
			log.Fatalf("create mixtape %s: %v", spec.title, err)
		}

		// Download cover artwork from the first Audius track if available.
		if len(spec.tracks) > 0 && spec.tracks[0].Artwork.Medium != "" {
			if coverKey, err := downloadCover(ctx, httpClient, media, m.ID, spec.tracks[0].Artwork.Medium); err == nil {
				_ = store.UpdateMixtapeCover(ctx, m.ID, coverKey)
			}
		}

		if len(spec.tracks) == 0 {
			spec.tracks = []audiusTrack{
				{Title: "Intro (Tape Hiss)", Duration: 15},
				{Title: "Corner Store Blues", Duration: 15},
				{Title: "4AM Loop", Duration: 15},
			}
		}

		for i, at := range spec.tracks {
			tr, err := store.CreateTrack(ctx, mixtape.Track{
				MixtapeID:       m.ID,
				Title:           at.Title,
				TrackNumber:     i + 1,
				FeaturedArtists: at.User.Name,
				Lyrics:          fmt.Sprintf("[Verse 1]\nLate night static on the TDK deck\nTrack %02d — %s\nSpinning through the city till the sun comes up.", i+1, at.Title),
				AllowDownload:   true,
				Status:          "processing",
			})
			if err != nil {
				log.Fatalf("create track: %v", err)
			}

			streamKey := fmt.Sprintf("streams/%s.mp3", tr.ID)
			durMS := at.Duration * 1000
			if durMS <= 0 {
				durMS = 15000
			}

			downloaded := false
			if at.ID != "" {
				if err := downloadAudiusMP3(ctx, httpClient, media, streamKey, at.ID); err == nil {
					downloaded = true
				}
			}
			if !downloaded {
				if err := synthesizeDemoMP3(ctx, media, streamKey, 220+i*55); err != nil {
					log.Fatalf("synthesize fallback audio: %v", err)
				}
				durMS = 15000
			}

			if err := store.MarkTrackReady(ctx, tr.ID, streamKey, durMS); err != nil {
				log.Fatalf("mark track ready: %v", err)
			}
			seedTelemetry(ctx, store, activeModel, tr.ID, 6+i*3)
			log.Printf("seeded track %02d: %q (%s)", i+1, tr.Title, streamKey)
		}
	}

	log.Println("seed complete!")
}

func ensureUser(ctx context.Context, store *db.PostgresStore, email, username, displayName, role, bio string) auth.User {
	if existing, err := store.GetUserByEmail(ctx, email); err == nil {
		return existing
	}
	hash, err := auth.HashPassword("password123")
	if err != nil {
		log.Fatalf("hash password: %v", err)
	}
	u, err := store.CreateUser(ctx, auth.User{
		Email:        email,
		PasswordHash: hash,
		Username:     username,
		DisplayName:  displayName,
		Role:         role,
		Status:       "active",
	})
	if err != nil && !errors.Is(err, auth.ErrDuplicateUser) {
		log.Fatalf("create user %s: %v", email, err)
	}
	_, _ = store.UpdateUserProfile(ctx, u.ID, displayName, bio)
	return u
}

func fetchAudiusTrending(ctx context.Context, client *http.Client, limit int) ([]audiusTrack, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("%s/tracks/trending?limit=%d", audiusBaseURL, limit), nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("audius status %d", resp.StatusCode)
	}
	var payload struct {
		Data []audiusTrack `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return nil, err
	}
	return payload.Data, nil
}

func downloadAudiusMP3(ctx context.Context, client *http.Client, media *storage.LocalStore, key, audiusID string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("%s/tracks/%s/stream", audiusBaseURL, audiusID), nil)
	if err != nil {
		return err
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("stream status %d", resp.StatusCode)
	}
	_, err = media.Put(ctx, key, "audio/mpeg", io.LimitReader(resp.Body, maxSeedBytes))
	return err
}

func downloadCover(ctx context.Context, client *http.Client, media *storage.LocalStore, mixtapeID, url string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("cover status %d", resp.StatusCode)
	}
	format, stream, err := mixtape.SniffImage(resp.Body)
	if err != nil {
		return "", err
	}
	key := fmt.Sprintf("covers/%s%s", mixtapeID, format.Ext)
	_, err = media.Put(ctx, key, format.ContentType, stream)
	return key, err
}

func synthesizeDemoMP3(ctx context.Context, media *storage.LocalStore, key string, freq int) error {
	tmp := filepath.Join(os.TempDir(), uuid.NewString()+".mp3")
	defer func() { _ = os.Remove(tmp) }()

	cmd := exec.CommandContext(ctx, "ffmpeg",
		"-y", "-v", "error",
		"-f", "lavfi", "-i", fmt.Sprintf("sine=frequency=%d:duration=15", freq),
		"-codec:a", "libmp3lame", "-b:a", "128k",
		tmp,
	)
	if err := cmd.Run(); err != nil {
		return err
	}
	f, err := os.Open(tmp)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	_, err = media.Put(ctx, key, "audio/mpeg", f)
	return err
}

// seedTelemetry inserts varied play lengths (20s, 35s, 60s) so shadow-model replays show real deltas.
func seedTelemetry(ctx context.Context, store *db.PostgresStore, activeModel streamcount.ModelSpec, trackID string, sessions int) {
	eval, err := streamcount.NewThresholdEvaluator(activeModel.Config)
	if err != nil {
		return
	}
	deltas := []int{20000, 35000, 60000}
	now := time.Now().UTC()

	for i := 0; i < sessions; i++ {
		ev := streamcount.PlaybackEvent{
			SessionID:     uuid.NewString(),
			TrackID:       trackID,
			IPHash:        fmt.Sprintf("seed-ip-%d", i),
			EventType:     streamcount.EventHeartbeat,
			PositionMS:    deltas[i%len(deltas)],
			PlayedDeltaMS: deltas[i%len(deltas)],
			OccurredAt:    now.Add(-time.Duration(i*3) * time.Hour),
		}
		_ = store.InsertPlaybackEvent(ctx, ev)
		if ok, _ := eval.Evaluate(ctx, ev); ok {
			_, _ = store.RecordAttribution(ctx, streamcount.Attribution{
				ModelID:   activeModel.ID,
				TrackID:   trackID,
				SessionID: ev.SessionID,
				IPHash:    ev.IPHash,
				CountedAt: ev.OccurredAt,
			})
		}
	}
}

func sliceSafe(in []audiusTrack, start, end int) []audiusTrack {
	if start >= len(in) {
		return nil
	}
	if end > len(in) {
		end = len(in)
	}
	return in[start:end]
}
