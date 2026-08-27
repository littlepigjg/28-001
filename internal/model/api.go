package model

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	APIVersionV1 = "v1"
	APIVersionV2 = "v2"

	ContentTypeJSON     = "application/json"
	ContentTypeXML      = "application/xml"
	ContentTypePlainText = "text/plain"
	ContentTypeOctetStream = "application/octet-stream"

	AcceptHeader     = "Accept"
	ContentTypeHeader = "Content-Type"
	APIVersionHeader  = "X-API-Version"
	RateLimitHeader   = "X-RateLimit-Limit"
	RateRemainingHeader = "X-RateLimit-Remaining"
	RateResetHeader   = "X-RateLimit-Reset"

	RateLimitWindowSec = 60
)

type APIResponse[T any] struct {
	Code      int     `json:"code"`
	Message   string  `json:"message"`
	Data      T       `json:"data,omitempty"`
	Timestamp string  `json:"timestamp"`
	RequestID string  `json:"requestId,omitempty"`
}

type APIErrorResponse struct {
	Code      int    `json:"code"`
	Message   string `json:"message"`
	Error     string `json:"error,omitempty"`
	Timestamp string `json:"timestamp"`
	RequestID string `json:"requestId,omitempty"`
}

type APIListResponse[T any] struct {
	Code      int           `json:"code"`
	Message   string        `json:"message"`
	Data      []T           `json:"data"`
	Total     int64         `json:"total"`
	Page      int           `json:"page"`
	PageSize  int           `json:"pageSize"`
	Timestamp string        `json:"timestamp"`
	RequestID string        `json:"requestId,omitempty"`
}

type VersionInfo struct {
	Version     string    `json:"version"`
	BuildTime   string    `json:"buildTime"`
	GoVersion   string    `json:"goVersion"`
	Environment string    `json:"environment"`
	ReleaseDate time.Time `json:"releaseDate"`
}

type ContentNegotiation struct {
	AcceptedTypes  []string `json:"acceptedTypes"`
	PreferredType  string   `json:"preferredType"`
	NegotiatedType string   `json:"negotiatedType"`
	SupportedTypes []string `json:"supportedTypes"`
}

type RateLimitStatus struct {
	Limit     int       `json:"limit"`
	Remaining int       `json:"remaining"`
	ResetAt   time.Time `json:"resetAt"`
	Used      int       `json:"used"`
	WindowSec int       `json:"windowSec"`
}

type RateLimiter struct {
	visitors map[string]*visitorInfo
}

type visitorInfo struct {
	count    int
	windowStart time.Time
}

func NewRateLimiter() *RateLimiter {
	return &RateLimiter{
		visitors: make(map[string]*visitorInfo),
	}
}

func (rl *RateLimiter) Allow(key string, limit int, window time.Duration) *RateLimitStatus {
	now := time.Now()

	info, exists := rl.visitors[key]
	if !exists || now.After(info.windowStart.Add(window)) {
		info = &visitorInfo{
			count:       0,
			windowStart: now,
		}
		rl.visitors[key] = info
	}

	info.count++
	remaining := limit - info.count
	if remaining < 0 {
		remaining = 0
	}

	return &RateLimitStatus{
		Limit:     limit,
		Remaining: remaining,
		ResetAt:   info.windowStart.Add(window),
		Used:      info.count,
		WindowSec: int(window.Seconds()),
	}
}

func (rl *RateLimiter) IsExceeded(key string, limit int, window time.Duration) bool {
	status := rl.Allow(key, limit, window)
	return status.Remaining <= 0
}

func NewAPIResponse[T any](code int, message string, data T, requestID string) *APIResponse[T] {
	return &APIResponse[T]{
		Code:      code,
		Message:   message,
		Data:      data,
		Timestamp: time.Now().Format(time.RFC3339),
		RequestID: requestID,
	}
}

func NewSuccessResponse[T any](data T, requestID string) *APIResponse[T] {
	return NewAPIResponse(200, "success", data, requestID)
}

func NewErrorResponse(code int, message string, err error, requestID string) *APIErrorResponse {
	errorMsg := ""
	if err != nil {
		errorMsg = err.Error()
	}
	return &APIErrorResponse{
		Code:      code,
		Message:   message,
		Error:     errorMsg,
		Timestamp: time.Now().Format(time.RFC3339),
		RequestID: requestID,
	}
}

func NewListResponse[T any](data []T, total int64, page, pageSize int, requestID string) *APIListResponse[T] {
	return &APIListResponse[T]{
		Code:      200,
		Message:   "success",
		Data:      data,
		Total:     total,
		Page:      page,
		PageSize:  pageSize,
		Timestamp: time.Now().Format(time.RFC3339),
		RequestID: requestID,
	}
}

func NegotiateContentType(r *http.Request, supportedTypes []string) *ContentNegotiation {
	accepted := parseAcceptHeader(r.Header.Get(AcceptHeader))
	preferred := getPreferredType(accepted)

	negotiated := preferred
	for _, at := range accepted {
		for _, st := range supportedTypes {
			if strings.EqualFold(at, st) {
				negotiated = st
				break
			}
		}
		if negotiated != preferred {
			break
		}
	}

	return &ContentNegotiation{
		AcceptedTypes:  accepted,
		PreferredType:  preferred,
		NegotiatedType: negotiated,
		SupportedTypes: supportedTypes,
	}
}

func parseAcceptHeader(header string) []string {
	if header == "" {
		return []string{ContentTypeJSON}
	}

	var types []string
	parts := strings.Split(header, ",")
	for _, part := range parts {
		part = strings.TrimSpace(part)
		semiIdx := strings.Index(part, ";")
		if semiIdx != -1 {
			part = strings.TrimSpace(part[:semiIdx])
		}
		if part != "" {
			types = append(types, part)
		}
	}

	if len(types) == 0 {
		return []string{ContentTypeJSON}
	}
	return types
}

func getPreferredType(acceptedTypes []string) string {
	for _, t := range acceptedTypes {
		if t != "*/*" && t != "" {
			return t
		}
	}
	return ContentTypeJSON
}

func DetectAPIVersion(r *http.Request) string {
	if v := r.Header.Get(APIVersionHeader); v != "" {
		return v
	}

	path := r.URL.Path
	parts := strings.Split(strings.Trim(path, "/"), "/")
	for _, part := range parts {
		if part == APIVersionV1 || part == APIVersionV2 {
			return part
		}
	}

	return APIVersionV1
}

func GetPaginationFromRequest(r *http.Request) (page, pageSize int) {
	page = 1
	pageSize = 10

	if v := r.URL.Query().Get("page"); v != "" {
		if p, err := strconv.Atoi(v); err == nil && p > 0 {
			page = p
		}
	}
	if v := r.URL.Query().Get("pageSize"); v != "" {
		if ps, err := strconv.Atoi(v); err == nil && ps > 0 && ps <= 1000 {
			pageSize = ps
		}
	}
	return
}

func WriteAPIResponse(w http.ResponseWriter, statusCode int, v interface{}) {
	w.Header().Set(ContentTypeHeader, ContentTypeJSON+"; charset=utf-8")
	w.WriteHeader(statusCode)
	data, err := json.Marshal(v)
	if err != nil {
		http.Error(w, fmt.Sprintf(`{"code":500,"message":"failed to marshal response"}`), http.StatusInternalServerError)
		return
	}
	_, _ = w.Write(data)
	_, _ = w.Write([]byte("\n"))
}

func WriteSuccessJSON(w http.ResponseWriter, v interface{}) {
	WriteAPIResponse(w, http.StatusOK, v)
}

func WriteErrorJSON(w http.ResponseWriter, statusCode int, message string) {
	resp := map[string]interface{}{
		"code":      statusCode,
		"message":   message,
		"timestamp": time.Now().Format(time.RFC3339),
	}
	WriteAPIResponse(w, statusCode, resp)
}

func ReadJSONRequest(r *http.Request, v interface{}) error {
	if r.Body == nil {
		return fmt.Errorf("request body is required")
	}
	defer r.Body.Close()

	decoder := json.NewDecoder(r.Body)
	if err := decoder.Decode(v); err != nil {
		return fmt.Errorf("invalid JSON: %w", err)
	}
	return nil
}

func GetClientIP(r *http.Request) string {
	forwarded := r.Header.Get("X-Forwarded-For")
	if forwarded != "" {
		parts := strings.Split(forwarded, ",")
		return strings.TrimSpace(parts[0])
	}

	realIP := r.Header.Get("X-Real-IP")
	if realIP != "" {
		return realIP
	}

	return r.RemoteAddr
}

func NewRequestID() string {
	return fmt.Sprintf("req-%s-%d",
		time.Now().Format("20060102150405"),
		time.Now().UnixNano())
}