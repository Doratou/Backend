package templates

import (
	"strings"
	"testing"
)

func TestRenderer_CommandTemplates(t *testing.T) {
	r, err := NewRenderer()
	if err != nil {
		t.Fatalf("NewRenderer() error: %v", err)
	}

	cases := []struct {
		name     string
		template string
		data     any
		contains []string
	}{
		{
			name:     "start_linked escapes HTML",
			template: "start_linked.html",
			data: map[string]any{
				"DisplayName": "Matin <Admin>",
				"WebBaseURL":  "https://doratou.ir",
			},
			contains: []string{"Matin &lt;Admin&gt;", "https://doratou.ir"},
		},
		{
			name:     "start_unlinked",
			template: "start_unlinked.html",
			data:     map[string]any{"WebBaseURL": "http://localhost:3000"},
			contains: []string{"/link 123456", "http://localhost:3000"},
		},
		{
			name:     "support",
			template: "support.html",
			data: map[string]any{
				"SupportUsername": "@NOT_SET_IN_ENV",
				"SupportEmail":    "not-set@example.com",
			},
			contains: []string{"@NOT_SET_IN_ENV", "not-set@example.com"},
		},
		{
			name:     "maram",
			template: "maram.html",
			data:     map[string]any{"MaramURL": "https://www.varzesh3.com"},
			contains: []string{"مرام و معرفت", "https://www.varzesh3.com"},
		},
		{
			name:     "ping",
			template: "ping.html",
			data:     nil,
			contains: []string{"همه‌چی روبه‌راهه"},
		},
		{
			name:     "action_friend_result accepted",
			template: "action_friend_result.html",
			data:     map[string]any{"Accepted": true, "SenderName": "Sara"},
			contains: []string{"پذیرفته شد", "Sara"},
		},
		{
			name:     "action_invite_result rejected",
			template: "action_invite_result.html",
			data:     map[string]any{"Accepted": false, "GroupName": "شمال"},
			contains: []string{"رد شد", "شمال"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out, err := r.RenderCommand(tc.template, tc.data)
			if err != nil {
				t.Fatalf("RenderCommand(%q) error: %v", tc.template, err)
			}
			for _, want := range tc.contains {
				if !strings.Contains(out, want) {
					t.Errorf("RenderCommand(%q) = %q, want substring %q", tc.template, out, want)
				}
			}
		})
	}
}

func TestFormatTomanAndTruncateRunes(t *testing.T) {
	if got := FormatToman(0); got != "0" {
		t.Errorf("FormatToman(0) = %q, want 0", got)
	}
	if got := FormatToman(1250000); got != "1,250,000" {
		t.Errorf("FormatToman(1250000) = %q, want 1,250,000", got)
	}
	if got := FormatToman(-5000); got != "-5,000" {
		t.Errorf("FormatToman(-5000) = %q, want -5,000", got)
	}

	long := strings.Repeat("سلام", 1500)
	truncated := TruncateRunes(long, 100)
	if !strings.HasSuffix(truncated, "...") {
		t.Errorf("expected truncated suffix '...', got %q", truncated)
	}
	if len([]rune(truncated)) != 100 {
		t.Errorf("expected 100 runes, got %d", len([]rune(truncated)))
	}
}
