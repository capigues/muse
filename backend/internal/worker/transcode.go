package worker

import (
	"context"
	"errors"
	"log"
	"sync"
)

type TranscodeJob struct {
	TrackID string
	RawKey  string
}

type ProcessorFunc func(ctx context.Context, job TranscodeJob) error

// TranscodePool runs bounded background transcode workers with graceful context shutdown.
type TranscodePool struct {
	jobs      chan TranscodeJob
	workers   int
	processor ProcessorFunc
	wg        sync.WaitGroup
}

func NewTranscodePool(workers, queueSize int, processor ProcessorFunc) *TranscodePool {
	return &TranscodePool{
		jobs:      make(chan TranscodeJob, queueSize),
		workers:   workers,
		processor: processor,
	}
}

func (p *TranscodePool) Start(ctx context.Context) {
	for i := 0; i < p.workers; i++ {
		p.wg.Add(1)
		go func() {
			defer p.wg.Done()
			for {
				select {
				case <-ctx.Done():
					return
				case job := <-p.jobs:
					if err := p.processor(ctx, job); err != nil {
						log.Printf("transcode track %s failed: %v", job.TrackID, err)
					}
				}
			}
		}()
	}
}

func (p *TranscodePool) Wait() {
	p.wg.Wait()
}

func (p *TranscodePool) EnqueueTranscode(ctx context.Context, trackID, rawKey string) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case p.jobs <- TranscodeJob{TrackID: trackID, RawKey: rawKey}:
		return nil
	default:
		return errors.New("transcode queue full")
	}
}
