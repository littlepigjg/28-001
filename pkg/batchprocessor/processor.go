package batchprocessor

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"time"
)

type RecordHandler func(record interface{}) (interface{}, error)

type ProgressCallback func(progress ProgressInfo)

type ProgressInfo struct {
	Total      int64
	Completed  int64
	Failed     int64
	Skipped    int64
	Percentage float64
	JobID      string
	Timestamp  time.Time
}

type BatchProcessor struct {
	mu              sync.RWMutex
	workers         int
	recordHandler   RecordHandler
	progressCallback ProgressCallback
	jobRegistry     map[string]*BatchJob
	defaultTimeout  time.Duration
	closed          bool
}

type ProcessResult struct {
	Index   int64
	Output  interface{}
	Error   error
	Skipped bool
}

func NewBatchProcessor(workers int, handler RecordHandler) *BatchProcessor {
	if workers <= 0 {
		workers = 1
	}

	return &BatchProcessor{
		workers:       workers,
		recordHandler: handler,
		jobRegistry:   make(map[string]*BatchJob),
		defaultTimeout: 30 * time.Second,
	}
}

func (bp *BatchProcessor) SetProgressCallback(cb ProgressCallback) {
	bp.mu.Lock()
	defer bp.mu.Unlock()
	bp.progressCallback = cb
}

func (bp *BatchProcessor) SetDefaultTimeout(d time.Duration) {
	bp.mu.Lock()
	defer bp.mu.Unlock()
	bp.defaultTimeout = d
}

func (bp *BatchProcessor) CreateJob(name string, totalRecords int64) *BatchJob {
	bp.mu.Lock()
	defer bp.mu.Unlock()

	job := NewBatchJob(name, totalRecords)
	bp.jobRegistry[job.ID] = job
	return job
}

func (bp *BatchProcessor) GetJob(id string) (*BatchJob, error) {
	bp.mu.RLock()
	defer bp.mu.RUnlock()

	job, ok := bp.jobRegistry[id]
	if !ok {
		return nil, fmt.Errorf("processor: job %s not found", id)
	}
	return job, nil
}

func (bp *BatchProcessor) ListJobs() []*BatchJob {
	bp.mu.RLock()
	defer bp.mu.RUnlock()

	jobs := make([]*BatchJob, 0, len(bp.jobRegistry))
	for _, job := range bp.jobRegistry {
		jobs = append(jobs, job)
	}
	return jobs
}

func (bp *BatchProcessor) RemoveJob(id string) error {
	bp.mu.Lock()
	defer bp.mu.Unlock()

	if _, ok := bp.jobRegistry[id]; !ok {
		return fmt.Errorf("processor: job %s not found", id)
	}
	delete(bp.jobRegistry, id)
	return nil
}

func (bp *BatchProcessor) Process(ctx context.Context, records []interface{}, job *BatchJob) ([]ProcessResult, error) {
	if bp.recordHandler == nil {
		return nil, fmt.Errorf("processor: no handler set")
	}

	if job == nil {
		job = bp.CreateJob("unnamed_batch", int64(len(records)))
	}

	if err := job.Start(); err != nil {
		return nil, fmt.Errorf("processor: start job: %w", err)
	}

	results := make([]ProcessResult, len(records))
	var completed int64
	var failed int64
	var skipped int64

	recordCh := make(chan int, len(records))
	resultCh := make(chan ProcessResult, len(records))

	var wg sync.WaitGroup

	for i := 0; i < bp.workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			bp.workerLoop(ctx, records, recordCh, resultCh)
		}()
	}

	go func() {
		for i := range records {
			select {
			case recordCh <- i:
			case <-ctx.Done():
				return
			case <-job.Done():
				return
			}
		}
		close(recordCh)
	}()

	go func() {
		wg.Wait()
		close(resultCh)
	}()

	for result := range resultCh {
		results[result.Index] = result
		job.IncrementCompleted()

		if result.Error != nil {
			atomic.AddInt64(&failed, 1)
			job.IncrementFailed()
		} else if result.Skipped {
			atomic.AddInt64(&skipped, 1)
			job.IncrementSkipped()
		}

		atomic.AddInt64(&completed, 1)

		if bp.progressCallback != nil {
			progress := ProgressInfo{
				Total:      job.TotalRecords,
				Completed:  completed,
				Failed:     failed,
				Skipped:    skipped,
				Percentage: float64(completed) / float64(job.TotalRecords) * 100,
				JobID:      job.ID,
				Timestamp:  time.Now(),
			}
			if job.TotalRecords == 0 {
				progress.Percentage = 100
			}
			bp.progressCallback(progress)
		}
	}

	if ctx.Err() != nil {
		job.Cancel()
		return results, ctx.Err()
	}

	job.Complete()
	return results, nil
}

func (bp *BatchProcessor) ProcessWithTimeout(ctx context.Context, records []interface{}, job *BatchJob, timeout time.Duration) ([]ProcessResult, error) {
	if timeout <= 0 {
		timeout = bp.defaultTimeout
	}

	timeoutCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	return bp.Process(timeoutCtx, records, job)
}

func (bp *BatchProcessor) ProcessWithCancel(records []interface{}, job *BatchJob) ([]ProcessResult, error) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	return bp.Process(ctx, records, job)
}

func (bp *BatchProcessor) Close() error {
	bp.mu.Lock()
	defer bp.mu.Unlock()

	if bp.closed {
		return nil
	}
	bp.closed = true

	for _, job := range bp.jobRegistry {
		job.Cancel()
	}
	bp.jobRegistry = make(map[string]*BatchJob)

	return nil
}

func (bp *BatchProcessor) workerLoop(ctx context.Context, records []interface{}, recordCh <-chan int, resultCh chan<- ProcessResult) {
	for idx := range recordCh {
		select {
		case <-ctx.Done():
			resultCh <- ProcessResult{Index: int64(idx), Error: ctx.Err()}
			return
		default:
		}

		select {
		case <-ctx.Done():
			resultCh <- ProcessResult{Index: int64(idx), Error: ctx.Err()}
			return
		default:
		}

		output, err := bp.recordHandler(records[idx])
		result := ProcessResult{
			Index:  int64(idx),
			Output: output,
			Error:  err,
		}
		if err == nil && output == nil {
			result.Skipped = true
		}

		select {
		case resultCh <- result:
		case <-ctx.Done():
			return
		}
	}
}

type BatchProcessorConfig struct {
	Workers         int           `json:"workers"`
	DefaultTimeout  time.Duration `json:"default_timeout"`
	MaxRetries      int           `json:"max_retries"`
	RetryDelay      time.Duration `json:"retry_delay"`
	ProgressEnabled bool          `json:"progress_enabled"`
}

func DefaultConfig() BatchProcessorConfig {
	return BatchProcessorConfig{
		Workers:         4,
		DefaultTimeout:  30 * time.Second,
		MaxRetries:      2,
		RetryDelay:      500 * time.Millisecond,
		ProgressEnabled: true,
	}
}
