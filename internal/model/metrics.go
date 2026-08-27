package model

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
)

var (
	ErrInvalidMetricName   = errors.New("invalid metric name")
	ErrInvalidAlertConfig  = errors.New("invalid alert configuration")
	ErrAlertNotFound       = errors.New("alert not found")
	ErrThresholdExceeded   = errors.New("metric threshold exceeded")
)

const (
	MetricTypeCounter   = "counter"
	MetricTypeGauge     = "gauge"
	MetricTypeHistogram = "histogram"
	MetricTypeSummary   = "summary"

	AlertSeverityInfo    = "info"
	AlertSeverityWarning = "warning"
	AlertSeverityError   = "error"
	AlertSeverityCritical = "critical"

	AlertStatusActive    = "active"
	AlertStatusPaused    = "paused"
	AlertStatusTriggered = "triggered"
	AlertStatusResolved  = "resolved"
)

type MetricData struct {
	Name        string            `json:"name"`
	Type        string            `json:"type"`
	Value       float64           `json:"value"`
	Unit        string            `json:"unit"`
	Timestamp   time.Time         `json:"timestamp"`
	Labels      map[string]string `json:"labels,omitempty"`
	Description string            `json:"description,omitempty"`
}

type PerformanceIndicator struct {
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Value       float64   `json:"value"`
	Target      float64   `json:"target"`
	Unit        string    `json:"unit"`
	Current     float64   `json:"current"`
	LastUpdated time.Time `json:"lastUpdated"`
	Trend       string    `json:"trend"`
}

type AlertThreshold struct {
	ID          string    `json:"id"`
	MetricName  string    `json:"metricName"`
	Condition   string    `json:"condition"`
	Threshold   float64   `json:"threshold"`
	Severity    string    `json:"severity"`
	Status      string    `json:"status"`
	Description string    `json:"description,omitempty"`
	TriggeredAt *time.Time `json:"triggeredAt,omitempty"`
	ResolvedAt  *time.Time `json:"resolvedAt,omitempty"`
	CurrentValue float64  `json:"currentValue,omitempty"`
}

type DashboardData struct {
	GeneratedAt      time.Time                     `json:"generatedAt"`
	PeriodStart      time.Time                     `json:"periodStart"`
	PeriodEnd        time.Time                     `json:"periodEnd"`
	Metrics          []MetricData                  `json:"metrics"`
	Indicators       []PerformanceIndicator        `json:"indicators"`
	ActiveAlerts     []AlertThreshold              `json:"activeAlerts"`
	Summary          DashboardSummary             `json:"summary"`
	CustomData       map[string]interface{}       `json:"customData,omitempty"`
}

type DashboardSummary struct {
	TotalMetrics    int     `json:"totalMetrics"`
	ActiveAlerts    int     `json:"activeAlerts"`
	CriticalAlerts  int     `json:"criticalAlerts"`
	WarningAlerts   int     `json:"warningAlerts"`
	HealthScore     float64 `json:"healthScore"`
	DataPointCount  int64   `json:"dataPointCount"`
	AvgValue        float64 `json:"avgValue"`
	MaxValue        float64 `json:"maxValue"`
	MinValue        float64 `json:"minValue"`
}

type MetricStore struct {
	mu      sync.RWMutex
	metrics map[string]*metricEntry
	alerts  map[string]*AlertThreshold
	maxHistory int
}

type metricEntry struct {
	metric   MetricData
	history  []MetricData
	alerts   []string
}

func NewMetricStore() *MetricStore {
	return &MetricStore{
		metrics:   make(map[string]*metricEntry),
		alerts:    make(map[string]*AlertThreshold),
		maxHistory: 1000,
	}
}

func (ms *MetricStore) Record(metric MetricData) error {
	if metric.Name == "" {
		return ErrInvalidMetricName
	}

	if metric.Timestamp.IsZero() {
		metric.Timestamp = time.Now()
	}

	ms.mu.Lock()
	defer ms.mu.Unlock()

	entry, exists := ms.metrics[metric.Name]
	if !exists {
		entry = &metricEntry{
			metric:  metric,
			history: make([]MetricData, 0, ms.maxHistory),
			alerts:  make([]string, 0),
		}
		ms.metrics[metric.Name] = entry
	}

	entry.metric = metric
	entry.history = append(entry.history, metric)
	if len(entry.history) > ms.maxHistory {
		entry.history = entry.history[len(entry.history)-ms.maxHistory:]
	}

	return nil
}

func (ms *MetricStore) GetMetric(name string) (*MetricData, error) {
	ms.mu.RLock()
	defer ms.mu.RUnlock()

	entry, exists := ms.metrics[name]
	if !exists {
		return nil, fmt.Errorf("metric not found: %s", name)
	}
	return &entry.metric, nil
}

func (ms *MetricStore) GetHistory(name string) ([]MetricData, error) {
	ms.mu.RLock()
	defer ms.mu.RUnlock()

	entry, exists := ms.metrics[name]
	if !exists {
		return nil, fmt.Errorf("metric not found: %s", name)
	}
	return entry.history, nil
}

func (ms *MetricStore) ListMetrics() []MetricData {
	ms.mu.RLock()
	defer ms.mu.RUnlock()

	result := make([]MetricData, 0, len(ms.metrics))
	for _, entry := range ms.metrics {
		result = append(result, entry.metric)
	}

	sort.Slice(result, func(i, j int) bool {
		return result[i].Name < result[j].Name
	})

	return result
}

func (ms *MetricStore) RegisterAlert(alert AlertThreshold) error {
	if alert.ID == "" {
		return errors.New("alert ID cannot be empty")
	}
	if alert.MetricName == "" {
		return ErrInvalidAlertConfig
	}
	alert.Status = AlertStatusActive

	ms.mu.Lock()
	defer ms.mu.Unlock()

	ms.alerts[alert.ID] = &alert

	if entry, exists := ms.metrics[alert.MetricName]; exists {
		entry.alerts = append(entry.alerts, alert.ID)
	}

	return nil
}

func (ms *MetricStore) UpdateAlert(alertID string, status string) error {
	ms.mu.Lock()
	defer ms.mu.Unlock()

	alert, exists := ms.alerts[alertID]
	if !exists {
		return fmt.Errorf("%w: %s", ErrAlertNotFound, alertID)
	}

	alert.Status = status
	alert.CurrentValue = 0

	if status == AlertStatusTriggered {
		now := time.Now()
		alert.TriggeredAt = &now
	} else if status == AlertStatusResolved {
		now := time.Now()
		alert.ResolvedAt = &now
	}

	return nil
}

func (ms *MetricStore) DeleteAlert(alertID string) error {
	ms.mu.Lock()
	defer ms.mu.Unlock()

	alert, exists := ms.alerts[alertID]
	if !exists {
		return fmt.Errorf("%w: %s", ErrAlertNotFound, alertID)
	}

	if entry, exists := ms.metrics[alert.MetricName]; exists {
		newAlerts := make([]string, 0)
		for _, a := range entry.alerts {
			if a != alertID {
				newAlerts = append(newAlerts, a)
			}
		}
		entry.alerts = newAlerts
	}

	delete(ms.alerts, alertID)
	return nil
}

func (ms *MetricStore) ListAlerts() []AlertThreshold {
	ms.mu.RLock()
	defer ms.mu.RUnlock()

	result := make([]AlertThreshold, 0, len(ms.alerts))
	for _, alert := range ms.alerts {
		result = append(result, *alert)
	}

	sort.Slice(result, func(i, j int) bool {
		if result[i].Severity == result[j].Severity {
			return result[i].MetricName < result[j].MetricName
		}
		return alertSeverityOrder(result[i].Severity) > alertSeverityOrder(result[j].Severity)
	})

	return result
}

func alertSeverityOrder(severity string) int {
	switch severity {
	case AlertSeverityCritical:
		return 4
	case AlertSeverityError:
		return 3
	case AlertSeverityWarning:
		return 2
	case AlertSeverityInfo:
		return 1
	default:
		return 0
	}
}

func (ms *MetricStore) CheckAlerts(metricName string) []AlertThreshold {
	ms.mu.RLock()
	defer ms.mu.RUnlock()

	entry, exists := ms.metrics[metricName]
	if !exists {
		return nil
	}

	value := entry.metric.Value
	var triggered []AlertThreshold

	for _, alertID := range entry.alerts {
		alert, exists := ms.alerts[alertID]
		if !exists || alert.Status != AlertStatusActive {
			continue
		}

		if evaluateCondition(alert.Condition, value, alert.Threshold) {
			alert.CurrentValue = value
			alert.Status = AlertStatusTriggered
			now := time.Now()
			alert.TriggeredAt = &now
			triggered = append(triggered, *alert)
		}
	}

	return triggered
}

func evaluateCondition(condition string, value, threshold float64) bool {
	switch strings.ToLower(condition) {
	case ">", "gt":
		return value > threshold
	case ">=", "gte":
		return value >= threshold
	case "<", "lt":
		return value < threshold
	case "<=", "lte":
		return value <= threshold
	case "==", "eq":
		return value == threshold
	case "!=", "neq":
		return value != threshold
	default:
		return false
	}
}

func (ms *MetricStore) GenerateDashboard(ctx context.Context, periodStart, periodEnd time.Time) (*DashboardData, error) {
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	default:
	}

	ms.mu.RLock()
	defer ms.mu.RUnlock()

	metrics := make([]MetricData, 0, len(ms.metrics))
	activeAlerts := make([]AlertThreshold, 0)
	var dataPoints int64
	var sum float64
	var maxVal float64
	var minVal float64
	first := true

	for _, entry := range ms.metrics {
		metrics = append(metrics, entry.metric)
		dataPoints += int64(len(entry.history))
		sum += entry.metric.Value
		if first {
			maxVal = entry.metric.Value
			minVal = entry.metric.Value
			first = false
		} else {
			if entry.metric.Value > maxVal {
				maxVal = entry.metric.Value
			}
			if entry.metric.Value < minVal {
				minVal = entry.metric.Value
			}
		}

		for _, alertID := range entry.alerts {
			if alert, exists := ms.alerts[alertID]; exists && alert.Status == AlertStatusTriggered {
				activeAlerts = append(activeAlerts, *alert)
			}
		}
	}

	avgVal := 0.0
	if len(metrics) > 0 {
		avgVal = sum / float64(len(metrics))
	}

	criticalCount := 0
	warningCount := 0
	for _, alert := range activeAlerts {
		if alert.Severity == AlertSeverityCritical {
			criticalCount++
		} else if alert.Severity == AlertSeverityWarning {
			warningCount++
		}
	}

	healthScore := 100.0
	if criticalCount > 0 {
		healthScore -= float64(criticalCount) * 25
	}
	if warningCount > 0 {
		healthScore -= float64(warningCount) * 10
	}
	if healthScore < 0 {
		healthScore = 0
	}

	indicators := ms.calculateIndicators()

	return &DashboardData{
		GeneratedAt: time.Now(),
		PeriodStart: periodStart,
		PeriodEnd:   periodEnd,
		Metrics:     metrics,
		Indicators:  indicators,
		ActiveAlerts: activeAlerts,
		Summary: DashboardSummary{
			TotalMetrics:   len(metrics),
			ActiveAlerts:   len(activeAlerts),
			CriticalAlerts: criticalCount,
			WarningAlerts:  warningCount,
			HealthScore:    healthScore,
			DataPointCount: dataPoints,
			AvgValue:       avgVal,
			MaxValue:       maxVal,
			MinValue:       minVal,
		},
	}, nil
}

func (ms *MetricStore) calculateIndicators() []PerformanceIndicator {
	var indicators []PerformanceIndicator

	for name, entry := range ms.metrics {
		if len(entry.history) < 2 {
			continue
		}

		firstValue := entry.history[0].Value
		lastValue := entry.metric.Value
		changePercent := 0.0
		if firstValue != 0 {
			changePercent = (lastValue - firstValue) / firstValue * 100
		}

		trend := "stable"
		if changePercent > 5 {
			trend = "increasing"
		} else if changePercent < -5 {
			trend = "decreasing"
		}

		target := lastValue * 1.1

		indicators = append(indicators, PerformanceIndicator{
			Name:        name,
			Description: entry.metric.Description,
			Value:       lastValue,
			Target:      target,
			Unit:        entry.metric.Unit,
			Current:     lastValue,
			LastUpdated: entry.metric.Timestamp,
			Trend:       trend,
		})
	}

	sort.Slice(indicators, func(i, j int) bool {
		return indicators[i].Name < indicators[j].Name
	})

	return indicators
}

func (ms *MetricStore) ClearHistory(name string) error {
	ms.mu.Lock()
	defer ms.mu.Unlock()

	entry, exists := ms.metrics[name]
	if !exists {
		return fmt.Errorf("metric not found: %s", name)
	}

	entry.history = make([]MetricData, 0, ms.maxHistory)
	return nil
}

func (ms *MetricStore) ResetMetric(name string) error {
	ms.mu.Lock()
	defer ms.mu.Unlock()

	entry, exists := ms.metrics[name]
	if !exists {
		return fmt.Errorf("metric not found: %s", name)
	}

	entry.metric.Value = 0
	entry.metric.Timestamp = time.Now()
	entry.history = make([]MetricData, 0, ms.maxHistory)
	return nil
}

func (ms *MetricStore) DeleteMetric(name string) error {
	ms.mu.Lock()
	defer ms.mu.Unlock()

	entry, exists := ms.metrics[name]
	if !exists {
		return fmt.Errorf("metric not found: %s", name)
	}

	for _, alertID := range entry.alerts {
		delete(ms.alerts, alertID)
	}

	delete(ms.metrics, name)
	return nil
}

func (ms *MetricStore) GetMetricCount() int {
	ms.mu.RLock()
	defer ms.mu.RUnlock()
	return len(ms.metrics)
}

func (ms *MetricStore) GetAlertCount() int {
	ms.mu.RLock()
	defer ms.mu.RUnlock()
	return len(ms.alerts)
}

func NewCounterMetric(name string, value float64, labels map[string]string) *MetricData {
	return &MetricData{
		Name:      name,
		Type:      MetricTypeCounter,
		Value:     value,
		Unit:      "count",
		Timestamp: time.Now(),
		Labels:    labels,
	}
}

func NewGaugeMetric(name string, value float64, unit string) *MetricData {
	return &MetricData{
		Name:      name,
		Type:      MetricTypeGauge,
		Value:     value,
		Unit:      unit,
		Timestamp: time.Now(),
	}
}

func NewHistogramMetric(name string, value float64, unit string) *MetricData {
	return &MetricData{
		Name:      name,
		Type:      MetricTypeHistogram,
		Value:     value,
		Unit:      unit,
		Timestamp: time.Now(),
	}
}

func NewPerformanceIndicator(name, description string, value, target float64, unit string) *PerformanceIndicator {
	return &PerformanceIndicator{
		Name:        name,
		Description: description,
		Value:       value,
		Target:      target,
		Unit:        unit,
		Current:     value,
		LastUpdated: time.Now(),
		Trend:       "stable",
	}
}

func NewAlertThreshold(metricName, condition string, threshold float64, severity string) *AlertThreshold {
	id := fmt.Sprintf("alert-%s-%d", metricName, time.Now().UnixNano())
	return &AlertThreshold{
		ID:         id,
		MetricName: metricName,
		Condition:  condition,
		Threshold:  threshold,
		Severity:   severity,
		Status:     AlertStatusActive,
	}
}
