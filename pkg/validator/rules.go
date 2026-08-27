package validator

import (
	"fmt"
	"regexp"
	"strings"
)

type Rule interface {
	Validate(fieldName string, value interface{}) error
	Name() string
}

type RuleFunc struct {
	name     string
	validate func(fieldName string, value interface{}) error
}

func NewRule(name string, fn func(fieldName string, value interface{}) error) *RuleFunc {
	return &RuleFunc{name: name, validate: fn}
}

func (r *RuleFunc) Validate(fieldName string, value interface{}) error {
	return r.validate(fieldName, value)
}

func (r *RuleFunc) Name() string {
	return r.name
}

type CompositeRule struct {
	name  string
	rules []Rule
}

func NewCompositeRule(name string, rules ...Rule) *CompositeRule {
	return &CompositeRule{name: name, rules: rules}
}

func (c *CompositeRule) Validate(fieldName string, value interface{}) error {
	for _, rule := range c.rules {
		if err := rule.Validate(fieldName, value); err != nil {
			return err
		}
	}
	return nil
}

func (c *CompositeRule) Name() string {
	return c.name
}

func (c *CompositeRule) AddRule(rule Rule) *CompositeRule {
	c.rules = append(c.rules, rule)
	return c
}

type ConditionalRule struct {
	name      string
	condition func(value interface{}) bool
	rule      Rule
}

func NewConditionalRule(name string, condition func(value interface{}) bool, rule Rule) *ConditionalRule {
	return &ConditionalRule{name: name, condition: condition, rule: rule}
}

func (c *ConditionalRule) Validate(fieldName string, value interface{}) error {
	if c.condition(value) {
		return c.rule.Validate(fieldName, value)
	}
	return nil
}

func (c *ConditionalRule) Name() string {
	return c.name
}

func Required() Rule {
	return NewRule("required", func(fieldName string, value interface{}) error {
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
	})
}

func Optional() Rule {
	return NewRule("optional", func(fieldName string, value interface{}) error {
		if value == nil {
			return nil
		}
		if s, ok := value.(string); ok && strings.TrimSpace(s) == "" {
			return nil
		}
		return nil
	})
}

func MinLength(min int) Rule {
	return NewRule(fmt.Sprintf("min_length_%d", min), func(fieldName string, value interface{}) error {
		s, ok := value.(string)
		if !ok {
			return nil
		}
		if len(s) < min {
			return fmt.Errorf("%s must be at least %d characters", fieldName, min)
		}
		return nil
	})
}

func MaxLength(max int) Rule {
	return NewRule(fmt.Sprintf("max_length_%d", max), func(fieldName string, value interface{}) error {
		s, ok := value.(string)
		if !ok {
			return nil
		}
		if len(s) > max {
			return fmt.Errorf("%s must be at most %d characters", fieldName, max)
		}
		return nil
	})
}

func LengthRange(min, max int) Rule {
	return NewRule(fmt.Sprintf("length_%d_%d", min, max), func(fieldName string, value interface{}) error {
		s, ok := value.(string)
		if !ok {
			return nil
		}
		if len(s) < min || len(s) > max {
			return fmt.Errorf("%s must be between %d and %d characters", fieldName, min, max)
		}
		return nil
	})
}

func RegexPattern(pattern string) Rule {
	re := regexp.MustCompile(pattern)
	return NewRule(fmt.Sprintf("regex_%s", pattern), func(fieldName string, value interface{}) error {
		s, ok := value.(string)
		if !ok {
			return nil
		}
		if !re.MatchString(s) {
			return fmt.Errorf("%s does not match the required pattern", fieldName)
		}
		return nil
	})
}

func IsPhone() Rule {
	return NewRule("phone", func(fieldName string, value interface{}) error {
		s, ok := value.(string)
		if !ok {
			return nil
		}
		return ValidatePhone(s)
	})
}

func IsEmail() Rule {
	return NewRule("email", func(fieldName string, value interface{}) error {
		s, ok := value.(string)
		if !ok {
			return nil
		}
		return ValidateEmail(s)
	})
}

func IsIDCard() Rule {
	return NewRule("id_card", func(fieldName string, value interface{}) error {
		s, ok := value.(string)
		if !ok {
			return nil
		}
		return ValidateIDCard(s)
	})
}

func IsBankCard() Rule {
	return NewRule("bank_card", func(fieldName string, value interface{}) error {
		s, ok := value.(string)
		if !ok {
			return nil
		}
		return ValidateBankCardNumber(s)
	})
}

func IsNumeric() Rule {
	return NewRule("numeric", func(fieldName string, value interface{}) error {
		s, ok := value.(string)
		if !ok {
			return nil
		}
		return ValidateNumeric(s, fieldName)
	})
}

func InList(values []string) Rule {
	return NewRule(fmt.Sprintf("in_list_%v", values), func(fieldName string, value interface{}) error {
		s, ok := value.(string)
		if !ok {
			return nil
		}
		return ValidateInList(s, values, fieldName)
	})
}

func CustomRule(name string, fn func(value interface{}) error) Rule {
	return NewRule(name, func(fieldName string, value interface{}) error {
		return fn(value)
	})
}

func PhoneRule() Rule {
	return NewCompositeRule("phone_full", Required(), IsPhone())
}

func EmailRule() Rule {
	return NewCompositeRule("email_full", Required(), IsEmail())
}

func IDCardRule() Rule {
	return NewCompositeRule("id_card_full", Required(), IsIDCard())
}

func BankCardRule() Rule {
	return NewCompositeRule("bank_card_full", Required(), IsBankCard())
}

func StringRule(minLen, maxLen int) Rule {
	return NewCompositeRule(
		fmt.Sprintf("string_%d_%d", minLen, maxLen),
		Required(),
		LengthRange(minLen, maxLen),
	)
}

func OptionalStringRule(minLen, maxLen int) Rule {
	return NewCompositeRule(
		fmt.Sprintf("optional_string_%d_%d", minLen, maxLen),
		NewConditionalRule(
			"optional_string",
			func(value interface{}) bool {
				if s, ok := value.(string); ok {
					return strings.TrimSpace(s) != ""
				}
				return false
			},
			LengthRange(minLen, maxLen),
		),
	)
}

type RuleSet struct {
	rules map[string][]Rule
}

func NewRuleSet() *RuleSet {
	return &RuleSet{rules: make(map[string][]Rule)}
}

func (rs *RuleSet) AddRule(field string, rules ...Rule) *RuleSet {
	rs.rules[field] = append(rs.rules[field], rules...)
	return rs
}

func (rs *RuleSet) Validate(data map[string]interface{}) *ValidationResult {
	result := NewValidationResult()
	for field, rules := range rs.rules {
		value, exists := data[field]
		if !exists {
			for _, rule := range rules {
				if rule.Name() == "required" {
					result.AddError(field, fmt.Sprintf("%s is required", field))
					break
				}
			}
			continue
		}
		for _, rule := range rules {
			if err := rule.Validate(field, value); err != nil {
				result.AddError(field, err.Error())
			}
		}
	}
	return result
}

func (rs *RuleSet) GetRules(field string) []Rule {
	return rs.rules[field]
}
