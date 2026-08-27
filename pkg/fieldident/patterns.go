package fieldident

import (
	"regexp"
	"strings"
)

type FieldPattern struct {
	Name        string   `json:"name"`
	Keywords    []string `json:"keywords"`
	RegexPatterns []string `json:"regex_patterns"`
	Confidence  float64  `json:"confidence"`
	Category    string   `json:"category"`
}

type PatternMatcher struct {
	builtinPatterns []FieldPattern
	compiledRegex   map[string][]*regexp.Regexp
}

func NewPatternMatcher() *PatternMatcher {
	pm := &PatternMatcher{
		builtinPatterns: defaultPatterns(),
		compiledRegex:   make(map[string][]*regexp.Regexp),
	}
	pm.compileAll()
	return pm
}

func (pm *PatternMatcher) compileAll() {
	for _, p := range pm.builtinPatterns {
		var regexes []*regexp.Regexp
		for _, rp := range p.RegexPatterns {
			re, err := regexp.Compile(rp)
			if err == nil {
				regexes = append(regexes, re)
			}
		}
		if len(regexes) > 0 {
			pm.compiledRegex[p.Name] = regexes
		}
	}
}

func (pm *PatternMatcher) GetBuiltinPatterns() []FieldPattern {
	result := make([]FieldPattern, len(pm.builtinPatterns))
	copy(result, pm.builtinPatterns)
	return result
}

func defaultPatterns() []FieldPattern {
	return []FieldPattern{
		{
			Name:     "phone",
			Keywords: []string{"phone", "mobile", "mobile_number", "phone_number", "tel", "telephone", "手机", "电话", "手机号", "联系电话"},
			RegexPatterns: []string{
				`1[3-9]\d{9}`,
				`\d{3}[- ]?\d{4}[- ]?\d{4}`,
				`\+?\d{1,4}[- ]?\d{6,14}`,
			},
			Confidence: 0.9,
			Category:   "phone",
		},
		{
			Name:     "id_card",
			Keywords: []string{"id_card", "idcard", "id_number", "idno", "identity", "certificate", "身份证", "证件号", "身份证号", "id"},
			RegexPatterns: []string{
				`\d{17}[\dXx]`,
				`[1-9]\d{5}(19|20)\d{2}(0[1-9]|1[0-2])(0[1-9]|[12]\d|3[01])\d{3}[\dXx]`,
				`[A-Z]\d{6}`,
				`\d{8}[- ]?\d{4}[- ]?\d{7}`,
			},
			Confidence: 0.95,
			Category:   "id_card",
		},
		{
			Name:     "email",
			Keywords: []string{"email", "e_mail", "mail", "email_address", "contact_email", "邮箱", "电子邮件", "email地址"},
			RegexPatterns: []string{
				`[a-zA-Z0-9._%+\-]+@[a-zA-Z0-9.\-]+\.[a-zA-Z]{2,}`,
				`[a-zA-Z0-9._%+\-]+@[a-zA-Z0-9.\-]+\.[a-zA-Z]{2,}`,
			},
			Confidence: 0.85,
			Category:   "email",
		},
		{
			Name:     "bank_card",
			Keywords: []string{"bank_card", "bankcard", "bank_card_no", "card_number", "cardno", "credit_card", "creditcard", "debit_card", "银行卡", "卡号", "信用卡", "银行账号"},
			RegexPatterns: []string{
				`\d{16,19}`,
				`\d{4}[- ]?\d{4}[- ]?\d{4}[- ]?\d{1,7}`,
				`62\d{14,17}`,
				`\d{13,19}`,
			},
			Confidence: 0.8,
			Category:   "bank_card",
		},
		{
			Name:     "credit_card_cvv",
			Keywords: []string{"cvv", "cvc", "cvn", "ccv", "security_code", "cvv_code", "验证码", "安全码"},
			RegexPatterns: []string{
				`\d{3,4}`,
			},
			Confidence: 0.9,
			Category:   "credit_card_cvv",
		},
		{
			Name:     "credit_card_expiry",
			Keywords: []string{"expiry", "expire", "expiration", "exp_date", "expiry_date", "valid_thru", "有效期", "过期时间"},
			RegexPatterns: []string{
				`(0[1-9]|1[0-2])[-/]\d{2}`,
				`\d{2}[-/](0[1-9]|1[0-2])`,
				`(0[1-9]|1[0-2])\d{2}`,
				`\d{4}[-/]\d{2}[-/]\d{2}`,
			},
			Confidence: 0.7,
			Category:   "credit_card_expiry",
		},
		{
			Name:     "ssn",
			Keywords: []string{"ssn", "social_security", "social_security_number", "tax_id", "taxid", "national_id", "passport", "ssn_number", "社会安全号", "税号", "护照号"},
			RegexPatterns: []string{
				`\d{3}[- ]?\d{2}[- ]?\d{4}`,
				`\d{9}`,
				`[A-Z]\d{7}[A-Z]?`,
			},
			Confidence: 0.9,
			Category:   "ssn",
		},
		{
			Name:     "passport",
			Keywords: []string{"passport", "passport_no", "passport_number", "passport_id", "护照", "护照号"},
			RegexPatterns: []string{
				`[A-Z]\d{7,9}`,
				`E\d{8}`,
				`G\d{8}`,
				`P\d{7}`,
			},
			Confidence: 0.85,
			Category:   "passport",
		},
		{
			Name:     "address",
			Keywords: []string{"address", "addr", "home_address", "mailing_address", "shipping_address", "full_address", "地址", "住址", "居住地址"},
			RegexPatterns: []string{
				`[\u4e00-\u9fa5]+[\u4e00-\u9fa5\d]+(市|省|区|县|镇|乡|街道|路|街|巷|号|栋|单元|室)`,
				`\d+\s+[A-Za-z]+\s+(Street|St|Ave|Avenue|Blvd|Boulevard|Rd|Road|Ln|Lane|Dr|Drive|Way|Court|Ct)\.?`,
				`[\u4e00-\u9fa5]+市[\u4e00-\u9fa5]+区`,
			},
			Confidence: 0.6,
			Category:   "address",
		},
		{
			Name:     "real_name",
			Keywords: []string{"real_name", "realname", "true_name", "truename", "actual_name", "full_name", "fullname", "realname", "真实姓名", "姓名", "全名"},
			RegexPatterns: []string{
				`[\u4e00-\u9fa5]{2,4}`,
				`[A-Z][a-zA-Z]+(\s[A-Z][a-zA-Z]+)+`,
				`[A-Z][a-zA-Z]+`,
			},
			Confidence: 0.5,
			Category:   "real_name",
		},
		{
			Name:     "password",
			Keywords: []string{"password", "passwd", "pwd", "user_password", "login_password", "密码", "口令", "pass"},
			RegexPatterns: []string{},
			Confidence: 0.8,
			Category:   "password",
		},
		{
			Name:     "ip_address",
			Keywords: []string{"ip", "ip_address", "ipaddr", "ip_addr", "client_ip", "user_ip", "ipv4", "ipv6", "ip地址"},
			RegexPatterns: []string{
				`\b(?:(?:25[0-5]|2[0-4][0-9]|[01]?[0-9][0-9]?)\.){3}(?:25[0-5]|2[0-4][0-9]|[01]?[0-9][0-9]?)\b`,
				`(?:[A-Fa-f0-9]{1,4}:){7}[A-Fa-f0-9]{1,4}`,
				`(?:[A-Fa-f0-9]{1,4}:)+:[A-Fa-f0-9]{0,4}`,
			},
			Confidence: 0.85,
			Category:   "ip_address",
		},
		{
			Name:     "credit_card",
			Keywords: []string{"credit_card", "creditcard", "credit_card_no", "credit_card_number", "信用卡号"},
			RegexPatterns: []string{
				`[45]\d{14}`,
				`3[47]\d{13}`,
				`6(?:011|5)\d{12}`,
				`3(?:0[0-5]|[68])\d{11}`,
				`(?:5[1-5]|2[2-7])\d{14}`,
			},
			Confidence: 0.85,
			Category:   "credit_card",
		},
		{
			Name:     "phone_verification",
			Keywords: []string{"verification_code", "verify_code", "sms_code", "otp", "one_time_password", "短信验证码", "验证码", "校验码", "sms"},
			RegexPatterns: []string{
				`\d{4,6}`,
			},
			Confidence: 0.4,
			Category:   "phone_verification",
		},
		{
			Name:     "latitude_longitude",
			Keywords: []string{"latitude", "longitude", "lat", "lng", "lon", "gps", "coordinate", "坐标", "经纬度"},
			RegexPatterns: []string{
				`[-]?([1-8]?\d(\.\d+)?|90(\.0+)?)\s*[,;\s]\s*[-]?(180([.]0+)?|((1[0-7]\d)|([1-9]?\d))([.]\d+)?)`,
				`[-]?\d{1,3}\.\d{4,6}`,
			},
			Confidence: 0.6,
			Category:   "latitude_longitude",
		},
	}
}

func (pm *PatternMatcher) MatchByKeywords(columnName string) []FieldPattern {
	nameLower := strings.ToLower(columnName)
	nameParts := strings.FieldsFunc(nameLower, func(r rune) bool {
		return r == '_' || r == '-' || r == '.'
	})

	var matches []FieldPattern
	for _, pattern := range pm.builtinPatterns {
		matched := false
		for _, kw := range pattern.Keywords {
			kwLower := strings.ToLower(kw)
			for _, part := range nameParts {
				if part == kwLower {
					matched = true
					break
				}
			}
			if !matched {
				if strings.Contains(nameLower, kwLower) {
					matched = true
				}
			}
			if matched {
				break
			}
		}
		if matched {
			matches = append(matches, pattern)
		}
	}
	return matches
}

func (pm *PatternMatcher) MatchByRegex(value string) []FieldPattern {
	var matches []FieldPattern
	for _, pattern := range pm.builtinPatterns {
		regexes, ok := pm.compiledRegex[pattern.Name]
		if !ok || len(regexes) == 0 {
			continue
		}
		for _, re := range regexes {
			if re.MatchString(value) {
				matches = append(matches, pattern)
				break
			}
		}
	}
	return matches
}

func (pm *PatternMatcher) GetPatternByName(name string) *FieldPattern {
	for i := range pm.builtinPatterns {
		if pm.builtinPatterns[i].Name == name {
			p := pm.builtinPatterns[i]
			return &p
		}
	}
	return nil
}

func (pm *PatternMatcher) AddCustomPattern(pattern FieldPattern) {
	pm.builtinPatterns = append(pm.builtinPatterns, pattern)
	pm.compileAll()
}

func (pm *PatternMatcher) RemovePattern(name string) bool {
	for i, p := range pm.builtinPatterns {
		if p.Name == name {
			pm.builtinPatterns = append(pm.builtinPatterns[:i], pm.builtinPatterns[i+1:]...)
			delete(pm.compiledRegex, name)
			return true
		}
	}
	return false
}

func (pm *PatternMatcher) ListCategories() []string {
	seen := make(map[string]bool)
	var categories []string
	for _, p := range pm.builtinPatterns {
		if !seen[p.Category] {
			seen[p.Category] = true
			categories = append(categories, p.Category)
		}
	}
	return categories
}