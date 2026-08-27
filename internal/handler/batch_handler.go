package handler

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"privacy-mask/internal/model"
	"privacy-mask/internal/service"
	"privacy-mask/internal/store"
	"privacy-mask/pkg/logger"
	"privacy-mask/pkg/response"
)

const (
	maxUploadSize    = 100 * 1024 * 1024
	defaultMaxPreview = 20
)

type BatchHandler struct {
	batchService *service.BatchService
	fileStore    store.FileStore
	logger       *logger.Logger
}

func NewBatchHandler(bs *service.BatchService, fs store.FileStore, log *logger.Logger) *BatchHandler {
	return &BatchHandler{
		batchService: bs,
		fileStore:    fs,
		logger:       log,
	}
}

func (h *BatchHandler) UploadFile(w http.ResponseWriter, r *http.Request) {
	contentLength := r.ContentLength
	if contentLength > maxUploadSize {
		response.HTTPError(w, response.NewBadRequestError(
			fmt.Sprintf("file too large: %d bytes exceeds max %d bytes", contentLength, maxUploadSize)))
		return
	}

	if err := r.ParseMultipartForm(maxUploadSize); err != nil {
		h.logger.Debugf("not a multipart form, trying raw body: %v", err)
		h.handleRawBodyUpload(w, r)
		return
	}

	file, header, err := r.FormFile("file")
	if err != nil {
		h.logger.Debugf("no file in multipart form, trying raw body: %v", err)
		h.handleRawBodyUpload(w, r)
		return
	}
	defer file.Close()

	fileData, err := io.ReadAll(io.LimitReader(file, maxUploadSize+1))
	if err != nil {
		h.logger.Errorf("failed to read uploaded file: %v", err)
		response.HTTPError(w, response.WrapError(response.CodeFileProcessError, err))
		return
	}

	if int64(len(fileData)) > maxUploadSize {
		response.HTTPError(w, response.NewBadRequestError("file too large, exceeds max allowed size"))
		return
	}

	filename := header.Filename
	customName := r.FormValue("fileName")
	if customName != "" {
		filename = customName
	}

	contentType := header.Header.Get("Content-Type")
	if contentType == "" {
		contentType = "application/octet-stream"
	}

	h.saveAndRespond(w, r, filename, contentType, fileData)
}

func (h *BatchHandler) handleRawBodyUpload(w http.ResponseWriter, r *http.Request) {
	contentType := r.Header.Get("Content-Type")

	if strings.Contains(contentType, "application/json") || contentType == "" {
		bodyBytes, err := io.ReadAll(io.LimitReader(r.Body, maxUploadSize+1))
		if err != nil {
			response.HTTPError(w, response.WrapError(response.CodeFileProcessError, err))
			return
		}

		if len(bodyBytes) > int(maxUploadSize) {
			response.HTTPError(w, response.NewBadRequestError("file too large"))
			return
		}

		trimmed := strings.TrimSpace(string(bodyBytes))
		if strings.HasPrefix(trimmed, "{") {
			var meta struct {
				FileName    string `json:"fileName"`
				FileSize    int64  `json:"fileSize"`
				ContentType string `json:"contentType"`
				FileData    string `json:"fileData"`
			}
			if err := json.Unmarshal(bodyBytes, &meta); err == nil && meta.FileData != "" {
				decodedData, decodeErr := decodeBase64(meta.FileData)
				if decodeErr == nil {
					h.saveAndRespond(w, r, meta.FileName, meta.ContentType, decodedData)
					return
				}
			}
		}

		filename := r.URL.Query().Get("fileName")
		resp := h.buildFileResponse(r, filename, contentType, bodyBytes)
		response.HTTPResponse(w, response.SuccessResponse(resp))
		return
	}

	data, err := io.ReadAll(io.LimitReader(r.Body, maxUploadSize+1))
	if err != nil {
		response.HTTPError(w, response.WrapError(response.CodeFileProcessError, err))
		return
	}

	if int64(len(data)) > maxUploadSize {
		response.HTTPError(w, response.NewBadRequestError("file too large"))
		return
	}

	filename := r.URL.Query().Get("fileName")
	h.saveAndRespond(w, r, filename, contentType, data)
}

func (h *BatchHandler) saveAndRespond(w http.ResponseWriter, r *http.Request, filename, contentType string, data []byte) {
	if filename == "" {
		filename = "upload_" + time.Now().Format("20060102_150405")
	}

	format := detectFormat(filename, contentType, data)
	fileID := fmt.Sprintf("file-%d-%d", time.Now().UnixNano(), len(data))

	columns := []string{}
	rowCount := 0
	if format == model.FormatCSV {
		columns, rowCount = parseCSVMeta(data)
	} else if format == model.FormatJSON {
		columns, rowCount = parseJSONMeta(data)
	}

	metadata := model.NewFileMetadata(fileID, filename, int64(len(data)), format, columns, rowCount)

	userID, _ := r.Context().Value("userID").(string)
	metadata.UploadedBy = userID

	if err := h.fileStore.SaveFile(metadata, data); err != nil {
		h.logger.Errorf("failed to save uploaded file: %v", err)
		response.HTTPError(w, response.WrapError(response.CodeFileProcessError, err))
		return
	}

	h.logger.Infof("file uploaded: %s (size: %d, format: %s, rows: %d)",
		filename, len(data), format, rowCount)

	resp := model.FileUploadResponse{
		FileID:     fileID,
		FileName:   filename,
		FileSize:   int64(len(data)),
		Format:     format,
		RowCount:   rowCount,
		Columns:    columns,
		UploadedAt: metadata.UploadedAt,
		ExpiresAt:  metadata.ExpiresAt,
	}

	response.HTTPResponse(w, response.SuccessResponse(resp))
}

func (h *BatchHandler) buildFileResponse(r *http.Request, filename, contentType string, data []byte) model.FileUploadResponse {
	if filename == "" {
		filename = "upload_" + time.Now().Format("20060102_150405")
	}

	format := detectFormat(filename, contentType, data)
	fileID := fmt.Sprintf("file-%d-%d", time.Now().UnixNano(), len(data))

	columns := []string{}
	rowCount := 0
	if format == model.FormatCSV {
		columns, rowCount = parseCSVMeta(data)
	}

	metadata := model.NewFileMetadata(fileID, filename, int64(len(data)), format, columns, rowCount)
	_ = h.fileStore.SaveFile(metadata, data)

	return model.FileUploadResponse{
		FileID:     fileID,
		FileName:   filename,
		FileSize:   int64(len(data)),
		Format:     format,
		RowCount:   rowCount,
		Columns:    columns,
		UploadedAt: metadata.UploadedAt,
		ExpiresAt:  metadata.ExpiresAt,
	}
}

func (h *BatchHandler) ProcessFile(w http.ResponseWriter, r *http.Request) {
	var req model.BatchProcessRequest
	if err := response.ReadRequestBody(r, &req); err != nil {
		h.logger.Warnf("invalid batch process request body: %v", err)
		response.HTTPError(w, err)
		return
	}

	if req.FileID == "" {
		response.HTTPError(w, response.NewBadRequestError("fileId field is required"))
		return
	}
	if req.OperationType == "" {
		response.HTTPError(w, response.NewBadRequestError("operationType field is required"))
		return
	}

	ctx := r.Context()
	if err := ctx.Err(); err != nil {
		response.HTTPError(w, response.WrapError(response.CodeInternalError, err))
		return
	}

	jobID, err := h.batchService.CreateJob(req)
	if err != nil {
		h.logger.Errorf("failed to create batch job: %v", err)
		response.HTTPError(w, response.WrapError(response.CodeInternalError, err))
		return
	}

	config := service.BatchConfig{
		WorkerCount:  4,
		BatchSize:    100,
		SkipError:    req.SkipError,
		OutputFormat: req.OutputFormat,
		MaxRows:      0,
	}

	go func() {
		processCtx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
		defer cancel()

		job, err := h.batchService.GetJob(jobID)
		if err != nil {
			h.logger.Errorf("failed to get batch job %s: %v", jobID, err)
			return
		}

		result, err := h.batchService.ProcessFile(processCtx, job, config)
		if err != nil {
			h.logger.Errorf("batch processing failed for job %s: %v", jobID, err)
		} else {
			h.logger.Infof("batch processing completed for job %s: status=%s, success=%d, failed=%d",
				jobID, result.Status, result.SuccessRows, result.FailedRows)
		}
	}()

	resp := model.BatchProcessResponse{
		JobID:     jobID,
		Status:    model.JobStatusPending,
		Progress:  0,
		CreatedAt: time.Now(),
	}

	response.HTTPResponse(w, response.SuccessResponse(resp))
}

func (h *BatchHandler) ListJobs(w http.ResponseWriter, r *http.Request) {
	page, pageSize := response.ParsePagination(r)

	ctx := r.Context()
	if err := ctx.Err(); err != nil {
		response.HTTPError(w, response.WrapError(response.CodeInternalError, err))
		return
	}

	jobs, err := h.batchService.ListJobs(ctx, page, pageSize)
	if err != nil {
		h.logger.Errorf("list jobs failed: %v", err)
		response.HTTPError(w, response.WrapError(response.CodeInternalError, err))
		return
	}

	response.HTTPPaginatedResponse(w, response.NewPaginatedResponse(jobs, int64(len(jobs)), page, pageSize))
}

func (h *BatchHandler) GetJobStatus(w http.ResponseWriter, r *http.Request) {
	jobID := extractPathParam(r.URL.Path, "jobs")
	if jobID == "" {
		response.HTTPError(w, response.NewBadRequestError("job ID is required in path"))
		return
	}

	ctx := r.Context()
	if err := ctx.Err(); err != nil {
		response.HTTPError(w, response.WrapError(response.CodeInternalError, err))
		return
	}

	status, err := h.batchService.GetJobStatus(jobID)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			response.HTTPError(w, response.NewNotFoundError(fmt.Sprintf("job not found: %s", jobID)))
		} else {
			h.logger.Errorf("get job status failed: %v", err)
			response.HTTPError(w, response.WrapError(response.CodeInternalError, err))
		}
		return
	}

	response.HTTPResponse(w, response.SuccessResponse(status))
}

func (h *BatchHandler) CancelJob(w http.ResponseWriter, r *http.Request) {
	jobID := extractPathParam(r.URL.Path, "jobs")
	if jobID == "" {
		response.HTTPError(w, response.NewBadRequestError("job ID is required in path"))
		return
	}

	ctx := r.Context()
	if err := ctx.Err(); err != nil {
		response.HTTPError(w, response.WrapError(response.CodeInternalError, err))
		return
	}

	if err := h.batchService.CancelJob(jobID); err != nil {
		if strings.Contains(err.Error(), "not found") {
			response.HTTPError(w, response.NewNotFoundError(fmt.Sprintf("job not found: %s", jobID)))
		} else {
			h.logger.Errorf("cancel job failed: %v", err)
			response.HTTPError(w, response.WrapError(response.CodeInternalError, err))
		}
		return
	}

	response.HTTPResponse(w, response.SuccessResponse(map[string]interface{}{
		"jobId":   jobID,
		"message": "job cancelled successfully",
	}))
}

func (h *BatchHandler) PreviewFile(w http.ResponseWriter, r *http.Request) {
	fileID := extractPathParam(r.URL.Path, "files")
	if fileID == "" {
		response.HTTPError(w, response.NewBadRequestError("file ID is required in path"))
		return
	}

	limitStr := r.URL.Query().Get("limit")
	limit := defaultMaxPreview
	if limitStr != "" {
		if l, err := strconv.Atoi(limitStr); err == nil && l > 0 && l <= 100 {
			limit = l
		}
	}

	ctx := r.Context()
	if err := ctx.Err(); err != nil {
		response.HTTPError(w, response.WrapError(response.CodeInternalError, err))
		return
	}

	records, err := h.batchService.PreviewFile(fileID, limit)
	if err != nil {
		h.logger.Errorf("preview file failed: %v", err)
		response.HTTPError(w, response.WrapError(response.CodeFileProcessError, err))
		return
	}

	if len(records) == 0 {
		response.HTTPResponse(w, response.SuccessResponse(model.PreviewResponse{
			FileID:  fileID,
			Rows:    0,
			Columns: []string{},
			Data:    [][]string{},
		}))
		return
	}

	columns := records[0].Headers
	data := make([][]string, 0, len(records))
	for _, record := range records {
		row := make([]string, len(columns))
		for i, col := range columns {
			if val, ok := record.Values[col]; ok {
				row[i] = val
			}
		}
		data = append(data, row)
	}

	response.HTTPResponse(w, response.SuccessResponse(model.PreviewResponse{
		FileID:  fileID,
		Rows:    len(data),
		Columns: columns,
		Data:    data,
	}))
}

func (h *BatchHandler) DownloadFile(w http.ResponseWriter, r *http.Request) {
	fileID := extractPathParam(r.URL.Path, "files")
	if fileID == "" {
		response.HTTPError(w, response.NewBadRequestError("file ID is required in path"))
		return
	}

	ctx := r.Context()
	if err := ctx.Err(); err != nil {
		response.HTTPError(w, response.WrapError(response.CodeInternalError, err))
		return
	}

	metadata, err := h.fileStore.GetMetadata(fileID)
	if err != nil {
		h.logger.Errorf("get file metadata for download failed: %v", err)
		response.HTTPError(w, response.WrapError(response.CodeNotFound, err))
		return
	}

	data, err := h.fileStore.ExportFile(fileID)
	if err != nil {
		h.logger.Errorf("export file for download failed: %v", err)
		response.HTTPError(w, response.WrapError(response.CodeFileProcessError, err))
		return
	}

	format := metadata.Format
	if format == "" {
		ext := filepath.Ext(metadata.Name)
		format = strings.TrimPrefix(ext, ".")
	}

	contentType := getContentTypeByFormat(format)
	filename := metadata.Name
	if filename == "" {
		filename = fileID + "." + format
	}

	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func detectFormat(filename, contentType string, data []byte) string {
	ext := strings.ToLower(filepath.Ext(filename))
	switch ext {
	case ".csv":
		return model.FormatCSV
	case ".json":
		return model.FormatJSON
	}

	lower := strings.ToLower(contentType)
	if strings.Contains(lower, "csv") || strings.Contains(lower, "text/plain") {
		if len(data) > 0 && (data[0] == '{' || data[0] == '[') {
			return model.FormatJSON
		}
		return model.FormatCSV
	}

	if strings.Contains(lower, "json") {
		return model.FormatJSON
	}

	if len(data) > 0 && (data[0] == '{' || data[0] == '[') {
		return model.FormatJSON
	}

	return model.FormatCSV
}

func parseCSVMeta(data []byte) ([]string, int) {
	if len(data) == 0 {
		return []string{}, 0
	}

	content := string(data)
	lines := strings.Split(strings.TrimSpace(content), "\n")
	if len(lines) == 0 {
		return []string{}, 0
	}

	var columns []string
	headerLine := strings.TrimSpace(lines[0])
	if headerLine != "" {
		for _, col := range strings.Split(headerLine, ",") {
			col = strings.TrimSpace(strings.Trim(col, "\""))
			if col != "" {
				columns = append(columns, col)
			}
		}
	}

	rowCount := len(lines) - 1
	if rowCount < 0 {
		rowCount = 0
	}

	return columns, rowCount
}

func parseJSONMeta(data []byte) ([]string, int) {
	if len(data) == 0 {
		return []string{}, 0
	}

	var jsonData interface{}
	if err := json.Unmarshal(data, &jsonData); err != nil {
		return []string{}, 0
	}

	var columns []string
	rowCount := 0

	switch v := jsonData.(type) {
	case []interface{}:
		rowCount = len(v)
		if len(v) > 0 {
			if obj, ok := v[0].(map[string]interface{}); ok {
				for key := range obj {
					columns = append(columns, key)
				}
			}
		}
	case map[string]interface{}:
		rowCount = 1
		for key := range v {
			columns = append(columns, key)
		}
	}

	return columns, rowCount
}

func getContentTypeByFormat(format string) string {
	switch strings.ToLower(format) {
	case "csv":
		return "text/csv; charset=utf-8"
	case "json":
		return "application/json; charset=utf-8"
	case "xlsx":
		return "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
	default:
		return "application/octet-stream"
	}
}

func decodeBase64(s string) ([]byte, error) {
	decoded, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		decoded, err = base64.RawStdEncoding.DecodeString(s)
		if err != nil {
			decoded, err = base64.RawURLEncoding.DecodeString(s)
			if err != nil {
				return nil, fmt.Errorf("failed to decode base64: %w", err)
			}
		}
	}
	return decoded, nil
}