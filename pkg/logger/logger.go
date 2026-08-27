package logger

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"runtime"
	"strings"
	"sync"
	"time"
)

type Level int

const (
	LevelDebug Level = iota
	LevelInfo
	LevelWarn
	LevelError
	LevelFatal
)

var levelNames = map[Level]string{
	LevelDebug: "DEBUG",
	LevelInfo:  "INFO",
	LevelWarn:  "WARN",
	LevelError: "ERROR",
	LevelFatal: "FATAL",
}

func (l Level) String() string {
	if name, ok := levelNames[l]; ok {
		return name
	}
	return "UNKNOWN"
}

func (l Level) MarshalJSON() ([]byte, error) {
	return []byte(fmt.Sprintf(`"%s"`, l.String())), nil
}

type Entry struct {
	Level   Level                  `json:"level"`
	Time    string                 `json:"time"`
	Message string                 `json:"message"`
	Source  string                 `json:"source,omitempty"`
	Fields  map[string]interface{} `json:"fields,omitempty"`
}

type Logger struct {
	mu      sync.Mutex
	level   Level
	output  io.Writer
	fields  map[string]interface{}
	showSrc bool
}

var (
	globalLogger   *Logger
	globalLoggerMu sync.Mutex
)

func init() {
	globalLogger = &Logger{
		level:   LevelInfo,
		output:  os.Stdout,
		fields:  make(map[string]interface{}),
		showSrc: true,
	}
}

func NewLogger() *Logger {
	return &Logger{
		level:   LevelInfo,
		output:  os.Stdout,
		fields:  make(map[string]interface{}),
		showSrc: true,
	}
}

func SetLevel(level Level) {
	globalLoggerMu.Lock()
	defer globalLoggerMu.Unlock()
	globalLogger.level = level
}

func SetOutput(w io.Writer) {
	globalLoggerMu.Lock()
	defer globalLoggerMu.Unlock()
	globalLogger.output = w
}

func SetShowSource(show bool) {
	globalLoggerMu.Lock()
	defer globalLoggerMu.Unlock()
	globalLogger.showSrc = show
}

func GetLogger() *Logger {
	globalLoggerMu.Lock()
	defer globalLoggerMu.Unlock()
	return globalLogger
}

func (l *Logger) SetLevel(level Level) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.level = level
}

func (l *Logger) SetOutput(w io.Writer) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.output = w
}

func (l *Logger) WithFields(fields map[string]interface{}) *Logger {
	l.mu.Lock()
	defer l.mu.Unlock()
	newFields := make(map[string]interface{}, len(l.fields)+len(fields))
	for k, v := range l.fields {
		newFields[k] = v
	}
	for k, v := range fields {
		newFields[k] = v
	}
	return &Logger{
		level:   l.level,
		output:  l.output,
		fields:  newFields,
		showSrc: l.showSrc,
	}
}

func WithFields(fields map[string]interface{}) *Logger {
	return globalLogger.WithFields(fields)
}

func (l *Logger) log(level Level, callDepth int, msg string) {
	l.mu.Lock()
	defer l.mu.Unlock()

	if level < l.level {
		return
	}

	now := time.Now().Format("2006-01-02T15:04:05.000Z07:00")

	entry := Entry{
		Level:   level,
		Time:    now,
		Message: msg,
		Fields:  l.fields,
	}

	if l.showSrc {
		if _, file, line, ok := runtime.Caller(callDepth); ok {
			parts := strings.Split(file, "/")
			shortFile := file
			if len(parts) > 2 {
				shortFile = parts[len(parts)-2] + "/" + parts[len(parts)-1]
			}
			entry.Source = fmt.Sprintf("%s:%d", shortFile, line)
		}
	}

	data, err := json.Marshal(entry)
	if err != nil {
		fallback := fmt.Sprintf(`{"level":"%s","time":"%s","message":"%s"}`, levelNames[level], now, msg)
		_, _ = fmt.Fprintln(l.output, fallback)
		return
	}

	_, _ = fmt.Fprintln(l.output, string(data))

	if level == LevelFatal {
		os.Exit(1)
	}
}

func (l *Logger) Debug(args ...interface{})                 { l.log(LevelDebug, 2, fmt.Sprint(args...)) }
func (l *Logger) Debugf(format string, args ...interface{}) { l.log(LevelDebug, 2, fmt.Sprintf(format, args...)) }
func (l *Logger) Debugln(args ...interface{})              { l.log(LevelDebug, 2, fmt.Sprintln(args...)) }

func (l *Logger) Info(args ...interface{})                 { l.log(LevelInfo, 2, fmt.Sprint(args...)) }
func (l *Logger) Infof(format string, args ...interface{}) { l.log(LevelInfo, 2, fmt.Sprintf(format, args...)) }
func (l *Logger) Infoln(args ...interface{})              { l.log(LevelInfo, 2, fmt.Sprintln(args...)) }

func (l *Logger) Warn(args ...interface{})                 { l.log(LevelWarn, 2, fmt.Sprint(args...)) }
func (l *Logger) Warnf(format string, args ...interface{}) { l.log(LevelWarn, 2, fmt.Sprintf(format, args...)) }
func (l *Logger) Warnln(args ...interface{})              { l.log(LevelWarn, 2, fmt.Sprintln(args...)) }

func (l *Logger) Error(args ...interface{})                 { l.log(LevelError, 2, fmt.Sprint(args...)) }
func (l *Logger) Errorf(format string, args ...interface{}) { l.log(LevelError, 2, fmt.Sprintf(format, args...)) }
func (l *Logger) Errorln(args ...interface{})              { l.log(LevelError, 2, fmt.Sprintln(args...)) }

func (l *Logger) Fatal(args ...interface{})                 { l.log(LevelFatal, 2, fmt.Sprint(args...)) }
func (l *Logger) Fatalf(format string, args ...interface{}) { l.log(LevelFatal, 2, fmt.Sprintf(format, args...)) }
func (l *Logger) Fatalln(args ...interface{})              { l.log(LevelFatal, 2, fmt.Sprintln(args...)) }

func Debug(args ...interface{})                 { globalLogger.log(LevelDebug, 2, fmt.Sprint(args...)) }
func Debugf(format string, args ...interface{}) { globalLogger.log(LevelDebug, 2, fmt.Sprintf(format, args...)) }
func Debugln(args ...interface{})              { globalLogger.log(LevelDebug, 2, fmt.Sprintln(args...)) }

func Info(args ...interface{})                 { globalLogger.log(LevelInfo, 2, fmt.Sprint(args...)) }
func Infof(format string, args ...interface{}) { globalLogger.log(LevelInfo, 2, fmt.Sprintf(format, args...)) }
func Infoln(args ...interface{})              { globalLogger.log(LevelInfo, 2, fmt.Sprintln(args...)) }

func Warn(args ...interface{})                 { globalLogger.log(LevelWarn, 2, fmt.Sprint(args...)) }
func Warnf(format string, args ...interface{}) { globalLogger.log(LevelWarn, 2, fmt.Sprintf(format, args...)) }
func Warnln(args ...interface{})              { globalLogger.log(LevelWarn, 2, fmt.Sprintln(args...)) }

func Error(args ...interface{})                 { globalLogger.log(LevelError, 2, fmt.Sprint(args...)) }
func Errorf(format string, args ...interface{}) { globalLogger.log(LevelError, 2, fmt.Sprintf(format, args...)) }
func Errorln(args ...interface{})              { globalLogger.log(LevelError, 2, fmt.Sprintln(args...)) }

func Fatal(args ...interface{})                 { globalLogger.log(LevelFatal, 2, fmt.Sprint(args...)) }
func Fatalf(format string, args ...interface{}) { globalLogger.log(LevelFatal, 2, fmt.Sprintf(format, args...)) }
func Fatalln(args ...interface{})              { globalLogger.log(LevelFatal, 2, fmt.Sprintln(args...)) }

func (l *Logger) Sync() error { return nil }
func Sync() error             { return globalLogger.Sync() }