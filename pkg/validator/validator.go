package validator

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

type ValidationError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

func (e *ValidationError) Error() string {
	return fmt.Sprintf("validation error: %s - %s", e.Field, e.Message)
}

type ValidationResult struct {
	Valid  bool              `json:"valid"`
	Errors []ValidationError `json:"errors,omitempty"`
}

func NewValidationResult() *ValidationResult {
	return &ValidationResult{Valid: true, Errors: make([]ValidationError, 0)}
}

func (r *ValidationResult) AddError(field, message string) {
	r.Valid = false
	r.Errors = append(r.Errors, ValidationError{Field: field, Message: message})
}

func (r *ValidationResult) Merge(other *ValidationResult) {
	if other == nil {
		return
	}
	for _, e := range other.Errors {
		r.AddError(e.Field, e.Message)
	}
}

func (r *ValidationResult) FirstError() *ValidationError {
	if len(r.Errors) > 0 {
		return &r.Errors[0]
	}
	return nil
}

type FieldValidator struct {
	fieldName string
	value     interface{}
	rules     []Rule
}

func Field(name string, value interface{}) *FieldValidator {
	return &FieldValidator{
		fieldName: name,
		value:     value,
		rules:     make([]Rule, 0),
	}
}

func (f *FieldValidator) AddRule(rule Rule) *FieldValidator {
	f.rules = append(f.rules, rule)
	return f
}

func (f *FieldValidator) Validate(result *ValidationResult) {
	for _, rule := range f.rules {
		if err := rule.Validate(f.fieldName, f.value); err != nil {
			result.AddError(f.fieldName, err.Error())
		}
	}
}

var (
	phoneRegex   = regexp.MustCompile(`^1[3-9]\d{9}$`)
	emailRegex   = regexp.MustCompile(`^[a-zA-Z0-9._%+\-]+@[a-zA-Z0-9.\-]+\.[a-zA-Z]{2,}$`)
	idCardRegex  = regexp.MustCompile(`^\d{17}[\dX]$`)
	bankCardRegex = regexp.MustCompile(`^\d{13,19}$`)
)

func ValidatePhone(phone string) error {
	if phone == "" {
		return fmt.Errorf("phone number cannot be empty")
	}
	if !phoneRegex.MatchString(phone) {
		return fmt.Errorf("invalid phone number format: %s", phone)
	}
	return nil
}

func ValidateEmail(email string) error {
	if email == "" {
		return fmt.Errorf("email cannot be empty")
	}
	if !emailRegex.MatchString(email) {
		return fmt.Errorf("invalid email format: %s", email)
	}
	return nil
}

func ValidateIDCard(idCard string) error {
	if idCard == "" {
		return fmt.Errorf("ID card number cannot be empty")
	}
	idCard = strings.ToUpper(idCard)
	if !idCardRegex.MatchString(idCard) {
		return fmt.Errorf("ID card must be 18 digits with valid checksum")
	}

	weights := []int{7, 9, 10, 5, 8, 4, 2, 1, 6, 3, 7, 9, 10, 5, 8, 4, 2}
	checkCodes := []byte{'1', '0', 'X', '9', '8', '7', '6', '5', '4', '3', '2'}

	sum := 0
	for i := 0; i < 17; i++ {
		digit, err := strconv.Atoi(string(idCard[i]))
		if err != nil {
			return fmt.Errorf("invalid character in ID card number")
		}
		sum += digit * weights[i]
	}

	expectedCheck := checkCodes[sum%11]
	if idCard[17] != expectedCheck {
		return fmt.Errorf("invalid ID card checksum")
	}

	year, err := strconv.Atoi(idCard[6:10])
	if err != nil {
		return fmt.Errorf("invalid birth year in ID card")
	}
	currentYear := 2026
	if year < 1900 || year > currentYear {
		return fmt.Errorf("invalid birth year in ID card")
	}

	return nil
}

func ValidateBankCardNumber(cardNumber string) error {
	cardNumber = strings.ReplaceAll(cardNumber, " ", "")
	cardNumber = strings.ReplaceAll(cardNumber, "-", "")

	if cardNumber == "" {
		return fmt.Errorf("bank card number cannot be empty")
	}
	if !bankCardRegex.MatchString(cardNumber) {
		return fmt.Errorf("invalid bank card number format")
	}
	if len(cardNumber) < 13 || len(cardNumber) > 19 {
		return fmt.Errorf("bank card number length must be between 13 and 19 digits")
	}

	if !luhnCheck(cardNumber) {
		return fmt.Errorf("invalid bank card number (Luhn check failed)")
	}

	return nil
}

func luhnCheck(number string) bool {
	if len(number) == 0 {
		return false
	}

	sum := 0
	parity := len(number) % 2

	for i, ch := range number {
		digit := int(ch - '0')
		if i%2 == parity {
			digit *= 2
			if digit > 9 {
				digit -= 9
			}
		}
		sum += digit
	}

	return sum%10 == 0
}

func ValidateRequired(value interface{}, fieldName string) error {
	if value == nil {
		return fmt.Errorf("%s is required", fieldName)
	}
	switch v := value.(type) {
	case string:
		if strings.TrimSpace(v) == "" {
			return fmt.Errorf("%s cannot be empty", fieldName)
		}
	case []string:
		if len(v) == 0 {
			return fmt.Errorf("%s cannot be empty", fieldName)
		}
	}
	return nil
}

func ValidateMinLength(value string, minLen int, fieldName string) error {
	if len(value) < minLen {
		return fmt.Errorf("%s must be at least %d characters (current: %d)", fieldName, minLen, len(value))
	}
	return nil
}

func ValidateMaxLength(value string, maxLen int, fieldName string) error {
	if len(value) > maxLen {
		return fmt.Errorf("%s must be at most %d characters (current: %d)", fieldName, maxLen, len(value))
	}
	return nil
}

func ValidateLength(value string, minLen, maxLen int, fieldName string) error {
	if err := ValidateMinLength(value, minLen, fieldName); err != nil {
		return err
	}
	if err := ValidateMaxLength(value, maxLen, fieldName); err != nil {
		return err
	}
	return nil
}

func ValidateNumeric(value string, fieldName string) error {
	for _, ch := range value {
		if !unicode.IsDigit(ch) {
			return fmt.Errorf("%s must contain only digits", fieldName)
		}
	}
	return nil
}

func ValidatePositiveNumber(value float64, fieldName string) error {
	if value <= 0 {
		return fmt.Errorf("%s must be a positive number", fieldName)
	}
	return nil
}

func ValidateNonNegative(value float64, fieldName string) error {
	if value < 0 {
		return fmt.Errorf("%s cannot be negative", fieldName)
	}
	return nil
}

func ValidateInList(value string, allowedValues []string, fieldName string) error {
	for _, v := range allowedValues {
		if v == value {
			return nil
		}
	}
	return fmt.Errorf("%s must be one of: %s", fieldName, strings.Join(allowedValues, ", "))
}

func ValidateMatchesPattern(value string, pattern string, fieldName string) error {
	re, err := regexp.Compile(pattern)
	if err != nil {
		return fmt.Errorf("invalid validation pattern: %s", pattern)
	}
	if !re.MatchString(value) {
		return fmt.Errorf("%s does not match the required pattern", fieldName)
	}
	return nil
}

func ValidateStruct(data interface{}, result *ValidationResult) {
	if data == nil {
		result.AddError("data", "data cannot be nil")
		return
	}

	switch v := data.(type) {
	case map[string]interface{}:
		validateMap(v, result)
	default:
		result.AddError("data", "unsupported data type for validation")
	}
}

func validateMap(data map[string]interface{}, result *ValidationResult) {
	for _, value := range data {
		if value == nil {
			continue
		}
		switch v := value.(type) {
		case string:
			if strings.TrimSpace(v) == "" {
				continue
			}
		case map[string]interface{}:
			validateMap(v, result)
		case []interface{}:
			for _, item := range v {
				if itemMap, ok := item.(map[string]interface{}); ok {
					validateMap(itemMap, result)
				}
			}
		}
	}
}
