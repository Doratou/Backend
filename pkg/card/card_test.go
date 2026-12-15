package card

import (
	"errors"
	"testing"
)

func TestValidateNumber(t *testing.T) {
	valid := []string{
		"6037997512345670",
		"6219861012345673",
	}
	for _, num := range valid {
		if err := ValidateNumber(num); err != nil {
			t.Errorf("expected valid card number %q, got err=%v", num, err)
		}
	}

	invalidFormat := []string{
		"",
		"603799751234567",
		"60379975123456700",
		"6037-9975-1234-5670",
		"6037 9975 1234 5670",
		"۶۰۳۷۹۹۷۵۱۲۳۴۵۶۷۰",
		"603799751234567a",
	}
	for _, num := range invalidFormat {
		err := ValidateNumber(num)
		if !errors.Is(err, ErrInvalidCardFormat) {
			t.Errorf("expected ErrInvalidCardFormat for %q, got %v", num, err)
		}
	}

	invalidChecksum := []string{
		"6037997512345671",
		"6219861012345670",
		"0000000000000000",
	}
	for _, num := range invalidChecksum {
		err := ValidateNumber(num)
		if !errors.Is(err, ErrInvalidCardChecksum) {
			t.Errorf("expected ErrInvalidCardChecksum for %q, got %v", num, err)
		}
	}
}

func TestIsValidLuhn(t *testing.T) {
	if IsValidLuhn("") {
		t.Error("expected empty string to fail Luhn")
	}
	if IsValidLuhn("6037a97512345670") {
		t.Error("expected non-digit string to fail Luhn")
	}
	if !IsValidLuhn("79927398713") {
		t.Error("expected classic 11-digit Luhn example to pass")
	}
	if IsValidLuhn("79927398710") {
		t.Error("expected bad check digit to fail Luhn")
	}
}
