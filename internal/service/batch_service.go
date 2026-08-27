package service

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"privacy-mask/internal/model"
	"privacy-mask/internal/store"
	"privacy-mask/pkg/crypto"
	"privacy-mask/pkg/fileutil"
	"privacy-mask/pkg/keymanager"
	"privacy-mask/pkg/logger"
	"privacy-mask/pkg/masker"
)

type BatchJob struct {
	mu             sync.RWMutex
	ID             string
	Status         string
	TotalRows      int64
	ProcessedRows  int64
	SuccessRows    int64
	FailedRows     int64
	SkippedRows    int64
	StartTime      time.Time
	EndTime        time.Time
	Error          string
	FileID         string
	OutputFormat   string
	ColumnMappings []model.ColumnMapping
	OperationType  string
	cancelCh       chan struct{}
	resultFileID   string
}

type BatchConfig struct {
	WorkerCount  int
	BatchSize    int
	SkipError    bool
	OutputFormat string
	MaxRows      int
}

type BatchResult struct {
	JobID         string
	Status        string
	TotalRows     int64
	ProcessedRows int64
	SuccessRows   int64
	FailedRows    int64
	SkippedRows   int64
	ResultFileID  string
	ErrorMessage  string
	DurationMs    int64
}

type JobStatus struct {
	JobID          string     `json:"jobId"`
	Status         string     `json:"status"`
	Progress       float64    `json:"progress"`
	TotalRows      int64      `json:"totalRows"`
	ProcessedRows  int64      `json:"processedRows"`
	SuccessRows    int64      `json:"successRows"`
	FailedRows     int64      `json:"failedRows"`
	SkippedRows    int64      `json:"skippedRows"`
	ResultFileID   string     `json:"resultFileId,omitempty"`
	ErrorMessage   string     `json:"errorMessage,omitempty"`
	CreatedAt      time.Time  `json:"createdAt"`
	CompletedAt    *time.Time `json:"completedAt,omitempty"`
}

type BatchService struct {
	mu         sync.RWMutex
	masker     masker.Masker
	engine     *crypto.Engine
	keyMgr     keymanager.KeyManager
	fileStore  store.FileStore
	logStore   store.LogStore
	logger     *logger.Logger
	jobs       map[string]*BatchJob
	workerPool chan struct{}
	maxWorkers int
}

func NewBatchService(
	m masker.Masker,
	e *crypto.Engine,
	km keymanager.KeyManager,
	fs store.FileStore,
	ls store.LogStore,
	log *logger.Logger,
	maxWorkers int,
) *BatchService {
	if maxWorkers <= 0 {
		maxWorkers = 4
	}
	return &BatchService{
		masker:     m,
		engine:     e,
		keyMgr:     km,
		fileStore:  fs,
		logStore:   ls,
		logger:     log,
		jobs:       make(map[string]*BatchJob),
		workerPool: make(chan struct{}, maxWorkers),
		maxWorkers: maxWorkers,
	}
}

func (s *BatchService) ProcessFile(ctx context.Context, job *BatchJob, config BatchConfig) (*BatchResult, error) {
	startTime := time.Now()
	opLog := model.NewOperationLog("system", "system", model.OperationBatch)
	defer s.logOperation(opLog, startTime)

	if err := ctx.Err(); err != nil {
		opLog.Complete(0, err)
		return nil, fmt.Errorf("context cancelled: %w", err)
	}

	if config.WorkerCount <= 0 {
		config.WorkerCount = s.maxWorkers
	}
	if config.BatchSize <= 0 {
		config.BatchSize = 100
	}

	s.mu.Lock()
	s.jobs[job.ID] = job
	s.mu.Unlock()

	s.updateJobStatus(job.ID, model.JobStatusProcessing)
	s.setJobStartTime(job.ID, startTime)

	var metadata *model.FileMetadata
	var fileData []byte

	if job.FileID != "" {
		meta, data, err := s.fileStore.GetFile(job.FileID)
		if err != nil {
			s.cleanupJob(job.ID)
			opLog.Complete(0, err)
			return nil, fmt.Errorf("failed to get file: %w", err)
		}
		metadata = meta
		fileData = data
	}

	if metadata == nil {
		s.cleanupJob(job.ID)
		opLog.Complete(0, fmt.Errorf("no file metadata for job"))
		return nil, fmt.Errorf("no file metadata for job")
	}

	records, err := s.readFileRecords(metadata, fileData)
	if err != nil {
		s.cleanupJob(job.ID)
		opLog.Complete(0, err)
		return nil, fmt.Errorf("failed to read file: %w", err)
	}

	totalRows := int64(len(records))
	s.setJobTotal(job.ID, totalRows)

	resultCh := make(chan RowData, config.BatchSize)
	errCh := make(chan error, config.WorkerCount)

	var totalProcessed int64
	var totalSuccess int64
	var totalFailed int64
	var totalSkipped int64

	var wg sync.WaitGroup
	workerCtx, workerCancel := context.WithCancel(ctx)
	defer workerCancel()

	for w := 0; w < config.WorkerCount; w++ {
		wg.Add(1)
		go func(workerID int) {
			defer wg.Done()
			s.workerPool <- struct{}{}
			defer func() { <-s.workerPool }()

			for {
				select {
				case <-workerCtx.Done():
					return
				case <-s.getJobCancelChan(job.ID):
					return
				case row, ok := <-resultCh:
					if !ok {
						return
					}
					processed, err := s.processRow(workerCtx, row, job.ColumnMappings, config.SkipError)
					if err != nil {
						atomic.AddInt64(&totalFailed, 1)
						s.incrementJobFailed(job.ID)
						if !config.SkipError {
							errCh <- err
						}
					} else if processed != nil {
						atomic.AddInt64(&totalSuccess, 1)
						s.incrementJobSuccess(job.ID)
					} else {
						atomic.AddInt64(&totalSkipped, 1)
						s.incrementJobSkipped(job.ID)
					}
					atomic.AddInt64(&totalProcessed, 1)
					s.setJobProgress(job.ID, totalProcessed, totalRows)
				}
			}
		}(w)
	}

	go func() {
		for _, record := range records {
			select {
			case <-workerCtx.Done():
				close(resultCh)
				return
			case <-s.getJobCancelChan(job.ID):
				close(resultCh)
				return
			case resultCh <- record:
			}
		}
		close(resultCh)
	}()

	wg.Wait()
	close(errCh)

	var processErr error
	for e := range errCh {
		if e != nil {
			processErr = e
			break
		}
	}

	endTime := time.Now()
	s.setJobEndTime(job.ID, endTime)

	if processErr != nil {
		s.updateJobStatus(job.ID, model.JobStatusFailed)
		s.setJobError(job.ID, processErr.Error())
		opLog.Complete(int(totalProcessed), processErr)
	} else {
		s.updateJobStatus(job.ID, model.JobStatusCompleted)
		opLog.CompletePartial(int(totalSuccess), int(totalFailed), nil)
	}

	result := &BatchResult{
		JobID:         job.ID,
		Status:        s.getJobStatus(job.ID),
		TotalRows:     totalRows,
		ProcessedRows: totalProcessed,
		SuccessRows:   totalSuccess,
		FailedRows:    totalFailed,
		SkippedRows:   totalSkipped,
		ResultFileID:  s.getJobResultFileID(job.ID),
		ErrorMessage:  s.getJobError(job.ID),
		DurationMs:   endTime.Sub(startTime).Milliseconds(),
	}

	return result, nil
}

func (s *BatchService) PreviewFile(fileID string, limit int) ([]RowData, error) {
	if fileID == "" {
		return nil, fmt.Errorf("file id cannot be empty")
	}

	if limit <= 0 {
		limit = 20
	}

	metadata, data, err := s.fileStore.GetFile(fileID)
	if err != nil {
		return nil, fmt.Errorf("failed to get file: %w", err)
	}

	records, err := s.readFileRecords(metadata, data)
	if err != nil {
		return nil, fmt.Errorf("failed to read file: %w", err)
	}

	if len(records) > limit {
		records = records[:limit]
	}

	return records, nil
}

func (s *BatchService) CreateJob(request model.BatchProcessRequest) (string, error) {
	if request.FileID == "" {
		return "", fmt.Errorf("file id cannot be empty")
	}

	if request.OperationType == "" {
		return "", fmt.Errorf("operation type cannot be empty")
	}

	metadata, err := s.fileStore.GetMetadata(request.FileID)
	if err != nil {
		return "", fmt.Errorf("failed to get file metadata: %w", err)
	}

	jobID := generateBatchJobID()
	job := &BatchJob{
		ID:             jobID,
		Status:         model.JobStatusPending,
		TotalRows:      int64(metadata.RowCount),
		ColumnMappings: request.ColumnMappings,
		OperationType:  request.OperationType,
		FileID:         request.FileID,
		OutputFormat:   request.OutputFormat,
		cancelCh:       make(chan struct{}),
	}

	s.mu.Lock()
	s.jobs[jobID] = job
	s.mu.Unlock()

	s.logger.Infof("batch job created: %s (file: %s, type: %s)", jobID, request.FileID, request.OperationType)
	return jobID, nil
}

func (s *BatchService) GetJobStatus(jobID string) (*JobStatus, error) {
	if jobID == "" {
		return nil, fmt.Errorf("job id cannot be empty")
	}

	s.mu.RLock()
	job, exists := s.jobs[jobID]
	s.mu.RUnlock()

	if !exists {
		return nil, fmt.Errorf("job not found: %s", jobID)
	}

	job.mu.RLock()
	defer job.mu.RUnlock()

	status := &JobStatus{
		JobID:         job.ID,
		Status:        job.Status,
		TotalRows:     job.TotalRows,
		ProcessedRows: job.ProcessedRows,
		SuccessRows:   job.SuccessRows,
		FailedRows:    job.FailedRows,
		SkippedRows:   job.SkippedRows,
		ResultFileID:  job.resultFileID,
		ErrorMessage:  job.Error,
		CreatedAt:     job.StartTime,
	}

	if job.TotalRows > 0 {
		status.Progress = float64(job.ProcessedRows) / float64(job.TotalRows) * 100
		if status.Progress > 100 {
			status.Progress = 100
		}
	}

	if !job.EndTime.IsZero() {
		status.CompletedAt = &job.EndTime
	}

	return status, nil
}

func (s *BatchService) CancelJob(jobID string) error {
	if jobID == "" {
		return fmt.Errorf("job id cannot be empty")
	}

	s.mu.RLock()
	job, exists := s.jobs[jobID]
	s.mu.RUnlock()

	if !exists {
		return fmt.Errorf("job not found: %s", jobID)
	}

	job.mu.Lock()
	defer job.mu.Unlock()

	if job.Status == model.JobStatusCompleted || job.Status == model.JobStatusCancelled {
		return fmt.Errorf("job %s is already %s", jobID, job.Status)
	}

	job.Status = model.JobStatusCancelled
	job.EndTime = time.Now()
	job.Error = "job cancelled by user"

	select {
	case <-job.cancelCh:
	default:
		close(job.cancelCh)
	}

	s.logger.Infof("batch job cancelled: %s", jobID)
	return nil
}

func (s *BatchService) processRow(ctx context.Context, row RowData, mappings []model.ColumnMapping, skipError bool) (*RowData, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	if len(mappings) == 0 {
		return &row, nil
	}

	processed := RowData{
		Headers: row.Headers,
		Values:  make(map[string]string, len(row.Values)),
	}

	for k, v := range row.Values {
		processed.Values[k] = v
	}

	for _, mapping := range mappings {
		if !mapping.Enabled {
			continue
		}

		srcCol := mapping.SourceColumn
		val, exists := row.Values[srcCol]
		if !exists {
			continue
		}

		var processedVal string
		var err error

		switch mapping.OperationType {
		case model.OperationMask:
			processedVal, err = s.processMaskValue(ctx, val, mapping)
		case model.OperationEncrypt:
			processedVal, err = s.processEncryptValue(ctx, val, mapping)
		case model.OperationDecrypt:
			processedVal, err = s.processDecryptValue(ctx, val, mapping)
		default:
			processedVal = val
		}

		if err != nil {
			if skipError {
				return nil, nil
			}
			return nil, err
		}

		targetCol := mapping.TargetColumn
		if targetCol == "" {
			targetCol = srcCol
		}
		processed.Values[targetCol] = processedVal
	}

	return &processed, nil
}

func (s *BatchService) processMaskValue(ctx context.Context, value string, mapping model.ColumnMapping) (string, error) {
	if value == "" {
		return value, nil
	}

	maskType := mapping.MaskType
	if maskType == "" {
		maskType = masker.MaskTypeGeneric
	}

	result, err := s.masker.Mask(value, maskType)
	if err != nil {
		return "", fmt.Errorf("mask failed for %s: %w", value, err)
	}

	return result, nil
}

func (s *BatchService) processEncryptValue(ctx context.Context, value string, mapping model.ColumnMapping) (string, error) {
	if value == "" {
		return value, nil
	}

	if mapping.KeyID == "" {
		return "", fmt.Errorf("key id is required for encryption")
	}

	keyEntry, err := s.keyMgr.LoadKey(mapping.KeyID)
	if err != nil {
		return "", fmt.Errorf("failed to load key: %w", err)
	}

	keyBytes, err := hexDecode(keyEntry.KeyData)
	if err != nil {
		return "", fmt.Errorf("failed to decode key: %w", err)
	}

	algorithm := mapping.Algorithm
	if algorithm == "" {
		algorithm = model.AlgorithmAES256GCM
	}

	engine := s.resolveBatchEngine(algorithm)
	ciphertext, err := engine.Encrypt([]byte(value), keyBytes)
	if err != nil {
		return "", fmt.Errorf("encryption failed: %w", err)
	}

	return ciphertext, nil
}

func (s *BatchService) processDecryptValue(ctx context.Context, value string, mapping model.ColumnMapping) (string, error) {
	if value == "" {
		return value, nil
	}

	if mapping.KeyID == "" {
		return "", fmt.Errorf("key id is required for decryption")
	}

	keyEntry, err := s.keyMgr.LoadKey(mapping.KeyID)
	if err != nil {
		return "", fmt.Errorf("failed to load key: %w", err)
	}

	keyBytes, err := hexDecode(keyEntry.KeyData)
	if err != nil {
		return "", fmt.Errorf("failed to decode key: %w", err)
	}

	algorithm := mapping.Algorithm
	if algorithm == "" {
		algorithm = model.AlgorithmAES256GCM
	}

	engine := s.resolveBatchEngine(algorithm)
	plaintext, err := engine.Decrypt(value, keyBytes)
	if err != nil {
		return "", fmt.Errorf("decryption failed: %w", err)
	}

	return string(plaintext), nil
}

func (s *BatchService) resolveBatchEngine(algorithm string) *crypto.Engine {
	algoLower := strings.ToLower(algorithm)
	switch {
	case strings.Contains(algoLower, "cbc"):
		return crypto.NewCBCEngine()
	case strings.Contains(algoLower, "gcm"):
		return crypto.NewGCMEngine()
	default:
		return s.engine
	}
}

func (s *BatchService) readFileRecords(metadata *model.FileMetadata, data []byte) ([]RowData, error) {
	if metadata == nil {
		return nil, fmt.Errorf("metadata cannot be nil")
	}

	ext := strings.ToLower(filepath.Ext(metadata.Name))
	format := metadata.Format
	if format == "" {
		format = strings.TrimPrefix(ext, ".")
	}

	switch format {
	case model.FormatCSV:
		return s.parseCSVData(metadata, data)
	case model.FormatJSON:
		return s.parseJSONData(metadata, data)
	default:
		return nil, fmt.Errorf("unsupported file format: %s", format)
	}
}

func (s *BatchService) parseCSVData(metadata *model.FileMetadata, data []byte) ([]RowData, error) {
	dir := os.TempDir()
	tmpPath, err := os.CreateTemp(dir, "batch_*.csv")
	if err != nil {
		return nil, fmt.Errorf("failed to create temp file: %w", err)
	}
	tmpFile := tmpPath.Name()

	if _, err := tmpPath.Write(data); err != nil {
		tmpPath.Close()
		os.Remove(tmpFile)
		return nil, fmt.Errorf("failed to write temp file: %w", err)
	}
	tmpPath.Close()

	reader, err := fileutil.NewCSVReader(tmpFile)
	if err != nil {
		os.Remove(tmpFile)
		return nil, fmt.Errorf("failed to create CSV reader: %w", err)
	}
	defer reader.Close()
	defer os.Remove(tmpFile)

	var records []RowData
	headers := reader.Headers()

	for {
		rec, err := reader.ReadLine()
		if err != nil {
			break
		}

		if rec == nil {
			break
		}

		values := make(map[string]string, len(headers))
		for _, h := range headers {
			values[h] = rec.Fields[h]
		}

		records = append(records, RowData{
			Headers: headers,
			Values:  values,
		})
	}

	return records, nil
}

func (s *BatchService) parseJSONData(metadata *model.FileMetadata, data []byte) ([]RowData, error) {
	var jsonData interface{}
	if err := json.Unmarshal(data, &jsonData); err != nil {
		return nil, fmt.Errorf("failed to parse JSON: %w", err)
	}

	var records []RowData

	switch v := jsonData.(type) {
	case []interface{}:
		for _, item := range v {
			obj, ok := item.(map[string]interface{})
			if !ok {
				continue
			}

			headers := make([]string, 0, len(obj))
			values := make(map[string]string, len(obj))
			for key, val := range obj {
				headers = append(headers, key)
				values[key] = fmt.Sprintf("%v", val)
			}

			records = append(records, RowData{
				Headers: headers,
				Values:  values,
			})
		}
	case map[string]interface{}:
		headers := make([]string, 0, len(v))
		values := make(map[string]string, len(v))
		for key, val := range v {
			headers = append(headers, key)
			values[key] = fmt.Sprintf("%v", val)
		}
		records = append(records, RowData{
			Headers: headers,
			Values:  values,
		})
	}

	return records, nil
}

func (s *BatchService) updateJobStatus(jobID, status string) {
	s.mu.RLock()
	job, exists := s.jobs[jobID]
	s.mu.RUnlock()
	if !exists {
		return
	}

	job.mu.Lock()
	job.Status = status
	job.mu.Unlock()
}

func (s *BatchService) setJobStartTime(jobID string, t time.Time) {
	s.mu.RLock()
	job, exists := s.jobs[jobID]
	s.mu.RUnlock()
	if !exists {
		return
	}

	job.mu.Lock()
	job.StartTime = t
	job.mu.Unlock()
}

func (s *BatchService) setJobEndTime(jobID string, t time.Time) {
	s.mu.RLock()
	job, exists := s.jobs[jobID]
	s.mu.RUnlock()
	if !exists {
		return
	}

	job.mu.Lock()
	job.EndTime = t
	job.mu.Unlock()
}

func (s *BatchService) setJobTotal(jobID string, total int64) {
	s.mu.RLock()
	job, exists := s.jobs[jobID]
	s.mu.RUnlock()
	if !exists {
		return
	}

	job.mu.Lock()
	job.TotalRows = total
	job.mu.Unlock()
}

func (s *BatchService) setJobProgress(jobID string, processed int64, total int64) {
	s.mu.RLock()
	job, exists := s.jobs[jobID]
	s.mu.RUnlock()
	if !exists {
		return
	}

	job.mu.Lock()
	job.ProcessedRows = processed
	if total > 0 {
		job.ProcessedRows = processed
	}
	job.mu.Unlock()
}

func (s *BatchService) incrementJobSuccess(jobID string) {
	s.mu.RLock()
	job, exists := s.jobs[jobID]
	s.mu.RUnlock()
	if !exists {
		return
	}

	job.mu.Lock()
	job.SuccessRows++
	job.mu.Unlock()
}

func (s *BatchService) incrementJobFailed(jobID string) {
	s.mu.RLock()
	job, exists := s.jobs[jobID]
	s.mu.RUnlock()
	if !exists {
		return
	}

	job.mu.Lock()
	job.FailedRows++
	job.mu.Unlock()
}

func (s *BatchService) incrementJobSkipped(jobID string) {
	s.mu.RLock()
	job, exists := s.jobs[jobID]
	s.mu.RUnlock()
	if !exists {
		return
	}

	job.mu.Lock()
	job.SkippedRows++
	job.mu.Unlock()
}

func (s *BatchService) getJobStatus(jobID string) string {
	s.mu.RLock()
	job, exists := s.jobs[jobID]
	s.mu.RUnlock()
	if !exists {
		return ""
	}

	job.mu.RLock()
	defer job.mu.RUnlock()
	return job.Status
}

func (s *BatchService) getJobError(jobID string) string {
	s.mu.RLock()
	job, exists := s.jobs[jobID]
	s.mu.RUnlock()
	if !exists {
		return ""
	}

	job.mu.RLock()
	defer job.mu.RUnlock()
	return job.Error
}

func (s *BatchService) setJobError(jobID string, errMsg string) {
	s.mu.RLock()
	job, exists := s.jobs[jobID]
	s.mu.RUnlock()
	if !exists {
		return
	}

	job.mu.Lock()
	job.Error = errMsg
	job.mu.Unlock()
}

func (s *BatchService) getJobCancelChan(jobID string) chan struct{} {
	s.mu.RLock()
	job, exists := s.jobs[jobID]
	s.mu.RUnlock()
	if !exists {
		return nil
	}

	job.mu.RLock()
	defer job.mu.RUnlock()
	return job.cancelCh
}

func (s *BatchService) getJobResultFileID(jobID string) string {
	s.mu.RLock()
	job, exists := s.jobs[jobID]
	s.mu.RUnlock()
	if !exists {
		return ""
	}

	job.mu.RLock()
	defer job.mu.RUnlock()
	return job.resultFileID
}

func (s *BatchService) cleanupJob(jobID string) {
	s.mu.Lock()
	delete(s.jobs, jobID)
	s.mu.Unlock()
}

func (s *BatchService) logOperation(opLog *model.OperationLog, startTime time.Time) {
	elapsed := time.Since(startTime)
	opLog.Duration = elapsed

	if err := s.logStore.Save(opLog); err != nil {
		s.logger.Errorf("failed to save operation log: %v", err)
	}
}

func (s *BatchService) GetJob(jobID string) (*BatchJob, error) {
	if jobID == "" {
		return nil, fmt.Errorf("job id cannot be empty")
	}

	s.mu.RLock()
	job, exists := s.jobs[jobID]
	s.mu.RUnlock()

	if !exists {
		return nil, fmt.Errorf("job not found: %s", jobID)
	}

	return job, nil
}

func (s *BatchService) ListJobs(ctx context.Context, page, pageSize int) ([]*JobStatus, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("context cancelled: %w", err)
	}

	if page < 1 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 20
	}

	s.mu.RLock()
	jobIDs := make([]string, 0, len(s.jobs))
	for id := range s.jobs {
		jobIDs = append(jobIDs, id)
	}
	s.mu.RUnlock()

	start := (page - 1) * pageSize
	if start >= len(jobIDs) {
		return []*JobStatus{}, nil
	}

	end := start + pageSize
	if end > len(jobIDs) {
		end = len(jobIDs)
	}

	var result []*JobStatus
	for _, id := range jobIDs[start:end] {
		status, err := s.GetJobStatus(id)
		if err == nil {
			result = append(result, status)
		}
	}

	return result, nil
}

func generateBatchJobID() string {
	return fmt.Sprintf("batch-%d-%d", time.Now().UnixNano(), time.Now().UnixNano()%10000)
}

func hexDecode(s string) ([]byte, error) {
	return hex.DecodeString(s)
}