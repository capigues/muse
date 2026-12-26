package worker

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type MediaStore interface {
	Put(ctx context.Context, key, contentType string, r io.Reader) (int64, error)
	Open(ctx context.Context, key string) (io.ReadSeekCloser, time.Time, error)
	Delete(ctx context.Context, key string) error
}

type TrackStateUpdater interface {
	MarkTrackReady(ctx context.Context, trackID, streamKey string, durationMS int) error
	MarkTrackFailed(ctx context.Context, trackID, reason string) error
}

type AudioConverter interface {
	Convert(ctx context.Context, inPath, outPath string) (durationMS int, err error)
}

// FFmpegConverter transcodes uploaded audio into seekable 192kbps MP3 and extracts duration.
type FFmpegConverter struct {
	FFmpegBin  string
	FFprobeBin string
}

func NewFFmpegConverter() *FFmpegConverter {
	return &FFmpegConverter{
		FFmpegBin:  "ffmpeg",
		FFprobeBin: "ffprobe",
	}
}

func (c *FFmpegConverter) Convert(ctx context.Context, inPath, outPath string) (int, error) {
	cmd := exec.CommandContext(ctx, c.FFmpegBin,
		"-y", "-v", "error",
		"-i", inPath,
		"-vn",
		"-codec:a", "libmp3lame",
		"-b:a", "192k",
		outPath,
	)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return 0, fmt.Errorf("ffmpeg failed: %w (%s)", err, strings.TrimSpace(stderr.String()))
	}

	return c.probeDurationMS(ctx, outPath)
}

func (c *FFmpegConverter) probeDurationMS(ctx context.Context, path string) (int, error) {
	cmd := exec.CommandContext(ctx, c.FFprobeBin,
		"-v", "error",
		"-show_entries", "format=duration",
		"-of", "default=noprint_wrappers=1:nokey=1",
		path,
	)
	out, err := cmd.Output()
	if err != nil {
		return 0, fmt.Errorf("ffprobe duration: %w", err)
	}
	secs, err := strconv.ParseFloat(strings.TrimSpace(string(out)), 64)
	if err != nil {
		return 0, fmt.Errorf("parse duration %q: %w", strings.TrimSpace(string(out)), err)
	}
	return int(secs * 1000), nil
}

// NewTranscodeProcessor downloads raw audio, converts it, uploads the streamable file,
// deletes the raw file to save storage, and marks the track ready or failed.
func NewTranscodeProcessor(store MediaStore, tracks TrackStateUpdater, conv AudioConverter) ProcessorFunc {
	return func(ctx context.Context, job TranscodeJob) error {
		if err := processTranscode(ctx, store, tracks, conv, job); err != nil {
			_ = tracks.MarkTrackFailed(ctx, job.TrackID, err.Error())
			return err
		}
		return nil
	}
}

func processTranscode(ctx context.Context, store MediaStore, tracks TrackStateUpdater, conv AudioConverter, job TranscodeJob) error {
	tmpDir, err := os.MkdirTemp("", "muse-transcode-*")
	if err != nil {
		return fmt.Errorf("create temp dir: %w", err)
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()

	inPath := filepath.Join(tmpDir, "input"+filepath.Ext(job.RawKey))
	outPath := filepath.Join(tmpDir, "output.mp3")

	rc, _, err := store.Open(ctx, job.RawKey)
	if err != nil {
		return fmt.Errorf("open raw audio: %w", err)
	}
	inFile, err := os.Create(inPath)
	if err != nil {
		_ = rc.Close()
		return fmt.Errorf("create temp input: %w", err)
	}
	_, copyErr := io.Copy(inFile, rc)
	_ = rc.Close()
	_ = inFile.Close()
	if copyErr != nil {
		return fmt.Errorf("copy raw audio: %w", copyErr)
	}

	durationMS, err := conv.Convert(ctx, inPath, outPath)
	if err != nil {
		return err
	}

	outFile, err := os.Open(outPath)
	if err != nil {
		return fmt.Errorf("open transcoded audio: %w", err)
	}
	defer func() { _ = outFile.Close() }()

	streamKey := fmt.Sprintf("streams/%s.mp3", job.TrackID)
	if _, err := store.Put(ctx, streamKey, "audio/mpeg", outFile); err != nil {
		return fmt.Errorf("store transcoded audio: %w", err)
	}

	if err := tracks.MarkTrackReady(ctx, job.TrackID, streamKey, durationMS); err != nil {
		return fmt.Errorf("mark track ready: %w", err)
	}

	// Delete raw upload once the streamable copy is persisted and marked ready.
	_ = store.Delete(ctx, job.RawKey)
	return nil
}
