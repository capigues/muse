package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"github.com/muse/backend/internal/api"
	"github.com/muse/backend/internal/auth"
	"github.com/muse/backend/internal/config"
	"github.com/muse/backend/internal/db"
	"github.com/muse/backend/internal/mixtape"
	"github.com/muse/backend/internal/storage"
	"github.com/muse/backend/internal/streamcount"
	"github.com/muse/backend/internal/worker"
)

const tokenTTL = 7 * 24 * time.Hour

func main() {
	cfg := config.Load()

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("connect database: %v", err)
	}
	defer pool.Close()

	if err := db.Migrate(ctx, pool); err != nil {
		log.Fatalf("migrate database: %v", err)
	}

	store := db.NewPostgresStore(pool)
	tokens := auth.NewTokenManager(cfg.JWTSecret, tokenTTL)
	authSvc := auth.NewService(store, tokens)

	engine, err := loadStreamEngine(ctx, store)
	if err != nil {
		log.Fatalf("init stream engine: %v", err)
	}

	var mediaStore worker.MediaStore = storage.NewLocalStore("./data/media")
	if cfg.StorageDriver == "s3" {
		mediaStore = storage.NewS3Store(storage.S3Config{
			Endpoint:  cfg.S3Endpoint,
			Region:    cfg.S3Region,
			Bucket:    cfg.S3Bucket,
			AccessKey: cfg.S3AccessKey,
			SecretKey: cfg.S3SecretKey,
		})
	}
	processor := worker.NewTranscodeProcessor(mediaStore, store, worker.NewFFmpegConverter())
	transcodePool := worker.NewTranscodePool(2, 64, processor)
	transcodePool.Start(ctx)

	mixtapeSvc := mixtape.NewService(store, mediaStore, transcodePool)

	srv := &http.Server{
		Addr: ":" + cfg.Port,
		Handler: api.NewRouter(api.Deps{
			AuthSvc:      authSvc,
			Tokens:       tokens,
			MixtapeSvc:   mixtapeSvc,
			Media:        mediaStore,
			Telemetry:    store,
			StreamEngine: engine,
		}),
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.Printf("muse backend listening on :%s", cfg.Port)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("server error: %v", err)
		}
	}()

	<-ctx.Done()

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("graceful shutdown failed: %v", err)
	}
	transcodePool.Wait()
}

func loadStreamEngine(ctx context.Context, store *db.PostgresStore) (*streamcount.Engine, error) {
	engine := streamcount.NewEngine(store)
	models, err := store.ListStreamModels(ctx)
	if err != nil {
		return nil, err
	}
	for _, spec := range models {
		if spec.Mode == streamcount.ModeDisabled {
			continue
		}
		eval, err := streamcount.NewThresholdEvaluator(spec.Config)
		if err != nil {
			return nil, err
		}
		if err := engine.Register(spec, eval); err != nil {
			return nil, err
		}
	}
	return engine, nil
}
