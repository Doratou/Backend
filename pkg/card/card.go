package card

import "errors"

const CardNumberLength = 16

var (
	ErrInvalidCardFormat   = errors.New("card number must be exactly 16 ASCII digits")
	ErrInvalidCardChecksum = errors.New("card number failed Luhn checksum validation")
)

// ValidateNumber checks that input consists of exactly 16 contiguous ASCII digits,
// is not all zeros, and satisfies the Luhn check digit algorithm.
func ValidateNumber(input string) error {
	if len(input) != CardNumberLength {
		return ErrInvalidCardFormat
	}
	nonZero := false
	for i := 0; i < len(input); i++ {
		c := input[i]
		if c < '0' || c > '9' {
			return ErrInvalidCardFormat
		}
		if c != '0' {
			nonZero = true
		}
	}
	if !nonZero || !IsValidLuhn(input) {
		return ErrInvalidCardChecksum
	}
	return nil
}

// IsValidLuhn reports whether digits (1+ ASCII decimal digits) passes the Luhn mod-10 checksum.
func IsValidLuhn(digits string) bool {
	if len(digits) == 0 {
		return false
	}
	sum := 0
	double := false
	for i := len(digits) - 1; i >= 0; i-- {
		c := digits[i]
		if c < '0' || c > '9' {
			return false
		}
		d := int(c - '0')
		if double {
			d *= 2
			if d > 9 {
				d -= 9
			}
		}
		sum += d
		double = !double
	}
	return sum%10 == 0
}
