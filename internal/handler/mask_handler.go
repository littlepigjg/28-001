package handler

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"privacy-mask/internal/model"
	"privacy-mask/internal/service"
	"privacy-mask/internal/store"
	"privacy-mask/pkg/logger"
	"privacy-mask/pkg/response"
)

type MaskHandler struct {
	maskService *service.MaskService
	logStore    store.LogStore
	logger      *logger.Logger
}

func NewMaskHandler(ms *service.MaskService, ls store.LogStore, log *logger.Logger) *MaskHandler {
	return &MaskHandler{
		maskService: ms,
		logStore:    ls,
		logger:      log,
	}
}

func (h *MaskHandler) Mask(w http.ResponseWriter, r *http.Request) {
	var req model.MaskRequest
	if err := response.ReadRequestBody(r, &req); err != nil {
		h.logger.Warnf("invalid mask request body: %v", err)
		response.HTTPError(w, err)
		return
	}

	if len(req.Data) == 0 {
		response.HTTPError(w, response.NewBadRequestError("data field is required and cannot be empty"))
		return
	}

	if len(req.ColumnConfigs) == 0 {
		response.HTTPError(w, response.NewBadRequestError("columnConfigs field is required and cannot be empty"))
		return
	}

	ctx := r.Context()
	if err := ctx.Err(); err != nil {
		response.HTTPError(w, response.WrapError(response.CodeInternalError, err))
		return
	}

	clientIP := getClientIP(r)
	requestID, _ := ctx.Value("requestID").(string)

	rowData := make([]service.RowData, 0, len(req.Data))
	for i, item := range req.Data {
		if item.Columns == nil || len(item.Columns) == 0 {
			response.HTTPError(w, response.NewBadRequestError(fmt.Sprintf("data[%d].columns cannot be empty", i)))
			return
		}
		if item.Values == nil {
			response.HTTPError(w, response.NewBadRequestError(fmt.Sprintf("data[%d].values cannot be empty", i)))
			return
		}
		rowData = append(rowData, service.RowData{
			Headers: item.Columns,
			Values:  item.Values,
		})
	}

	result, err := h.maskService.MaskFields(ctx, rowData, req.ColumnConfigs)
	if err != nil {
		h.logger.Errorf("mask operation failed: %v", err)
		response.HTTPError(w, response.WrapError(response.CodeInternalError, err))
		return
	}

	for i := range result.Results {
		result.Results[i].RowIndex = i
	}

	resp := response.SuccessResponse(result)
	respData := resp.Data.(model.MaskResponse)

	if respData.Results != nil {
		for i := range respData.Results {
			respData.Results[i].RowIndex = i
		}
		resp.Data = respData
	}

	h.logger.Infof("mask operation completed: %d rows, %d success, %d failed, requestID=%s, ip=%s",
		result.TotalCount, result.SuccessCount, result.FailureCount, requestID, clientIP)

	response.HTTPResponse(w, response.SuccessResponse(result))
}

func (h *MaskHandler) BatchMask(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Headers       []string          `json:"headers"`
		Data          [][]string        `json:"data"`
		ColumnConfigs []model.MaskColumnConfig `json:"columnConfigs"`
	}
	if err := response.ReadRequestBody(r, &req); err != nil {
		h.logger.Warnf("invalid batch mask request body: %v", err)
		response.HTTPError(w, err)
		return
	}

	if len(req.Headers) == 0 {
		response.HTTPError(w, response.NewBadRequestError("headers field is required and cannot be empty"))
		return
	}
	if len(req.Data) == 0 {
		response.HTTPError(w, response.NewBadRequestError("data field is required and cannot be empty"))
		return
	}

	ctx := r.Context()
	if err := ctx.Err(); err != nil {
		response.HTTPError(w, response.WrapError(response.CodeInternalError, err))
		return
	}

	configMap := make(map[string]string)
	for _, cfg := range req.ColumnConfigs {
		if cfg.Column != "" && cfg.MaskType != "" {
			configMap[cfg.Column] = cfg.MaskType
		}
	}

	if len(configMap) == 0 {
		response.HTTPError(w, response.NewBadRequestError("at least one valid column config is required"))
		return
	}

	allData := make([][]string, 0, len(req.Data)+1)
	allData = append(allData, req.Headers)
	allData = append(allData, req.Data...)

	result, err := h.maskService.BatchMask(ctx, allData, configMap)
	if err != nil {
		h.logger.Errorf("batch mask operation failed: %v", err)
		response.HTTPError(w, response.WrapError(response.CodeInternalError, err))
		return
	}

	response.HTTPResponse(w, response.SuccessResponse(result))
}

func (h *MaskHandler) ListRules(w http.ResponseWriter, r *http.Request) {
	page, pageSize := response.ParsePagination(r)

	ctx := r.Context()
	if err := ctx.Err(); err != nil {
		response.HTTPError(w, response.WrapError(response.CodeInternalError, err))
		return
	}

	rules, total, err := h.maskService.ListCustomRules(ctx, page, pageSize)
	if err != nil {
		h.logger.Errorf("list rules failed: %v", err)
		response.HTTPError(w, response.WrapError(response.CodeInternalError, err))
		return
	}

	response.HTTPPaginatedResponse(w, response.NewPaginatedResponse(rules, total, page, pageSize))
}

func (h *MaskHandler) CreateRule(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name        string `json:"name"`
		Description string `json:"description,omitempty"`
		MaskType    string `json:"maskType"`
		MaskChar    string `json:"maskChar,omitempty"`
		KeepHead    int    `json:"keepHead,omitempty"`
		KeepTail    int    `json:"keepTail,omitempty"`
		MaskCount   int    `json:"maskCount,omitempty"`
		Tags        []string `json:"tags,omitempty"`
	}
	if err := response.ReadRequestBody(r, &req); err != nil {
		h.logger.Warnf("invalid create rule request body: %v", err)
		response.HTTPError(w, err)
		return
	}

	if req.Name == "" {
		response.HTTPError(w, response.NewBadRequestError("name field is required"))
		return
	}
	if req.MaskType == "" {
		response.HTTPError(w, response.NewBadRequestError("maskType field is required"))
		return
	}

	ctx := r.Context()
	if err := ctx.Err(); err != nil {
		response.HTTPError(w, response.WrapError(response.CodeInternalError, err))
		return
	}

	rule := store.NewMaskRuleConfig(req.Name, req.MaskType)
	if req.Description != "" {
		rule.Description = req.Description
	}
	if req.MaskChar != "" {
		rule.MaskChar = req.MaskChar
	}
	if req.KeepHead > 0 {
		rule.KeepHead = req.KeepHead
	}
	if req.KeepTail > 0 {
		rule.KeepTail = req.KeepTail
	}
	if req.MaskCount > 0 {
		rule.MaskCount = req.MaskCount
	}
	if len(req.Tags) > 0 {
		rule.Tags = req.Tags
	}
	rule.Status = store.RuleStatusActive

	if err := h.maskService.AddCustomRule(ctx, rule); err != nil {
		h.logger.Errorf("create rule failed: %v", err)
		response.HTTPError(w, response.WrapError(response.CodeInternalError, err))
		return
	}

	response.HTTPResponse(w, response.SuccessResponse(rule))
}

func (h *MaskHandler) UpdateRule(w http.ResponseWriter, r *http.Request) {
	ruleID := extractPathParam(r.URL.Path, "rules")
	if ruleID == "" {
		response.HTTPError(w, response.NewBadRequestError("rule ID is required in path"))
		return
	}

	var req struct {
		Name        string `json:"name,omitempty"`
		Description string `json:"description,omitempty"`
		MaskType    string `json:"maskType,omitempty"`
		MaskChar    string `json:"maskChar,omitempty"`
		KeepHead    int    `json:"keepHead,omitempty"`
		KeepTail    int    `json:"keepTail,omitempty"`
		MaskCount   int    `json:"maskCount,omitempty"`
		Status      string `json:"status,omitempty"`
		Tags        []string `json:"tags,omitempty"`
	}
	if err := response.ReadRequestBody(r, &req); err != nil {
		h.logger.Warnf("invalid update rule request body: %v", err)
		response.HTTPError(w, err)
		return
	}

	ctx := r.Context()
	if err := ctx.Err(); err != nil {
		response.HTTPError(w, response.WrapError(response.CodeInternalError, err))
		return
	}

	existing, err := h.maskService.GetRuleByType(ctx, req.MaskType)
	if err != nil || existing == nil {
		existing = &store.MaskRuleConfig{ID: ruleID}
	}

	if req.Name != "" {
		existing.Name = req.Name
	}
	if req.Description != "" {
		existing.Description = req.Description
	}
	if req.MaskType != "" {
		existing.MaskType = req.MaskType
	}
	if req.MaskChar != "" {
		existing.MaskChar = req.MaskChar
	}
	if req.KeepHead > 0 {
		existing.KeepHead = req.KeepHead
	}
	if req.KeepTail > 0 {
		existing.KeepTail = req.KeepTail
	}
	if req.MaskCount > 0 {
		existing.MaskCount = req.MaskCount
	}
	if req.Status != "" {
		existing.Status = req.Status
	}
	if len(req.Tags) > 0 {
		existing.Tags = req.Tags
	}
	existing.UpdatedAt = time.Now()

	if err := h.maskService.UpdateCustomRule(ctx, existing); err != nil {
		h.logger.Errorf("update rule failed: %v", err)
		response.HTTPError(w, response.WrapError(response.CodeInternalError, err))
		return
	}

	response.HTTPResponse(w, response.SuccessResponse(existing))
}

func (h *MaskHandler) DeleteRule(w http.ResponseWriter, r *http.Request) {
	ruleID := extractPathParam(r.URL.Path, "rules")
	if ruleID == "" {
		response.HTTPError(w, response.NewBadRequestError("rule ID is required in path"))
		return
	}

	ctx := r.Context()
	if err := ctx.Err(); err != nil {
		response.HTTPError(w, response.WrapError(response.CodeInternalError, err))
		return
	}

	if err := h.maskService.DeleteCustomRule(ctx, ruleID); err != nil {
		h.logger.Errorf("delete rule failed: %v", err)
		response.HTTPError(w, response.WrapError(response.CodeInternalError, err))
		return
	}

	response.HTTPResponse(w, response.SuccessResponse(map[string]interface{}{
		"id":      ruleID,
		"message": "rule deleted successfully",
	}))
}

func extractPathParam(path, segment string) string {
	parts := strings.Split(strings.Trim(path, "/"), "/")
	for i, part := range parts {
		if part == segment && i+1 < len(parts) {
			return parts[i+1]
		}
	}
	return ""
}

func getClientIP(r *http.Request) string {
	if forwarded := r.Header.Get("X-Forwarded-For"); forwarded != "" {
		parts := strings.Split(forwarded, ",")
		return strings.TrimSpace(parts[0])
	}
	if realIP := r.Header.Get("X-Real-IP"); realIP != "" {
		return realIP
	}
	host := r.RemoteAddr
	if idx := strings.LastIndex(host, ":"); idx != -1 {
		host = host[:idx]
	}
	return host
}

var _ = strconv.Itoa

var _ = json.Marshal