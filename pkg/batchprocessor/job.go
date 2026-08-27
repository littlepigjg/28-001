package batchprocessor

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"sync"
	"time"
)

type JobStatus string

const (
	JobStatusPending   JobStatus = "pending"
	JobStatusRunning   JobStatus = "running"
	JobStatusCompleted JobStatus = "completed"
	JobStatusFailed    JobStatus = "failed"
	JobStatusCancelled JobStatus = "cancelled"
)

type BatchJob struct {
	mu            sync.RWMutex
	ID            string
	Name          string
	Status        JobStatus
	TotalRecords  int64
	CompletedRecords int64
	FailedRecords   int64
	SkippedRecords  int64
	StartTime     time.Time
	EndTime       time.Time
	Errors        []JobError
	cancelCh      chan struct{}
	doneCh        chan struct{}
	resultSummary JobResultSummary
}

type JobError struct {
	RecordIndex int64      `json:"record_index"`
	Error       string     `json:"error"`
	Timestamp   time.Time  `json:"timestamp"`
}

type JobResultSummary struct {
	TotalRecords     int64         `json:"total_records"`
	CompletedCount   int64         `json:"completed_count"`
	FailedCount      int64         `json:"failed_count"`
	SkippedCount     int64         `json:"skipped_count"`
	SuccessRate      float64       `json:"success_rate"`
	Duration         time.Duration `json:"duration"`
	ErrorMessage     string        `json:"error_message,omitempty"`
}

func NewBatchJob(name string, totalRecords int64) *BatchJob {
	return &BatchJob{
		ID:           generateJobID(),
		Name:         name,
		Status:       JobStatusPending,
		TotalRecords: totalRecords,
		cancelCh:     make(chan struct{}),
		doneCh:       make(chan struct{}),
	}
}

func (j *BatchJob) Start() error {
	j.mu.Lock()
	defer j.mu.Unlock()

	if j.Status != JobStatusPending && j.Status != JobStatusFailed {
		return fmt.Errorf("job %s cannot start from status %s", j.ID, j.Status)
	}

	j.Status = JobStatusRunning
	j.StartTime = time.Now()
	j.CompletedRecords = 0
	j.FailedRecords = 0
	j.SkippedRecords = 0
	j.Errors = nil
	j.doneCh = make(chan struct{})
	return nil
}

func (j *BatchJob) Complete() {
	j.mu.Lock()
	defer j.mu.Unlock()

	if j.Status != JobStatusRunning {
		return
	}

	j.Status = JobStatusCompleted
	j.EndTime = time.Now()
	j.resultSummary = j.buildSummary()
	close(j.doneCh)
}

func (j *BatchJob) Fail(errMsg string) {
	j.mu.Lock()
	defer j.mu.Unlock()

	if j.Status != JobStatusRunning && j.Status != JobStatusPending {
		return
	}

	j.Status = JobStatusFailed
	j.EndTime = time.Now()
	j.resultSummary = j.buildSummary()
	j.resultSummary.ErrorMessage = errMsg
	close(j.doneCh)
}

func (j *BatchJob) Cancel() {
	j.mu.Lock()
	defer j.mu.Unlock()

	if j.Status == JobStatusCompleted || j.Status == JobStatusCancelled {
		return
	}

	j.Status = JobStatusCancelled
	j.EndTime = time.Now()
	j.resultSummary = j.buildSummary()
	j.resultSummary.ErrorMessage = "job cancelled"

	select {
	case <-j.doneCh:
	default:
		close(j.doneCh)
	}

	select {
	case <-j.cancelCh:
	default:
		close(j.cancelCh)
	}
}

func (j *BatchJob) IncrementCompleted() {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.CompletedRecords++
}

func (j *BatchJob) IncrementFailed() {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.FailedRecords++
}

func (j *BatchJob) IncrementSkipped() {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.SkippedRecords++
}

func (j *BatchJob) AddError(recordIndex int64, err error) {
	j.mu.Lock()
	defer j.mu.Unlock()

	j.Errors = append(j.Errors, JobError{
		RecordIndex: recordIndex,
		Error:       err.Error(),
		Timestamp:   time.Now(),
	})

	if len(j.Errors) > 100 {
		j.Errors = j.Errors[len(j.Errors)-100:]
	}
}

func (j *BatchJob) Done() <-chan struct{} {
	j.mu.RLock()
	defer j.mu.RUnlock()
	return j.doneCh
}

func (j *BatchJob) StatusValue() JobStatus {
	j.mu.RLock()
	defer j.mu.RUnlock()
	return j.Status
}

func (j *BatchJob) Progress() float64 {
	j.mu.RLock()
	defer j.mu.RUnlock()

	if j.TotalRecords == 0 {
		if j.Status == JobStatusCompleted {
			return 100
		}
		return 0
	}

	return float64(j.CompletedRecords) / float64(j.TotalRecords) * 100
}

func (j *BatchJob) Duration() time.Duration {
	j.mu.RLock()
	defer j.mu.RUnlock()

	end := j.EndTime
	if end.IsZero() {
		end = time.Now()
	}

	return end.Sub(j.StartTime)
}

func (j *BatchJob) Summary() JobResultSummary {
	j.mu.RLock()
	defer j.mu.RUnlock()
	return j.resultSummary
}

func (j *BatchJob) ErrorsList() []JobError {
	j.mu.RLock()
	defer j.mu.RUnlock()

	result := make([]JobError, len(j.Errors))
	copy(result, j.Errors)
	return result
}

func (j *BatchJob) Info() map[string]interface{} {
	j.mu.RLock()
	defer j.mu.RUnlock()

	return map[string]interface{}{
		"id":                j.ID,
		"name":              j.Name,
		"status":            string(j.Status),
		"total_records":     j.TotalRecords,
		"completed_records": j.CompletedRecords,
		"failed_records":    j.FailedRecords,
		"skipped_records":   j.SkippedRecords,
		"progress":          float64(j.CompletedRecords) / float64(maxInt64(j.TotalRecords, 1)) * 100,
		"start_time":        j.StartTime,
		"end_time":          j.EndTime,
		"duration":          j.EndTime.Sub(j.StartTime).String(),
		"error_count":       len(j.Errors),
	}
}

func (j *BatchJob) buildSummary() JobResultSummary {
	duration := j.EndTime.Sub(j.StartTime)
	if duration < 0 {
		duration = 0
	}

	successRate := 0.0
	if j.TotalRecords > 0 {
		successRate = float64(j.CompletedRecords) / float64(j.TotalRecords) * 100
	}

	return JobResultSummary{
		TotalRecords:   j.TotalRecords,
		CompletedCount: j.CompletedRecords,
		FailedCount:    j.FailedRecords,
		SkippedCount:   j.SkippedRecords,
		SuccessRate:    successRate,
		Duration:       duration,
	}
}

func generateJobID() string {
	b := make([]byte, 8)
	_, err := rand.Read(b)
	if err != nil {
		return fmt.Sprintf("job-%d", time.Now().UnixNano())
	}
	return "job-" + hex.EncodeToString(b)
}

func maxInt64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}
