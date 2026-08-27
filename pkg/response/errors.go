package response

import (
	"errors"
	"fmt"
	"net/http"
)

const (
	CodeSuccess             = 0
	CodeInvalidParam        = 40001
	CodeInvalidFormat       = 40002
	CodeMissingField        = 40003
	CodeUnauthorized        = 40101
	CodeTokenExpired        = 40102
	CodeForbidden           = 40301
	CodeNotFound            = 40401
	CodeRecordNotFound      = 40402
	CodeMethodNotAllowed    = 40501
	CodeConflict            = 40901
	CodeRateLimited         = 42901
	CodeInternalError       = 50001
	CodeDatabaseError       = 50002
	CodeEncryptionError     = 50003
	CodeDecryptionError     = 50004
	CodeFileProcessError    = 50005
)

var codeMessages = map[int]string{
	CodeSuccess:             "success",
	CodeInvalidParam:        "invalid parameter",
	CodeInvalidFormat:       "invalid format",
	CodeMissingField:        "missing required field",
	CodeUnauthorized:        "unauthorized",
	CodeTokenExpired:        "token expired",
	CodeForbidden:           "forbidden",
	CodeNotFound:            "resource not found",
	CodeRecordNotFound:      "record not found",
	CodeMethodNotAllowed:    "method not allowed",
	CodeConflict:            "resource conflict",
	CodeRateLimited:         "rate limited",
	CodeInternalError:       "internal server error",
	CodeDatabaseError:       "database error",
	CodeEncryptionError:     "encryption failed",
	CodeDecryptionError:     "decryption failed",
	CodeFileProcessError:    "file processing error",
}

func GetMessage(code int) string {
	if msg, ok := codeMessages[code]; ok {
		return msg
	}
	return "unknown error"
}

type Error struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Detail  string `json:"detail,omitempty"`
	cause   error
}

func (e *Error) Error() string {
	if e.Detail != "" {
		return fmt.Sprintf("[%d] %s: %s", e.Code, e.Message, e.Detail)
	}
	return fmt.Sprintf("[%d] %s", e.Code, e.Message)
}

func (e *Error) Unwrap() error {
	return e.cause
}

func (e *Error) Cause() error {
	return e.cause
}

func (e *Error) WithDetail(detail string) *Error {
	e.Detail = detail
	return e
}

func (e *Error) WithCause(err error) *Error {
	e.cause = err
	if e.Detail == "" && err != nil {
		e.Detail = err.Error()
	}
	return e
}

func (e *Error) HTTPStatus() int {
	switch {
	case e.Code >= 40001 && e.Code < 40100:
		return http.StatusBadRequest
	case e.Code >= 40101 && e.Code < 40200:
		return http.StatusUnauthorized
	case e.Code >= 40301 && e.Code < 40400:
		return http.StatusForbidden
	case e.Code >= 40401 && e.Code < 40500:
		return http.StatusNotFound
	case e.Code >= 40501 && e.Code < 40600:
		return http.StatusMethodNotAllowed
	case e.Code >= 40901 && e.Code < 41000:
		return http.StatusConflict
	case e.Code >= 42901 && e.Code < 43000:
		return http.StatusTooManyRequests
	case e.Code >= 50001 && e.Code < 50100:
		return http.StatusInternalServerError
	default:
		return http.StatusInternalServerError
	}
}

func NewError(code int, message string) *Error {
	if message == "" {
		message = GetMessage(code)
	}
	return &Error{
		Code:    code,
		Message: message,
	}
}

func NewErrorf(code int, format string, args ...interface{}) *Error {
	return &Error{
		Code:    code,
		Message: fmt.Sprintf(format, args...),
	}
}

func WrapError(code int, err error) *Error {
	if err == nil {
		return nil
	}
	return &Error{
		Code:    code,
		Message: GetMessage(code),
		Detail:  err.Error(),
		cause:   err,
	}
}

func WrapErrorf(code int, err error, format string, args ...interface{}) *Error {
	if err == nil {
		return nil
	}
	return &Error{
		Code:    code,
		Message: fmt.Sprintf(format, args...),
		Detail:  err.Error(),
		cause:   err,
	}
}

var (
	ErrInvalidParam     = NewError(CodeInvalidParam, "")
	ErrInvalidFormat    = NewError(CodeInvalidFormat, "")
	ErrMissingField     = NewError(CodeMissingField, "")
	ErrUnauthorized      = NewError(CodeUnauthorized, "")
	ErrTokenExpired     = NewError(CodeTokenExpired, "")
	ErrForbidden        = NewError(CodeForbidden, "")
	ErrNotFound         = NewError(CodeNotFound, "")
	ErrRecordNotFound   = NewError(CodeRecordNotFound, "")
	ErrMethodNotAllowed = NewError(CodeMethodNotAllowed, "")
	ErrConflict         = NewError(CodeConflict, "")
	ErrRateLimited      = NewError(CodeRateLimited, "")
	ErrInternal         = NewError(CodeInternalError, "")
	ErrDatabase         = NewError(CodeDatabaseError, "")
	ErrEncryption       = NewError(CodeEncryptionError, "")
	ErrDecryption       = NewError(CodeDecryptionError, "")
	ErrFileProcess      = NewError(CodeFileProcessError, "")
)

func IsErrorCode(err error, code int) bool {
	var e *Error
	if errors.As(err, &e) {
		return e.Code == code
	}
	return false
}

func IsError(err error, target *Error) bool {
	if err == nil || target == nil {
		return false
	}
	return IsErrorCode(err, target.Code)
}

func AsError(err error) (*Error, bool) {
	var e *Error
	if errors.As(err, &e) {
		return e, true
	}
	return nil, false
}