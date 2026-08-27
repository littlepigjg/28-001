package handler

import (
	"net/http"
	"time"

	"privacy-mask/internal/model"
	"privacy-mask/internal/service"
	"privacy-mask/pkg/logger"
	"privacy-mask/pkg/response"
)

type FieldHandler struct {
	fieldService *service.FieldService
	logger       *logger.Logger
}

func NewFieldHandler(fs *service.FieldService, log *logger.Logger) *FieldHandler {
	return &FieldHandler{
		fieldService: fs,
		logger:       log,
	}
}

func (h *FieldHandler) DetectFields(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Headers    []string               `json:"headers"`
		SampleData [][]string             `json:"sampleData,omitempty"`
		Data       map[string]interface{} `json:"data,omitempty"`
		FileName   string                 `json:"fileName,omitempty"`
	}
	if err := response.ReadRequestBody(r, &req); err != nil {
		h.logger.Warnf("invalid field detect request body: %v", err)
		response.HTTPError(w, err)
		return
	}

	if len(req.Headers) == 0 {
		response.HTTPError(w, response.NewBadRequestError("headers field is required and cannot be empty"))
		return
	}

	ctx := r.Context()
	if err := ctx.Err(); err != nil {
		response.HTTPError(w, response.WrapError(response.CodeInternalError, err))
		return
	}

	var sampleData [][]string
	if len(req.SampleData) > 0 {
		sampleData = req.SampleData
	} else if len(req.Data) > 0 {
		if samples, ok := req.Data["samples"]; ok {
			if sampleSlice, ok := samples.([]interface{}); ok {
				for _, s := range sampleSlice {
					if row, ok := s.([]interface{}); ok {
						rowStr := make([]string, len(row))
						for i, v := range row {
							rowStr[i] = toString(v)
						}
						sampleData = append(sampleData, rowStr)
					}
				}
			}
		}
	}

	results, err := h.fieldService.DetectFields(ctx, req.Headers, sampleData)
	if err != nil {
		h.logger.Errorf("field detection failed: %v", err)
		response.HTTPError(w, response.WrapError(response.CodeInternalError, err))
		return
	}

	sensitiveCount := 0
	for _, r := range results {
		if r.IsSensitive {
			sensitiveCount++
		}
	}

	resp := model.FieldDetectionResponse{
		Detections:     results,
		TotalFields:    len(results),
		SensitiveCount: sensitiveCount,
		DetectedAt:     now(),
	}

	response.HTTPResponse(w, response.SuccessResponse(resp))
}

func (h *FieldHandler) ValidateMappings(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Mappings []model.ColumnMapping `json:"mappings"`
	}
	if err := response.ReadRequestBody(r, &req); err != nil {
		h.logger.Warnf("invalid validate mappings request body: %v", err)
		response.HTTPError(w, err)
		return
	}

	if len(req.Mappings) == 0 {
		response.HTTPError(w, response.NewBadRequestError("mappings field is required and cannot be empty"))
		return
	}

	ctx := r.Context()
	if err := ctx.Err(); err != nil {
		response.HTTPError(w, response.WrapError(response.CodeInternalError, err))
		return
	}

	if err := h.fieldService.ValidateMappings(ctx, req.Mappings); err != nil {
		response.HTTPError(w, response.NewBadRequestError(err.Error()))
		return
	}

	response.HTTPResponse(w, response.SuccessResponse(map[string]interface{}{
		"valid":   true,
		"message": "all mappings are valid",
		"count":   len(req.Mappings),
	}))
}

func toString(v interface{}) string {
	if v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}

func now() time.Time {
	return time.Now()
}