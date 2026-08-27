package response

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
)

type Response struct {
	Code    int         `json:"code"`
	Message string      `json:"message"`
	Data    interface{} `json:"data,omitempty"`
}

type PageData struct {
	List     interface{} `json:"list"`
	Total    int64       `json:"total"`
	Page     int         `json:"page"`
	PageSize int         `json:"pageSize"`
}

type PaginatedResponse struct {
	Code    int       `json:"code"`
	Message string    `json:"message"`
	Data    *PageData `json:"data"`
}

func SuccessResponse(data interface{}) *Response {
	return &Response{
		Code:    CodeSuccess,
		Message: GetMessage(CodeSuccess),
		Data:    data,
	}
}

func SuccessResponseMsg(message string, data interface{}) *Response {
	return &Response{
		Code:    CodeSuccess,
		Message: message,
		Data:    data,
	}
}

func ErrorResponse(code int, message string) *Response {
	if message == "" {
		message = GetMessage(code)
	}
	return &Response{
		Code:    code,
		Message: message,
	}
}

func ErrorResponseFromError(err error) *Response {
	if err == nil {
		return SuccessResponse(nil)
	}
	if e, ok := err.(*Error); ok {
		return &Response{
			Code:    e.Code,
			Message: e.Message,
			Data:    e.Detail,
		}
	}
	return &Response{
		Code:    CodeInternalError,
		Message: err.Error(),
	}
}

func ErrorResponseFromErrorMsg(err error, message string) *Response {
	if err == nil {
		return SuccessResponse(nil)
	}
	code := CodeInternalError
	if e, ok := err.(*Error); ok {
		code = e.Code
	}
	return &Response{
		Code:    code,
		Message: message,
		Data:    err.Error(),
	}
}

func NewPaginatedResponse(list interface{}, total int64, page, pageSize int) *PaginatedResponse {
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 10
	}
	return &PaginatedResponse{
		Code:    CodeSuccess,
		Message: GetMessage(CodeSuccess),
		Data: &PageData{
			List:     list,
			Total:    total,
			Page:     page,
			PageSize: pageSize,
		},
	}
}

func WriteJSON(w http.ResponseWriter, statusCode int, resp interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(statusCode)
	data, err := json.Marshal(resp)
	if err != nil {
		writeRawJSON(w, http.StatusInternalServerError, map[string]interface{}{
			"code":    CodeInternalError,
			"message": "failed to marshal response",
			"data":    err.Error(),
		})
		return
	}
	_, _ = w.Write(data)
	_, _ = w.Write([]byte("\n"))
}

func writeRawJSON(w http.ResponseWriter, statusCode int, data interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(statusCode)
	buf, err := json.Marshal(data)
	if err != nil {
		_, _ = fmt.Fprintf(w, `{"code":%d,"message":"%s"}`, statusCode, err.Error())
		return
	}
	_, _ = w.Write(buf)
	_, _ = w.Write([]byte("\n"))
}

func HTTPResponse(w http.ResponseWriter, resp *Response) {
	statusCode := http.StatusOK
	if resp.Code != CodeSuccess {
		statusCode = determineHTTPStatus(resp.Code)
	}
	WriteJSON(w, statusCode, resp)
}

func HTTPPaginatedResponse(w http.ResponseWriter, resp *PaginatedResponse) {
	WriteJSON(w, http.StatusOK, resp)
}

func HTTPError(w http.ResponseWriter, err error) {
	if err == nil {
		HTTPResponse(w, SuccessResponse(nil))
		return
	}
	resp := ErrorResponseFromError(err)
	statusCode := determineHTTPStatus(resp.Code)
	WriteJSON(w, statusCode, resp)
}

func determineHTTPStatus(code int) int {
	switch {
	case code >= 40001 && code < 40100:
		return http.StatusBadRequest
	case code >= 40101 && code < 40200:
		return http.StatusUnauthorized
	case code >= 40301 && code < 40400:
		return http.StatusForbidden
	case code >= 40401 && code < 40500:
		return http.StatusNotFound
	case code >= 40501 && code < 40600:
		return http.StatusMethodNotAllowed
	case code >= 40901 && code < 41000:
		return http.StatusConflict
	case code >= 42901 && code < 43000:
		return http.StatusTooManyRequests
	case code >= 50001 && code < 50100:
		return http.StatusInternalServerError
	default:
		return http.StatusInternalServerError
	}
}

func ParsePagination(r *http.Request) (page, pageSize int) {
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

func ParsePaginationWithDefaults(r *http.Request, defaultPage, defaultPageSize, maxPageSize int) (page, pageSize int) {
	page = defaultPage
	pageSize = defaultPageSize

	if v := r.URL.Query().Get("page"); v != "" {
		if p, err := strconv.Atoi(v); err == nil && p > 0 {
			page = p
		}
	}
	if v := r.URL.Query().Get("pageSize"); v != "" {
		if ps, err := strconv.Atoi(v); err == nil && ps > 0 {
			pageSize = ps
		}
	}
	if maxPageSize > 0 && pageSize > maxPageSize {
		pageSize = maxPageSize
	}
	return
}

func ReadRequestBody(r *http.Request, v interface{}) error {
	if r.Body == nil {
		return NewError(CodeInvalidParam, "request body is required")
	}
	defer r.Body.Close()

	ct := r.Header.Get("Content-Type")
	if ct != "" {
		if idx := strings.Index(ct, ";"); idx != -1 {
			ct = strings.TrimSpace(ct[:idx])
		}
	}

	switch ct {
	case "application/json", "":
		decoder := json.NewDecoder(r.Body)
		if err := decoder.Decode(v); err != nil {
			return WrapError(CodeInvalidFormat, err)
		}
	default:
		return NewError(CodeInvalidFormat, fmt.Sprintf("unsupported content type: %s", ct))
	}
	return nil
}

func DecodeJSON(r *http.Request, v interface{}) error {
	if err := ReadRequestBody(r, v); err != nil {
		return err
	}
	return nil
}

func EncodeJSON(w http.ResponseWriter, v interface{}) error {
	data, err := json.Marshal(v)
	if err != nil {
		return WrapError(CodeInternalError, err)
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_, err = w.Write(data)
	return err
}

func NewBadRequestError(message string) *Error {
	return NewError(CodeInvalidParam, message)
}

func NewUnauthorizedError(message string) *Error {
	return NewError(CodeUnauthorized, message)
}

func NewForbiddenError(message string) *Error {
	return NewError(CodeForbidden, message)
}

func NewNotFoundError(message string) *Error {
	return NewError(CodeNotFound, message)
}

func NewInternalError(message string) *Error {
	return NewError(CodeInternalError, message)
}