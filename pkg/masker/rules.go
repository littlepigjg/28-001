package masker

import (
	"fmt"
	"strings"
	"unicode"
)

func maskPhone(value string) (string, error) {
	if len(value) < 7 {
		return "", fmt.Errorf("%w: phone number too short", ErrInvalidValue)
	}

	prefix := value[:3]
	suffix := value[len(value)-4:]
	masked := strings.Repeat(DefaultMaskChar, len(value)-7)

	return prefix + masked + suffix, nil
}

func maskIDCard(value string) (string, error) {
	if len(value) < 10 {
		return "", fmt.Errorf("%w: id card number too short", ErrInvalidValue)
	}

	prefixLen := 6
	suffixLen := 4

	if len(value) <= prefixLen+suffixLen {
		return strings.Repeat(DefaultMaskChar, len(value)), nil
	}

	prefix := value[:prefixLen]
	suffix := value[len(value)-suffixLen:]
	masked := strings.Repeat(DefaultMaskChar, len(value)-prefixLen-suffixLen)

	return prefix + masked + suffix, nil
}

func maskEmail(value string) (string, error) {
	atIdx := strings.LastIndex(value, "@")
	if atIdx <= 0 {
		return "", fmt.Errorf("%w: invalid email format", ErrInvalidValue)
	}

	localPart := value[:atIdx]
	domainPart := value[atIdx:]

	if len(localPart) <= 1 {
		return localPart + domainPart, nil
	}

	maskedLocal := localPart[:1] + strings.Repeat(DefaultMaskChar, len(localPart)-1)

	return maskedLocal + domainPart, nil
}

func maskBankCard(value string) (string, error) {
	digitsOnly := extractDigits(value)
	if len(digitsOnly) < 10 {
		return "", fmt.Errorf("%w: bank card number too short", ErrInvalidValue)
	}

	prefixLen := 4
	suffixLen := 4

	if len(digitsOnly) <= prefixLen+suffixLen {
		return strings.Repeat(DefaultMaskChar, len(digitsOnly)), nil
	}

	prefix := value[:prefixLen]
	suffix := value[len(value)-suffixLen:]
	masked := strings.Repeat(DefaultMaskChar, len(value)-prefixLen-suffixLen)

	return prefix + masked + suffix, nil
}

func maskName(value string) (string, error) {
	runes := []rune(value)
	length := len(runes)

	if length == 0 {
		return "", ErrEmptyValue
	}

	if length == 1 {
		return string(runes[0]) + DefaultMaskChar, nil
	}

	if length == 2 {
		return string(runes[0]) + strings.Repeat(DefaultMaskChar, length-1), nil
	}

	masked := make([]rune, length)
	for i := range runes {
		if i == 0 || i == length-1 {
			masked[i] = runes[i]
		} else {
			masked[i] = rune(DefaultMaskChar[0])
		}
	}

	return string(masked), nil
}

func maskAddress(value string) (string, error) {
	runes := []rune(value)
	length := len(runes)

	if length <= 2 {
		return strings.Repeat(DefaultMaskChar, length), nil
	}

	keepHead := 2
	keepTail := 2

	if length <= keepHead+keepTail {
		return strings.Repeat(DefaultMaskChar, length), nil
	}

	maskedPart := strings.Repeat(DefaultMaskChar, length-keepHead-keepTail)

	return string(runes[:keepHead]) + maskedPart + string(runes[length-keepTail:]), nil
}

func maskPassword(value string) (string, error) {
	length := len(value)
	if length == 0 {
		return "", ErrEmptyValue
	}
	return strings.Repeat(DefaultMaskChar, length), nil
}

func maskIP(value string) (string, error) {
	parts := strings.Split(value, ".")
	if len(parts) != 4 {
		return "", fmt.Errorf("%w: invalid IP address format", ErrInvalidValue)
	}

	for _, part := range parts {
		if part == "" {
			return "", fmt.Errorf("%w: invalid IP address format", ErrInvalidValue)
		}
		for _, c := range part {
			if !unicode.IsDigit(c) {
				return "", fmt.Errorf("%w: invalid IP address format", ErrInvalidValue)
			}
		}
	}

	return parts[0] + "." + parts[1] + ".*.*", nil
}

func maskGeneric(value string) (string, error) {
	runes := []rune(value)
	length := len(runes)

	if length <= 2 {
		return strings.Repeat(DefaultMaskChar, length), nil
	}

	keepHead := 1
	keepTail := 1

	if length <= keepHead+keepTail {
		return strings.Repeat(DefaultMaskChar, length), nil
	}

	maskedCount := length - keepHead - keepTail
	return string(runes[:keepHead]) + strings.Repeat(DefaultMaskChar, maskedCount) + string(runes[length-keepTail:]), nil
}

func extractDigits(s string) string {
	var sb strings.Builder
	for _, c := range s {
		if unicode.IsDigit(c) {
			sb.WriteRune(c)
		}
	}
	return sb.String()
}