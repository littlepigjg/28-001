package fieldident

import (
	"context"
	"fmt"
	"strings"
	"sync"
)

type FieldInfo struct {
	ColumnName  string  `json:"column_name"`
	ColumnIndex int     `json:"column_index"`
	Sensitivity string  `json:"sensitivity"`
	Category    string  `json:"category"`
	Confidence  float64 `json:"confidence"`
	DetectedBy  string  `json:"detected_by"`
	PatternName string  `json:"pattern_name"`
	Manual      bool    `json:"manual"`
}

type DetectRequest struct {
	ColumnNames []string               `json:"column_names"`
	SampleData  map[string][]string    `json:"sample_data"`
	Overrides   map[string]FieldInfo   `json:"overrides"`
	Context     context.Context        `json:"-"`
}

type DetectResult struct {
	Fields  []FieldInfo           `json:"fields"`
	Summary DetectionSummary      `json:"summary"`
	Errors  []string              `json:"errors,omitempty"`
}

type DetectionSummary struct {
	TotalColumns    int            `json:"total_columns"`
	DetectedColumns int            `json:"detected_columns"`
	ByCategory      map[string]int `json:"by_category"`
	HighRiskCount   int            `json:"high_risk_count"`
	MediumRiskCount int            `json:"medium_risk_count"`
	LowRiskCount    int            `json:"low_risk_count"`
}

type FieldIdentifier struct {
	matcher    *PatternMatcher
	mu         sync.RWMutex
	overrides  map[string]FieldInfo
	riskLevels map[string]string
}

func NewFieldIdentifier() *FieldIdentifier {
	fi := &FieldIdentifier{
		matcher:   NewPatternMatcher(),
		overrides: make(map[string]FieldInfo),
		riskLevels: map[string]string{
			"phone":              "high",
			"id_card":            "high",
			"email":              "medium",
			"bank_card":          "high",
			"credit_card_cvv":    "high",
			"credit_card_expiry": "high",
			"ssn":                "high",
			"passport":           "high",
			"address":            "medium",
			"real_name":          "medium",
			"password":           "high",
			"ip_address":         "low",
			"credit_card":        "high",
			"phone_verification": "high",
			"latitude_longitude": "low",
		},
	}
	return fi
}

func (fi *FieldIdentifier) SetOverride(columnName string, info FieldInfo) {
	fi.mu.Lock()
	defer fi.mu.Unlock()
	info.Manual = true
	fi.overrides[strings.ToLower(columnName)] = info
}

func (fi *FieldIdentifier) RemoveOverride(columnName string) {
	fi.mu.Lock()
	defer fi.mu.Unlock()
	delete(fi.overrides, strings.ToLower(columnName))
}

func (fi *FieldIdentifier) GetOverrides() map[string]FieldInfo {
	fi.mu.RLock()
	defer fi.mu.RUnlock()
	result := make(map[string]FieldInfo)
	for k, v := range fi.overrides {
		result[k] = v
	}
	return result
}

func (fi *FieldIdentifier) DetectColumn(columnName string, sampleData []string) FieldInfo {
	fi.mu.RLock()
	if override, ok := fi.overrides[strings.ToLower(columnName)]; ok {
		fi.mu.RUnlock()
		return override
	}
	fi.mu.RUnlock()

	info := FieldInfo{
		ColumnName: columnName,
		Confidence: 0,
		DetectedBy: "none",
		Sensitivity: "none",
	}

	keywordMatches := fi.matcher.MatchByKeywords(columnName)
	if len(keywordMatches) > 0 {
		bestMatch := fi.selectBestMatch(keywordMatches, nil)
		if bestMatch != nil {
			info = fi.buildFieldInfo(columnName, bestMatch, "keyword")
		}
	}

	if len(sampleData) > 0 && info.Confidence < 0.7 {
		regexMatches := fi.detectBySampleData(sampleData)
		if len(regexMatches) > 0 {
			bestMatch := fi.selectBestMatch(regexMatches, keywordMatches)
			if bestMatch != nil {
				regexInfo := fi.buildFieldInfo(columnName, bestMatch, "regex")
				if regexInfo.Confidence > info.Confidence {
					info = regexInfo
				}
			}
		}
	}

	return info
}

func (fi *FieldIdentifier) detectBySampleData(sampleData []string) []FieldPattern {
	scoreBoard := make(map[string]*struct {
		totalScore    float64
		matchedCount  int
		patterns      []FieldPattern
	})

	sampleSize := len(sampleData)
	maxSamples := 20
	checkSize := sampleSize
	if checkSize > maxSamples {
		checkSize = maxSamples
	}

	for i := 0; i < checkSize; i++ {
		value := strings.TrimSpace(sampleData[i])
		if value == "" {
			continue
		}
		matches := fi.matcher.MatchByRegex(value)
		for _, m := range matches {
			key := m.Name
			if scoreBoard[key] == nil {
				scoreBoard[key] = &struct {
					totalScore   float64
					matchedCount int
					patterns     []FieldPattern
				}{patterns: []FieldPattern{m}}
			}
			scoreBoard[key].matchedCount++
			scoreBoard[key].totalScore += m.Confidence
		}
	}

	var result []FieldPattern
	threshold := 0.3
	if checkSize > 0 {
		for _, s := range scoreBoard {
			ratio := float64(s.matchedCount) / float64(checkSize)
			combinedScore := ratio * 0.6 + s.totalScore/float64(checkSize)*0.4
			if combinedScore >= threshold && len(s.patterns) > 0 {
				best := s.patterns[0]
				best.Confidence = combinedScore
				result = append(result, best)
			}
		}
	}

	return result
}

func (fi *FieldIdentifier) selectBestMatch(matches []FieldPattern, keywordMatches []FieldPattern) *FieldPattern {
	if len(matches) == 0 {
		return nil
	}

	best := &matches[0]
	bestScore := fi.computeScore(best, keywordMatches)

	for i := 1; i < len(matches); i++ {
		score := fi.computeScore(&matches[i], keywordMatches)
		if score > bestScore {
			bestScore = score
			best = &matches[i]
		}
	}

	return best
}

func (fi *FieldIdentifier) computeScore(pattern *FieldPattern, keywordMatches []FieldPattern) float64 {
	score := pattern.Confidence

	for _, km := range keywordMatches {
		if km.Name == pattern.Name {
			score += 0.2
			break
		}
	}

	riskBonus := 0.0
	if level, ok := fi.riskLevels[pattern.Category]; ok {
		switch level {
		case "high":
			riskBonus = 0.15
		case "medium":
			riskBonus = 0.1
		case "low":
			riskBonus = 0.05
		}
	}

	return score + riskBonus
}

func (fi *FieldIdentifier) buildFieldInfo(columnName string, pattern *FieldPattern, detectedBy string) FieldInfo {
	riskLevel := "low"
	if level, ok := fi.riskLevels[pattern.Category]; ok {
		riskLevel = level
	}

	return FieldInfo{
		ColumnName:  columnName,
		Sensitivity: riskLevel,
		Category:    pattern.Category,
		Confidence:  pattern.Confidence,
		DetectedBy:  detectedBy,
		PatternName: pattern.Name,
		Manual:      false,
	}
}

func (fi *FieldIdentifier) DetectFields(req *DetectRequest) (*DetectResult, error) {
	if req == nil {
		return nil, fmt.Errorf("detect request is nil")
	}

	if req.Context != nil {
		select {
		case <-req.Context.Done():
			return nil, req.Context.Err()
		default:
		}
	}

	if len(req.ColumnNames) == 0 {
		return nil, fmt.Errorf("column names list is empty")
	}

	fields := make([]FieldInfo, 0, len(req.ColumnNames))
	byCategory := make(map[string]int)

	for idx, col := range req.ColumnNames {
		if req.Context != nil {
			select {
			case <-req.Context.Done():
				return nil, req.Context.Err()
			default:
			}
		}

		samples := req.SampleData[col]

		if override, ok := req.Overrides[col]; ok {
			override.ColumnName = col
			override.ColumnIndex = idx
			override.Manual = true
			fields = append(fields, override)
			if override.Category != "" {
				byCategory[override.Category]++
			}
			continue
		}

		info := fi.DetectColumn(col, samples)
		info.ColumnName = col
		info.ColumnIndex = idx
		fields = append(fields, info)

		if info.Category != "" {
			byCategory[info.Category]++
		}
	}

	summary := DetectionSummary{
		TotalColumns: len(req.ColumnNames),
		ByCategory:   byCategory,
	}

	for _, f := range fields {
		if f.Sensitivity != "none" && f.Category != "" {
			summary.DetectedColumns++
		}
		switch f.Sensitivity {
		case "high":
			summary.HighRiskCount++
		case "medium":
			summary.MediumRiskCount++
		case "low":
			summary.LowRiskCount++
		}
	}

	result := &DetectResult{
		Fields:  fields,
		Summary: summary,
	}

	return result, nil
}

func (fi *FieldIdentifier) BatchDetect(ctx context.Context, columns []string, sampleData map[string][]string) (*DetectResult, error) {
	req := &DetectRequest{
		ColumnNames: columns,
		SampleData:  sampleData,
		Overrides:   fi.GetOverrides(),
		Context:     ctx,
	}
	return fi.DetectFields(req)
}

func (fi *FieldIdentifier) GetRiskLevel(category string) string {
	if level, ok := fi.riskLevels[category]; ok {
		return level
	}
	return "low"
}

func (fi *FieldIdentifier) SetRiskLevel(category, level string) error {
	fi.mu.Lock()
	defer fi.mu.Unlock()

	level = strings.ToLower(strings.TrimSpace(level))
	switch level {
	case "high", "medium", "low":
	default:
		return fmt.Errorf("invalid risk level: %s, must be high, medium, or low", level)
	}

	fi.riskLevels[category] = level
	return nil
}

func (fi *FieldIdentifier) ListRiskLevels() map[string]string {
	fi.mu.RLock()
	defer fi.mu.RUnlock()
	result := make(map[string]string)
	for k, v := range fi.riskLevels {
		result[k] = v
	}
	return result
}

func (fi *FieldIdentifier) GetSupportedCategories() []string {
	return fi.matcher.ListCategories()
}