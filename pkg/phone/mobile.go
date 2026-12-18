package phone

import (
	"errors"
	"strings"
)

var ErrInvalidMobile = errors.New("invalid mobile phone number")

// NormalizeMobile returns country-code-prefixed digits for the SMS gateway.
// Iranian local numbers are supported alongside international numbers. Callers
// keep the original identifier for existing account and OTP cache lookups.
func NormalizeMobile(input string) (string, error) {
	number := strings.Map(func(r rune) rune {
		switch {
		case r >= '۰' && r <= '۹':
			return '0' + r - '۰'
		case r >= '٠' && r <= '٩':
			return '0' + r - '٠'
		default:
			return r
		}
	}, strings.TrimSpace(input))
	switch {
	case strings.HasPrefix(number, "+"):
		number = strings.TrimPrefix(number, "+")
	case strings.HasPrefix(number, "00"):
		number = strings.TrimPrefix(number, "00")
	case strings.HasPrefix(number, "09") && len(number) == 11:
		number = "98" + number[1:]
	}
	if len(number) < 8 || len(number) > 15 || number[0] == '0' {
		return "", ErrInvalidMobile
	}
	for _, digit := range number {
		if digit < '0' || digit > '9' {
			return "", ErrInvalidMobile
		}
	}
	if strings.HasPrefix(number, "98") && (len(number) != 12 || number[2] != '9') {
		return "", ErrInvalidMobile
	}
	return number, nil
}
