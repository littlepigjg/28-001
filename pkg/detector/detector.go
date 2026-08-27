package detector

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
)

var (
	ErrEmptyInput       = errors.New("input text cannot be empty")
	ErrInvalidThreshold = errors.New("threshold must be between 0 and 1")
	ErrDetectorNotReady = errors.New("detector is not configured")
)

const (
	TypePhone    = "phone"
	TypeEmail    = "email"
	TypeIDCard   = "idcard"
	TypeBankCard = "bankcard"
	TypeName     = "name"
	TypeAddress  = "address"
	TypeIP       = "ip"
	TypePassword = "password"
	TypeCreditCard = "creditcard"
	TypePassport = "passport"
	TypeUnknown  = "unknown"

	SourceContent  = "content"
	SourceContext  = "context"
	SourceCombined = "combined"
)

type DetectionResult struct {
	Type        string  `json:"type"`
	Value       string  `json:"value"`
	Start       int     `json:"start"`
	End         int     `json:"end"`
	Confidence  float64 `json:"confidence"`
	Source      string  `json:"source"`
	Description string  `json:"description"`
	DetectedAt  time.Time `json:"detectedAt"`
}

type DetectionReport struct {
	Results       []DetectionResult `json:"results"`
	TotalDetections int              `json:"totalDetections"`
	HighRiskCount int              `json:"highRiskCount"`
	MediumRiskCount int             `json:"mediumRiskCount"`
	LowRiskCount  int              `json:"lowRiskCount"`
	DetectionTime time.Time        `json:"detectionTime"`
}

type ContentDetector struct {
	patterns     map[string]*regexp.Regexp
	threshold    float64
	minConfidence float64
	enabledTypes map[string]bool
}

func NewContentDetector() *ContentDetector {
	cd := &ContentDetector{
		patterns:     make(map[string]*regexp.Regexp),
		threshold:    0.7,
		minConfidence: 0.5,
		enabledTypes: make(map[string]bool),
	}

	cd.initDefaultPatterns()
	return cd
}

func (cd *ContentDetector) initDefaultPatterns() {
	cd.patterns[TypePhone] = regexp.MustCompile(`1[3-9]\d{9}`)
	cd.patterns[TypeEmail] = regexp.MustCompile(`[\w.-]+@[\w-]+\.[\w.-]+`)
	cd.patterns[TypeIDCard] = regexp.MustCompile(`[1-9]\d{5}(?:19|20)\d{2}(?:0[1-9]|1[0-2])(?:0[1-9]|[12]\d|3[01])\d{3}[\dXx]`)
	cd.patterns[TypeBankCard] = regexp.MustCompile(`[1-9]\d{14,18}`)
	cd.patterns[TypeIP] = regexp.MustCompile(`(?:(?:25[0-5]|2[0-4]\d|[01]?\d\d?)\.){3}(?:25[0-5]|2[0-4]\d|[01]?\d\d?)`)
	cd.patterns[TypeCreditCard] = regexp.MustCompile(`\d{13,19}`)
	cd.patterns[TypePassport] = regexp.MustCompile(`[EeGg]\d{8}`)
	cd.patterns[TypePassword] = regexp.MustCompile(`(?i)(password|pwd|passwd|secret|token|key)\s*[:=]\s*['"]?[\w!@#$%^&*()_+\-=\[\]{};':"\\|,.<>/?]{6,}['"]?`)

	for k := range cd.patterns {
		cd.enabledTypes[k] = true
	}
}

func (cd *ContentDetector) SetThreshold(threshold float64) error {
	if threshold < 0 || threshold > 1 {
		return ErrInvalidThreshold
	}
	cd.threshold = threshold
	return nil
}

func (cd *ContentDetector) SetMinConfidence(confidence float64) error {
	if confidence < 0 || confidence > 1 {
		return ErrInvalidThreshold
	}
	cd.minConfidence = confidence
	return nil
}

func (cd *ContentDetector) EnableType(dType string, enable bool) {
	cd.enabledTypes[dType] = enable
}

func (cd *ContentDetector) AddPattern(dType, pattern string) error {
	re, err := regexp.Compile(pattern)
	if err != nil {
		return fmt.Errorf("invalid pattern for %s: %w", dType, err)
	}
	cd.patterns[dType] = re
	cd.enabledTypes[dType] = true
	return nil
}

func (cd *ContentDetector) Detect(input string) ([]DetectionResult, error) {
	if input == "" {
		return nil, ErrEmptyInput
	}

	var results []DetectionResult
	seen := make(map[string]bool)

	for dType, pattern := range cd.patterns {
		if !cd.enabledTypes[dType] {
			continue
		}

		matches := pattern.FindAllStringIndex(input, -1)
		for _, match := range matches {
			value := input[match[0]:match[1]]
			if seen[value+"_"+dType] {
				continue
			}
			seen[value+"_"+dType] = true

			confidence := cd.calculateConfidence(dType, value, input)
			if confidence < cd.minConfidence {
				continue
			}

			results = append(results, DetectionResult{
				Type:        dType,
				Value:       value,
				Start:       match[0],
				End:         match[1],
				Confidence:  confidence,
				Source:      SourceContent,
				Description: cd.getDescription(dType),
				DetectedAt:  time.Now(),
			})
		}
	}

	return results, nil
}

func (cd *ContentDetector) calculateConfidence(dType, value, context string) float64 {
	baseConfidence := cd.threshold

	switch dType {
	case TypePhone:
		baseConfidence = 0.9
		if len(value) == 11 {
			baseConfidence = 0.95
		}
	case TypeEmail:
		baseConfidence = 0.95
	case TypeIDCard:
		baseConfidence = 0.9
		if len(value) == 18 {
			baseConfidence = 0.98
		}
	case TypeBankCard:
		baseConfidence = 0.6
		if len(value) >= 15 && len(value) <= 19 {
			baseConfidence = 0.8
		}
	case TypeIP:
		baseConfidence = 0.9
	case TypeCreditCard:
		baseConfidence = 0.5
		if len(value) >= 13 && len(value) <= 19 {
			baseConfidence = 0.7
		}
	case TypePassword:
		baseConfidence = 0.85
	case TypePassport:
		baseConfidence = 0.9
	}

	lowerContext := strings.ToLower(context)
	contextBoosters := map[string]float64{
		"phone":    0.1,
		"mobile":   0.1,
		"tel":      0.05,
		"email":    0.1,
		"idcard":   0.1,
		"id card":  0.1,
		"身份证":   0.15,
		"bank":     0.08,
		"card":     0.08,
		"credit":   0.1,
		"password": 0.15,
		"secret":   0.15,
		"token":    0.1,
		"address":  0.1,
	}

	for keyword, boost := range contextBoosters {
		if strings.Contains(lowerContext, keyword) {
			baseConfidence += boost
		}
	}

	if baseConfidence > 1.0 {
		baseConfidence = 1.0
	}

	return baseConfidence
}

func (cd *ContentDetector) getDescription(dType string) string {
	descriptions := map[string]string{
		TypePhone:     "中国手机号",
		TypeEmail:     "电子邮箱地址",
		TypeIDCard:    "中国身份证号",
		TypeBankCard:  "银行卡号",
		TypeName:      "姓名",
		TypeAddress:   "地址信息",
		TypeIP:        "IP地址",
		TypePassword:  "密码或密钥",
		TypeCreditCard: "信用卡号",
		TypePassport:  "护照号码",
	}
	if desc, ok := descriptions[dType]; ok {
		return desc
	}
	return "未知类型敏感数据"
}

type ContextDetector struct {
	keywords     map[string][]string
	weightedScores map[string]float64
}

func NewContextDetector() *ContextDetector {
	return &ContextDetector{
		keywords: map[string][]string{
			TypePhone:    {"phone", "mobile", "tel", "电话", "手机", "联系方式"},
			TypeEmail:    {"email", "e-mail", "邮箱", "电子邮件"},
			TypeIDCard:   {"idcard", "id_card", "id number", "身份证", "证件号"},
			TypeBankCard: {"bankcard", "bank_card", "card number", "银行卡", "卡号"},
			TypeAddress:  {"address", "addr", "地址", "住址", "location"},
			TypeName:     {"name", "fullname", "姓名", "名字", "联系人"},
			TypePassword: {"password", "pwd", "secret", "密码", "口令", "密钥"},
			TypeCreditCard: {"credit_card", "cc_number", "信用卡"},
			TypePassport: {"passport", "护照"},
			TypeIP:       {"ip", "ipaddress", "ip_address", "ip地址"},
		},
		weightedScores: map[string]float64{
			TypePhone:    0.8,
			TypeEmail:    0.85,
			TypeIDCard:   0.9,
			TypeBankCard: 0.7,
			TypeAddress:  0.6,
			TypeName:     0.5,
			TypePassword: 0.9,
			TypeCreditCard: 0.7,
			TypePassport: 0.85,
			TypeIP:       0.8,
		},
	}
}

func (cd *ContextDetector) DetectByContext(fieldName string, sampleValues []string) DetectionResult {
	lowerName := strings.ToLower(fieldName)

	for dType, keywords := range cd.keywords {
		for _, keyword := range keywords {
			if strings.Contains(lowerName, strings.ToLower(keyword)) {
				confidence := cd.weightedScores[dType]
				if len(sampleValues) > 0 {
					avgLen := 0
					for _, v := range sampleValues {
						avgLen += len(v)
					}
					avgLen /= len(sampleValues)

					switch dType {
					case TypePhone:
						if avgLen >= 7 && avgLen <= 15 {
							confidence += 0.1
						}
					case TypeEmail:
						if avgLen >= 10 {
							confidence += 0.05
						}
					case TypeIDCard:
						if avgLen >= 15 && avgLen <= 20 {
							confidence += 0.05
						}
					case TypeBankCard:
						if avgLen >= 14 && avgLen <= 20 {
							confidence += 0.1
						}
					}
				}

				if confidence > 1.0 {
					confidence = 1.0
				}

				return DetectionResult{
					Type:        dType,
					Value:       fieldName,
					Start:       0,
					End:         len(fieldName),
					Confidence:  confidence,
					Source:      SourceContext,
					Description: fmt.Sprintf("字段名 '%s' 匹配 %s 关键词", fieldName, cd.getDescription(dType)),
					DetectedAt:  time.Now(),
				}
			}
		}
	}

	return DetectionResult{
		Type:        TypeUnknown,
		Value:       fieldName,
		Start:       0,
		End:         len(fieldName),
		Confidence:  0.1,
		Source:      SourceContext,
		Description: "无法识别的字段类型",
		DetectedAt:  time.Now(),
	}
}

func (cd *ContextDetector) getDescription(dType string) string {
	descriptions := map[string]string{
		TypePhone:     "手机号",
		TypeEmail:     "电子邮箱",
		TypeIDCard:    "身份证",
		TypeBankCard:  "银行卡",
		TypeAddress:   "地址",
		TypeName:      "姓名",
		TypePassword:  "密码",
		TypeCreditCard: "信用卡",
		TypePassport:  "护照",
		TypeIP:        "IP地址",
	}
	if desc, ok := descriptions[dType]; ok {
		return desc
	}
	return "未知"
}

type UnifiedDetector struct {
	contentDetector *ContentDetector
	contextDetector *ContextDetector
}

func NewUnifiedDetector() *UnifiedDetector {
	return &UnifiedDetector{
		contentDetector: NewContentDetector(),
		contextDetector: NewContextDetector(),
	}
}

func (ud *UnifiedDetector) SetThreshold(threshold float64) error {
	return ud.contentDetector.SetThreshold(threshold)
}

func (ud *UnifiedDetector) DetectContent(input string) ([]DetectionResult, error) {
	return ud.contentDetector.Detect(input)
}

func (ud *UnifiedDetector) DetectField(fieldName string, sampleValues []string) DetectionResult {
	return ud.contextDetector.DetectByContext(fieldName, sampleValues)
}

func (ud *UnifiedDetector) DetectAll(fields map[string][]string) *DetectionReport {
	var allResults []DetectionResult
	now := time.Now()

	for fieldName, values := range fields {
		contentResults, err := ud.contentDetector.Detect(strings.Join(values, " "))
		if err == nil {
			for _, r := range contentResults {
				r.Start = 0
				r.End = len(r.Value)
				r.Description = fmt.Sprintf("%s (来自字段 %s)", r.Description, fieldName)
				allResults = append(allResults, r)
			}
		}

		contextResult := ud.contextDetector.DetectByContext(fieldName, values)
		if contextResult.Type != TypeUnknown {
			contextResult.Description = fmt.Sprintf("%s (基于字段名 %s)", contextResult.Description, fieldName)
			allResults = append(allResults, contextResult)
		}
	}

	report := &DetectionReport{
		Results:        allResults,
		TotalDetections: len(allResults),
		DetectionTime:  now,
	}

	for _, r := range allResults {
		if r.Confidence >= 0.9 {
			report.HighRiskCount++
		} else if r.Confidence >= 0.7 {
			report.MediumRiskCount++
		} else {
			report.LowRiskCount++
		}
	}

	return report
}

func CalculateSimilarity(s1, s2 string) float64 {
	if s1 == s2 {
		return 1.0
	}
	if len(s1) == 0 || len(s2) == 0 {
		return 0.0
	}

	runes1 := []rune(strings.ToLower(s1))
	runes2 := []rune(strings.ToLower(s2))

	maxLen := len(runes1)
	if len(runes2) > maxLen {
		maxLen = len(runes2)
	}

	matrix := make([][]int, len(runes1)+1)
	for i := range matrix {
		matrix[i] = make([]int, len(runes2)+1)
	}

	for i := 1; i <= len(runes1); i++ {
		for j := 1; j <= len(runes2); j++ {
			if runes1[i-1] == runes2[j-1] {
				matrix[i][j] = matrix[i-1][j-1] + 1
			} else {
				matrix[i][j] = max(matrix[i-1][j], matrix[i][j-1])
			}
		}
	}

	return float64(matrix[len(runes1)][len(runes2)]) / float64(maxLen)
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}