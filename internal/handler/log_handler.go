package handler

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"privacy-mask/internal/model"
	"privacy-mask/internal/service"
	"privacy-mask/pkg/logger"
	"privacy-mask/pkg/response"
)

type LogHandler struct {
	logService *service.LogService
	logger     *logger.Logger
}

func NewLogHandler(ls *service.LogService, log *logger.Logger) *LogHandler {
	return &LogHandler{
		logService: ls,
		logger:     log,
	}
}

func (h *LogHandler) QueryLogs(w http.ResponseWriter, r *http.Request) {
	page, pageSize := response.ParsePagination(r)

	filter := model.LogFilter{
		UserID:        r.URL.Query().Get("userId"),
		OperationType: r.URL.Query().Get("operationType"),
		Status:        r.URL.Query().Get("status"),
		Keyword:       r.URL.Query().Get("keyword"),
	}

	if startTimeStr := r.URL.Query().Get("startTime"); startTimeStr != "" {
		if t, err := time.Parse(time.RFC3339, startTimeStr); err == nil {
			filter.StartTime = t
		}
	}
	if endTimeStr := r.URL.Query().Get("endTime"); endTimeStr != "" {
		if t, err := time.Parse(time.RFC3339, endTimeStr); err == nil {
			filter.EndTime = t
		}
	}

	ctx := r.Context()
	if err := ctx.Err(); err != nil {
		response.HTTPError(w, response.WrapError(response.CodeInternalError, err))
		return
	}

	logs, total, err := h.logService.QueryLogs(ctx, filter)
	if err != nil {
		h.logger.Errorf("query logs failed: %v", err)
		response.HTTPError(w, response.WrapError(response.CodeInternalError, err))
		return
	}

	logItems := make([]model.OperationLog, 0, len(logs))
	for _, l := range logs {
		logItems = append(logItems, *l)
	}

	response.HTTPPaginatedResponse(w, response.NewPaginatedResponse(logItems, total, page, pageSize))
}

func (h *LogHandler) GetLog(w http.ResponseWriter, r *http.Request) {
	logID := extractPathParam(r.URL.Path, "logs")
	if logID == "" {
		response.HTTPError(w, response.NewBadRequestError("log ID is required in path"))
		return
	}

	ctx := r.Context()
	if err := ctx.Err(); err != nil {
		response.HTTPError(w, response.WrapError(response.CodeInternalError, err))
		return
	}

	log, err := h.logService.GetLog(ctx, logID)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			response.HTTPError(w, response.NewNotFoundError(fmt.Sprintf("log not found: %s", logID)))
		} else {
			h.logger.Errorf("get log failed: %v", err)
			response.HTTPError(w, response.WrapError(response.CodeInternalError, err))
		}
		return
	}

	response.HTTPResponse(w, response.SuccessResponse(log))
}

func (h *LogHandler) GetStatistics(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	if err := ctx.Err(); err != nil {
		response.HTTPError(w, response.WrapError(response.CodeInternalError, err))
		return
	}

	var start, end time.Time
	if startTimeStr := r.URL.Query().Get("startTime"); startTimeStr != "" {
		if t, err := time.Parse(time.RFC3339, startTimeStr); err == nil {
			start = t
		}
	}
	if endTimeStr := r.URL.Query().Get("endTime"); endTimeStr != "" {
		if t, err := time.Parse(time.RFC3339, endTimeStr); err == nil {
			end = t
		}
	}

	stats, err := h.logService.GetStatistics(ctx, start, end)
	if err != nil {
		h.logger.Errorf("get log statistics failed: %v", err)
		response.HTTPError(w, response.WrapError(response.CodeInternalError, err))
		return
	}

	response.HTTPResponse(w, response.SuccessResponse(stats))
}

func (h *LogHandler) DeleteLog(w http.ResponseWriter, r *http.Request) {
	logID := extractPathParam(r.URL.Path, "logs")
	if logID == "" {
		response.HTTPError(w, response.NewBadRequestError("log ID is required in path"))
		return
	}

	ctx := r.Context()
	if err := ctx.Err(); err != nil {
		response.HTTPError(w, response.WrapError(response.CodeInternalError, err))
		return
	}

	if err := h.logService.DeleteLog(ctx, logID); err != nil {
		if strings.Contains(err.Error(), "not found") {
			response.HTTPError(w, response.NewNotFoundError(fmt.Sprintf("log not found: %s", logID)))
		} else {
			h.logger.Errorf("delete log failed: %v", err)
			response.HTTPError(w, response.WrapError(response.CodeInternalError, err))
		}
		return
	}

	response.HTTPResponse(w, response.SuccessResponse(map[string]interface{}{
		"id":      logID,
		"message": "log deleted successfully",
	}))
}

func (h *LogHandler) ExportLogs(w http.ResponseWriter, r *http.Request) {
	filter := model.LogFilter{
		UserID:        r.URL.Query().Get("userId"),
		OperationType: r.URL.Query().Get("operationType"),
		Status:        r.URL.Query().Get("status"),
	}

	if startTimeStr := r.URL.Query().Get("startTime"); startTimeStr != "" {
		if t, err := time.Parse(time.RFC3339, startTimeStr); err == nil {
			filter.StartTime = t
		}
	}
	if endTimeStr := r.URL.Query().Get("endTime"); endTimeStr != "" {
		if t, err := time.Parse(time.RFC3339, endTimeStr); err == nil {
			filter.EndTime = t
		}
	}

	ctx := r.Context()
	if err := ctx.Err(); err != nil {
		response.HTTPError(w, response.WrapError(response.CodeInternalError, err))
		return
	}

	data, err := h.logService.ExportLogs(ctx, filter)
	if err != nil {
		h.logger.Errorf("export logs failed: %v", err)
		response.HTTPError(w, response.WrapError(response.CodeInternalError, err))
		return
	}

	format := r.URL.Query().Get("format")
	if format == "" {
		format = "json"
	}

	switch format {
	case "json":
		contentType := "application/json; charset=utf-8"
		w.Header().Set("Content-Type", contentType)
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="logs_%s.json"`, time.Now().Format("20060102_150405")))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(data)
	case "csv":
		csvData := convertLogsToCSV(data)
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="logs_%s.csv"`, time.Now().Format("20060102_150405")))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(csvData)
	default:
		response.HTTPError(w, response.NewBadRequestError(fmt.Sprintf("unsupported export format: %s", format)))
	}
}

func convertLogsToCSV(jsonData []byte) []byte {
	var logs []model.OperationLog
	if err := json.Unmarshal(jsonData, &logs); err != nil {
		return jsonData
	}

	var sb strings.Builder
	sb.WriteString("ID,UserID,Username,OperationType,Status,Timestamp,RecordCount,Duration_ms,ErrorMessage\n")

	for _, log := range logs {
		sb.WriteString(fmt.Sprintf("%s,%s,%s,%s,%s,%s,%d,%d,%s\n",
			log.ID,
			log.UserID,
			log.Username,
			log.OperationType,
			log.Status,
			log.Timestamp.Format(time.RFC3339),
			log.RecordCount,
			log.Duration.Milliseconds(),
			strings.ReplaceAll(log.ErrorMessage, ",", ";"),
		))
	}

	return []byte(sb.String())
}