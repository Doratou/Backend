package phone

import "testing"

func TestNormalizeMobile(t *testing.T) {
	for _, input := range []string{"09123456789", "+989123456789", "00989123456789", "989123456789", " 09123456789 ", "۰۹۱۲۳۴۵۶۷۸۹", "٠٩١٢٣٤٥٦٧٨٩"} {
		got, err := NormalizeMobile(input)
		if err != nil || got != "989123456789" {
			t.Errorf("normalize %q: got %q, err=%v", input, got, err)
		}
	}
	if got, err := NormalizeMobile("+12025550101"); err != nil || got != "12025550101" {
		t.Fatalf("international number: %q, %v", got, err)
	}
	for _, input := range []string{"", " ", "12345", "0912345", "0098", "982112345678", "98912345678", "0912-3456789", "0912 3456789", "user@example.com", "++989123456789", "+0000000000", "1234567890123456"} {
		if _, err := NormalizeMobile(input); err == nil {
			t.Errorf("accepted invalid number %q", input)
		}
	}
}
