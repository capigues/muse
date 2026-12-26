package storage

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"
)

// LocalStore streams objects to/from disk for local development.
// Production swaps this for an S3/R2 implementation.
type LocalStore struct {
	rootDir string
}

func NewLocalStore(rootDir string) *LocalStore {
	return &LocalStore{rootDir: rootDir}
}

func (s *LocalStore) Put(_ context.Context, key, _ string, r io.Reader) (int64, error) {
	dst := s.pathFor(key)
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return 0, fmt.Errorf("mkdir %s: %w", dst, err)
	}

	f, err := os.Create(dst)
	if err != nil {
		return 0, fmt.Errorf("create %s: %w", dst, err)
	}
	defer func() { _ = f.Close() }()

	n, err := io.Copy(f, r)
	if err != nil {
		_ = os.Remove(dst)
		return 0, fmt.Errorf("write %s: %w", dst, err)
	}
	return n, nil
}

func (s *LocalStore) Open(_ context.Context, key string) (io.ReadSeekCloser, time.Time, error) {
	f, err := os.Open(s.pathFor(key))
	if err != nil {
		return nil, time.Time{}, fmt.Errorf("open %s: %w", key, err)
	}
	info, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, time.Time{}, fmt.Errorf("stat %s: %w", key, err)
	}
	return f, info.ModTime(), nil
}

func (s *LocalStore) Delete(_ context.Context, key string) error {
	if err := os.Remove(s.pathFor(key)); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("delete %s: %w", key, err)
	}
	return nil
}

func (s *LocalStore) pathFor(key string) string {
	return filepath.Join(s.rootDir, filepath.FromSlash(key))
}
