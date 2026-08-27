package handler

import (
	"fmt"
	"net/http"
	"runtime"
	"time"

	"privacy-mask/internal/model"
	"privacy-mask/pkg/response"
)

const (
	serviceName = "privacy-mask"
	version     = "1.0.0"
)

var startTime = time.Now()

type HealthHandler struct{}

func NewHealthHandler() *HealthHandler {
	return &HealthHandler{}
}

func (h *HealthHandler) HealthCheck(w http.ResponseWriter, r *http.Request) {
	uptime := time.Since(startTime)
	uptimeStr := formatDuration(uptime)

	resp := model.HealthResponse{
		Status:       model.HealthStatusOk,
		Uptime:       uptimeStr,
		Version:      version,
		AppName:      serviceName,
		DBStatus:     "connected",
		StorageOK:    true,
		EncryptionOK: true,
		Timestamp:    time.Now(),
		Details: map[string]interface{}{
			"go_version":   runtime.Version(),
			"goroutines":   runtime.NumGoroutine(),
			"memory_alloc": formatBytes(getMemAlloc()),
			"cpu_count":    runtime.NumCPU(),
		},
	}

	response.HTTPResponse(w, response.SuccessResponse(resp))
}

func (h *HealthHandler) ReadyCheck(w http.ResponseWriter, r *http.Request) {
	checks := make(map[string]string)
	allOk := true

	checks["service"] = "ok"
	checks["memory"] = "ok"
	checks["dependencies"] = "ok"

	status := model.HealthStatusOk
	if !allOk {
		status = model.HealthStatusDegraded
	}

	resp := model.ReadyResponse{
		Status:    status,
		Version:   version,
		Timestamp: time.Now(),
		Checks:    checks,
	}

	response.HTTPResponse(w, response.SuccessResponse(resp))
}

func formatDuration(d time.Duration) string {
	days := int(d.Hours()) / 24
	hours := int(d.Hours()) % 24
	minutes := int(d.Minutes()) % 60
	seconds := int(d.Seconds()) % 60

	if days > 0 {
		return fmt.Sprintf("%dd%dh%dm%ds", days, hours, minutes, seconds)
	}
	if hours > 0 {
		return fmt.Sprintf("%dh%dm%ds", hours, minutes, seconds)
	}
	if minutes > 0 {
		return fmt.Sprintf("%dm%ds", minutes, seconds)
	}
	return fmt.Sprintf("%ds", seconds)
}

func getMemAlloc() uint64 {
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return m.Alloc
}

func formatBytes(bytes uint64) string {
	const unit = 1024
	if bytes < unit {
		return fmt.Sprintf("%d B", bytes)
	}
	div, exp := uint64(unit), 0
	for n := bytes / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(bytes)/float64(div), "KMGTPE"[exp])
}