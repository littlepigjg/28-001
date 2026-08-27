package sanitizer

import (
	"errors"
	"fmt"
	"html"
	"net/url"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

var (
	ErrEmptyInput       = errors.New("input cannot be empty")
	ErrInvalidEncoding  = errors.New("invalid encoding")
	ErrUnsafeContent    = errors.New("content contains unsafe patterns")
)

const (
	ModeEscapeHTML    = "html"
	ModeEscapeJS      = "javascript"
	ModeEscapeURL     = "url"
	ModeEscapeSQL     = "sql"
	ModeNormalize     = "normalize"
	ModeFullSanitize  = "full"
)

var (
	sqlInjectionPatterns = []*regexp.Regexp{
		regexp.MustCompile(`(?i)(\b(SELECT|INSERT|UPDATE|DELETE|DROP|CREATE|ALTER|EXEC|UNION)\b)`),
		regexp.MustCompile(`(--|;|/\*|\*/|xp_|sp_)\s`),
		regexp.MustCompile(`(?i)(\bOR\b\s+['"\w]+\s*=\s*['"]\w+)`),
		regexp.MustCompile(`(?i)(\bAND\b\s+['"\w]+\s*=\s*['"]\w+)`),
		regexp.MustCompile(`\b(0x[0-9a-fA-F]+)\b`),
	}

	xssPatterns = []*regexp.Regexp{
		regexp.MustCompile(`(?i)<script[^>]*>.*?</script>`),
		regexp.MustCompile(`(?i)<\s*(iframe|object|embed|form|input|textarea|button|link|meta)[^>]*>`),
		regexp.MustCompile(`(?i)on\w+\s*=`),
		regexp.MustCompile(`(?i)(javascript|vbscript|data)\s*:`),
		regexp.MustCompile(`(?i)<\s*img[^>]*on\w+\s*=`),
		regexp.MustCompile(`(?i)<[^>]+>`),
	}

	controlCharPattern = regexp.MustCompile(`[\x00-\x08\x0B\x0C\x0E-\x1F\x7F]`)
	nullBytePattern = regexp.MustCompile(`\x00`)
	multiSpacePattern = regexp.MustCompile(`\s{2,}`)
)

type Sanitizer struct {
	enableHTMLEscape    bool
	enableSQLInjection  bool
	enableXSSCheck      bool
	enableUnicodeNorm   bool
	enableControlChar   bool
	enableNullByteCheck bool
	maxLength           int
	allowedTags         []string
	blockedPatterns     []*regexp.Regexp
}

func New() *Sanitizer {
	return &Sanitizer{
		enableHTMLEscape:    true,
		enableSQLInjection:  true,
		enableXSSCheck:      true,
		enableUnicodeNorm:   true,
		enableControlChar:  true,
		enableNullByteCheck: true,
		maxLength:           10000,
		allowedTags:         nil,
		blockedPatterns:     make([]*regexp.Regexp, 0),
	}
}

func NewStrict() *Sanitizer {
	s := New()
	s.maxLength = 1000
	return s
}

func (s *Sanitizer) SetMaxLength(maxLen int) *Sanitizer {
	s.maxLength = maxLen
	return s
}

func (s *Sanitizer) EnableHTMLEscape(enable bool) *Sanitizer {
	s.enableHTMLEscape = enable
	return s
}

func (s *Sanitizer) EnableSQLInjectionCheck(enable bool) *Sanitizer {
	s.enableSQLInjection = enable
	return s
}

func (s *Sanitizer) EnableXSSCheck(enable bool) *Sanitizer {
	s.enableXSSCheck = enable
	return s
}

func (s *Sanitizer) EnableUnicodeNormalization(enable bool) *Sanitizer {
	s.enableUnicodeNorm = enable
	return s
}

func (s *Sanitizer) EnableControlCharRemoval(enable bool) *Sanitizer {
	s.enableControlChar = enable
	return s
}

func (s *Sanitizer) EnableNullByteCheck(enable bool) *Sanitizer {
	s.enableNullByteCheck = enable
	return s
}

func (s *Sanitizer) AddBlockedPattern(pattern string) *Sanitizer {
	re, err := regexp.Compile(pattern)
	if err == nil {
		s.blockedPatterns = append(s.blockedPatterns, re)
	}
	return s
}

func (s *Sanitizer) SetAllowedTags(tags []string) *Sanitizer {
	s.allowedTags = tags
	return s
}

type SanitizeResult struct {
	Original   string `json:"original"`
	Sanitized  string `json:"sanitized"`
	Mode       string `json:"mode"`
	Changed    bool   `json:"changed"`
	Warnings   []string `json:"warnings,omitempty"`
}

func (s *Sanitizer) Sanitize(input string, mode string) (*SanitizeResult, error) {
	if input == "" {
		return nil, ErrEmptyInput
	}

	result := &SanitizeResult{
		Original: input,
		Mode:     mode,
		Warnings: make([]string, 0),
	}

	output := input

	if s.enableNullByteCheck && nullBytePattern.MatchString(output) {
		result.Warnings = append(result.Warnings, "null bytes detected and removed")
		output = nullBytePattern.ReplaceAllString(output, "")
		result.Changed = true
	}

	if s.enableControlChar {
		cleaned := controlCharPattern.ReplaceAllString(output, "")
		if cleaned != output {
			result.Warnings = append(result.Warnings, "control characters removed")
			output = cleaned
			result.Changed = true
		}
	}

	if s.enableUnicodeNorm {
		normalized, changed := normalizeUnicode(output)
		if changed {
			result.Warnings = append(result.Warnings, "unicode normalized")
			output = normalized
			result.Changed = true
		}
	}

	switch mode {
	case ModeEscapeHTML:
		escaped, w := s.escapeHTML(output)
		if len(w) > 0 {
			result.Warnings = append(result.Warnings, w...)
		}
		if escaped != output {
			result.Changed = true
		}
		output = escaped

	case ModeEscapeJS:
		escaped := escapeJS(output)
		if escaped != output {
			result.Changed = true
		}
		output = escaped

	case ModeEscapeURL:
		escaped, err := escapeURL(output)
		if err != nil {
			return nil, err
		}
		if escaped != output {
			result.Changed = true
		}
		output = escaped

	case ModeEscapeSQL:
		cleaned, w := s.sanitizeSQL(output)
		if len(w) > 0 {
			result.Warnings = append(result.Warnings, w...)
			result.Changed = true
		}
		output = cleaned

	case ModeNormalize:
		normalized := normalizeWhitespace(output)
		if normalized != output {
			result.Changed = true
		}
		output = normalized

	case ModeFullSanitize:
		escapedHTML, w := s.escapeHTML(output)
		if len(w) > 0 {
			result.Warnings = append(result.Warnings, w...)
		}
		sqlCleaned, w2 := s.sanitizeSQL(escapedHTML)
		if len(w2) > 0 {
			result.Warnings = append(result.Warnings, w2...)
		}
		normalized := normalizeWhitespace(sqlCleaned)
		if normalized != input {
			result.Changed = true
		}
		output = normalized

	default:
		result.Changed = false
	}

	if s.maxLength > 0 && len(output) > s.maxLength {
		output = output[:s.maxLength]
		result.Warnings = append(result.Warnings, fmt.Sprintf("truncated to %d characters", s.maxLength))
		result.Changed = true
	}

	for _, pattern := range s.blockedPatterns {
		if pattern.MatchString(output) {
			return nil, fmt.Errorf("%w: matched blocked pattern: %s", ErrUnsafeContent, pattern.String())
		}
	}

	result.Sanitized = output
	return result, nil
}

func (s *Sanitizer) EscapeHTML(input string) (string, []string) {
	var warnings []string
	output := html.EscapeString(input)

	if s.enableXSSCheck {
		for _, pattern := range xssPatterns {
			if pattern.MatchString(output) {
				warnings = append(warnings, fmt.Sprintf("potential XSS pattern detected: %s", pattern.String()))
				output = pattern.ReplaceAllString(output, "")
			}
		}
	}

	if len(s.allowedTags) > 0 {
		output = allowTags(output, s.allowedTags)
	}

	return output, warnings
}

func (s *Sanitizer) escapeHTML(input string) (string, []string) {
	return s.EscapeHTML(input)
}

func (s *Sanitizer) sanitizeSQL(input string) (string, []string) {
	var warnings []string
	output := input

	if !s.enableSQLInjection {
		return output, warnings
	}

	for _, pattern := range sqlInjectionPatterns {
		if pattern.MatchString(output) {
			warnings = append(warnings, fmt.Sprintf("potential SQL injection pattern detected: %s", pattern.String()))
			output = pattern.ReplaceAllString(output, "")
		}
	}

	output = strings.ReplaceAll(output, "'", "''")
	output = strings.ReplaceAll(output, "\\", "\\\\")

	return output, warnings
}

func escapeJS(input string) string {
	var b strings.Builder
	b.Grow(len(input) + 8)

	for _, r := range input {
		switch r {
		case '\b':
			b.WriteString(`\b`)
		case '\f':
			b.WriteString(`\f`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		case '"':
			b.WriteString(`\"`)
		case '\'':
			b.WriteString(`\'`)
		case '\\':
			b.WriteString(`\\`)
		default:
			if r < 0x20 {
				b.WriteString(fmt.Sprintf(`\u%04x`, r))
			} else {
				b.WriteRune(r)
			}
		}
	}
	return b.String()
}

func escapeURL(input string) (string, error) {
	encoded := url.QueryEscape(input)
	return encoded, nil
}

func normalizeUnicode(input string) (string, bool) {
	changed := false
	output := strings.Map(func(r rune) rune {
		if unicode.Is(unicode.M, r) {
			changed = true
			return -1
		}
		return r
	}, input)

	output = strings.TrimSpace(output)
	if output != input {
		changed = true
	}

	return output, changed
}

func normalizeWhitespace(input string) string {
	output := multiSpacePattern.ReplaceAllString(input, " ")
	output = strings.TrimSpace(output)
	return output
}

func allowTags(input string, allowedTags []string) string {
	tagPattern := regexp.MustCompile(`(?i)<(/?)(\w+)([^>]*)>`)
	allowed := make(map[string]bool)
	for _, tag := range allowedTags {
		allowed[strings.ToLower(tag)] = true
	}

	return tagPattern.ReplaceAllStringFunc(input, func(match string) string {
		submatches := tagPattern.FindStringSubmatch(match)
		if len(submatches) >= 3 {
			tagName := strings.ToLower(submatches[2])
			if allowed[tagName] {
				return match
			}
		}
		return html.EscapeString(match)
	})
}

func StripHTMLTags(input string) string {
	tagPattern := regexp.MustCompile(`<[^>]+>`)
	text := tagPattern.ReplaceAllString(input, "")
	text = html.UnescapeString(text)
	text = normalizeWhitespace(text)
	return text
}

func IsUTF8Valid(input string) bool {
	return utf8.ValidString(input)
}

func ContainsSQLInjection(input string) bool {
	for _, pattern := range sqlInjectionPatterns {
		if pattern.MatchString(input) {
			return true
		}
	}
	return false
}

func ContainsXSS(input string) bool {
	for _, pattern := range xssPatterns {
		if pattern.MatchString(input) {
			return true
		}
	}
	return false
}