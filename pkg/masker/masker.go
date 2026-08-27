package masker

import (
	"fmt"
	"strings"
	"sync"
)

const (
	MaskTypePhone     = "phone"
	MaskTypeIDCard    = "id_card"
	MaskTypeEmail     = "email"
	MaskTypeBankCard  = "bank_card"
	MaskTypeName      = "name"
	MaskTypeAddress   = "address"
	MaskTypePassword  = "password"
	MaskTypeIP        = "ip"
	MaskTypeGeneric   = "generic"

	DefaultMaskChar = "*"
)

var (
	ErrEmptyValue       = fmt.Errorf("value cannot be empty")
	ErrUnsupportedType  = fmt.Errorf("unsupported mask type")
	ErrInvalidValue     = fmt.Errorf("invalid value for masking")
	ErrInvalidConfig    = fmt.Errorf("invalid mask rule configuration")
)

type MaskRule struct {
	MaskType   string `json:"maskType"`
	MaskChar   string `json:"maskChar"`
	KeepHead   int    `json:"keepHead"`
	KeepTail   int    `json:"keepTail"`
	MaskCount  int    `json:"maskCount"`
	CustomFunc func(string) (string, error) `json:"-"`
}

func (r *MaskRule) Validate() error {
	if r.MaskType == "" {
		return fmt.Errorf("%w: maskType is required", ErrInvalidConfig)
	}
	if r.MaskChar == "" {
		r.MaskChar = DefaultMaskChar
	}
	if r.KeepHead < 0 {
		return fmt.Errorf("%w: keepHead cannot be negative", ErrInvalidConfig)
	}
	if r.KeepTail < 0 {
		return fmt.Errorf("%w: keepTail cannot be negative", ErrInvalidConfig)
	}
	return nil
}

type Masker interface {
	Mask(value, maskType string) (string, error)
	MaskWithRule(value string, rule *MaskRule) (string, error)
	RegisterRule(maskType string, fn func(string) (string, error))
	IsSupported(maskType string) bool
}

type defaultMasker struct {
	mu     sync.RWMutex
	rules  map[string]func(string) (string, error)
}

func NewMasker() Masker {
	m := &defaultMasker{
		rules: make(map[string]func(string) (string, error)),
	}
	m.registerDefaultRules()
	return m
}

func (m *defaultMasker) registerDefaultRules() {
	m.rules[MaskTypePhone] = maskPhone
	m.rules[MaskTypeIDCard] = maskIDCard
	m.rules[MaskTypeEmail] = maskEmail
	m.rules[MaskTypeBankCard] = maskBankCard
	m.rules[MaskTypeName] = maskName
	m.rules[MaskTypeAddress] = maskAddress
	m.rules[MaskTypePassword] = maskPassword
	m.rules[MaskTypeIP] = maskIP
	m.rules[MaskTypeGeneric] = maskGeneric
}

func (m *defaultMasker) Mask(value, maskType string) (string, error) {
	if strings.TrimSpace(value) == "" {
		return "", ErrEmptyValue
	}

	m.mu.RLock()
	fn, ok := m.rules[maskType]
	m.mu.RUnlock()

	if !ok {
		return "", fmt.Errorf("%w: %s", ErrUnsupportedType, maskType)
	}

	return fn(value)
}

func (m *defaultMasker) MaskWithRule(value string, rule *MaskRule) (string, error) {
	if strings.TrimSpace(value) == "" {
		return "", ErrEmptyValue
	}
	if rule == nil {
		return "", fmt.Errorf("%w: rule cannot be nil", ErrInvalidConfig)
	}
	if err := rule.Validate(); err != nil {
		return "", err
	}

	if rule.CustomFunc != nil {
		return rule.CustomFunc(value)
	}

	if rule.MaskType == MaskTypeGeneric {
		return maskByConfig(value, rule)
	}

	return m.Mask(value, rule.MaskType)
}

func (m *defaultMasker) RegisterRule(maskType string, fn func(string) (string, error)) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.rules[maskType] = fn
}

func (m *defaultMasker) IsSupported(maskType string) bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	_, ok := m.rules[maskType]
	return ok
}

func maskByConfig(value string, rule *MaskRule) (string, error) {
	runes := []rune(value)
	total := len(runes)

	keepHead := rule.KeepHead
	keepTail := rule.KeepTail

	if keepHead+keepTail >= total {
		return value, nil
	}

	var maskCount int
	if rule.MaskCount > 0 {
		maskCount = rule.MaskCount
	} else {
		maskCount = total - keepHead - keepTail
	}

	if maskCount <= 0 {
		return value, nil
	}

	var sb strings.Builder
	sb.WriteString(string(runes[:keepHead]))
	sb.WriteString(strings.Repeat(rule.MaskChar, maskCount))
	sb.WriteString(string(runes[total-keepTail:]))

	return sb.String(), nil
}

func ValidatePhone(phone string) bool {
	if len(phone) != 11 {
		return false
	}
	if phone[0] != '1' {
		return false
	}
	for i := 1; i < len(phone); i++ {
		if phone[i] < '0' || phone[i] > '9' {
			return false
		}
	}
	return true
}

func ValidateIDCard(idCard string) bool {
	if len(idCard) != 18 {
		return false
	}
	for i := 0; i < 17; i++ {
		if idCard[i] < '0' || idCard[i] > '9' {
			return false
		}
	}
	if idCard[17] < '0' || idCard[17] > '9' && idCard[17] != 'x' && idCard[17] != 'X' {
		return false
	}
	return true
}

func ValidateEmail(email string) bool {
	atIdx := strings.LastIndex(email, "@")
	if atIdx <= 0 || atIdx == len(email)-1 {
		return false
	}
	domainPart := email[atIdx+1:]
	if !strings.Contains(domainPart, ".") {
		return false
	}
	return true
}