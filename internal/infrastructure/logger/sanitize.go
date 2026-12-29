package logger

import (
	"bytes"
	"encoding/json"
	"regexp"
	"sort"
	"strings"
)

var (
	bearerPattern        = regexp.MustCompile(`(?i)\bBearer\s+[A-Za-z0-9._~+/=-]+`)
	jwtPattern           = regexp.MustCompile(`\beyJ[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\b`)
	credentialPattern    = regexp.MustCompile(`(?i)((?:password|passwd|secret|access_token|refresh_token|api_key|authorization|cookie)["']?\s*[:=]\s*)(?:"[^"]*"|'[^']*'|[^\s,;]+)`)
	urlCredentialPattern = regexp.MustCompile(`([A-Za-z][A-Za-z0-9+.-]*://)[^/@\s]+@`)
	urlQueryPattern      = regexp.MustCompile(`(https?://[^\s?"<>]+)\?[^\s"<>]+`)
	codePattern          = regexp.MustCompile(`(?i)((?:otp|passcode|verification[_ ]?code|code)["']?\s*[:=]\s*)["']?[0-9]{4,10}["']?`)
	emailPattern         = regexp.MustCompile(`(?i)\b[A-Z0-9.!#$%&'*+/=?^_{|}~-]+@[A-Z0-9.-]+\.[A-Z]{2,}\b`)
	mobilePattern        = regexp.MustCompile(`\b(?:0|98)9[0-9]{9}\b`)
)

type sanitizer struct {
	secrets []string
}

func (s sanitizer) text(value string) string {
	for _, secret := range s.secrets {
		if secret != "" {
			value = strings.ReplaceAll(value, secret, "[REDACTED]")
		}
	}
	value = bearerPattern.ReplaceAllString(value, "Bearer [REDACTED]")
	value = jwtPattern.ReplaceAllString(value, "[REDACTED]")
	value = credentialPattern.ReplaceAllString(value, "${1}[REDACTED]")
	value = urlCredentialPattern.ReplaceAllString(value, "${1}[REDACTED]@")
	value = urlQueryPattern.ReplaceAllString(value, "${1}?[REDACTED]")
	value = codePattern.ReplaceAllString(value, "${1}[REDACTED]")
	value = emailPattern.ReplaceAllString(value, "[REDACTED]")
	value = mobilePattern.ReplaceAllString(value, "[REDACTED]")
	if len(value) > 8192 {
		value = value[:8192] + "[TRUNCATED]"
	}
	return value
}

func configuredSecrets(values []string) []string {
	var result []string
	for _, value := range values {
		if value != "" {
			result = append(result, value)
		}
	}
	sort.Slice(result, func(i, j int) bool { return len(result[i]) > len(result[j]) })
	return result
}

func sensitiveKey(key string) bool {
	key = strings.ToLower(key)
	key = strings.NewReplacer("_", "", "-", "", ".", "", " ", "").Replace(key)
	for _, part := range []string{"password", "passwd", "secret", "token", "authorization", "cookie", "apikey", "privatekey", "credential", "otp", "passcode", "verificationcode"} {
		if strings.Contains(key, part) {
			return true
		}
	}
	switch key {
	case "sql", "body", "requestbody", "responsebody", "email", "phone", "cardnumber", "prompt", "rawresponse", "objectkey":
		return true
	default:
		return false
	}
}

func (s sanitizer) value(key string, value any) any {
	if sensitiveKey(key) && !tokenCount(key, value) {
		return "[REDACTED]"
	}
	if err, ok := value.(error); ok {
		return s.text(err.Error())
	}
	data, err := json.Marshal(value)
	if err != nil {
		return "[UNAVAILABLE]"
	}
	var normalized any
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	if err := decoder.Decode(&normalized); err != nil {
		return "[UNAVAILABLE]"
	}
	return s.nested(normalized, 0)
}

func (s sanitizer) nested(value any, depth int) any {
	if depth > 8 {
		return "[TRUNCATED]"
	}
	switch v := value.(type) {
	case string:
		return s.text(v)
	case map[string]any:
		result := make(map[string]any)
		for key, item := range v {
			if len(result) >= 64 {
				result["_truncated"] = true
				break
			}
			if sensitiveKey(key) && !tokenCount(key, item) {
				result[s.text(key)] = "[REDACTED]"
			} else {
				result[s.text(key)] = s.nested(item, depth+1)
			}
		}
		return result
	case []any:
		if len(v) > 64 {
			v = append(v[:64:64], "[TRUNCATED]")
		}
		for i := range v {
			v[i] = s.nested(v[i], depth+1)
		}
		return v
	default:
		return value
	}
}

func tokenCount(key string, value any) bool {
	switch key {
	case "token_amount", "token_count", "price_tokens", "tokens_spent":
		switch value.(type) {
		case int, int64, int32, uint, uint64, json.Number:
			return true
		}
	}
	return false
}
