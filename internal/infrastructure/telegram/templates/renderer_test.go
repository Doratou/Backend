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
		data     CommandTemplateData
		contains []string
	}{
		{
			name: "start_linked escapes HTML",
			data: StartLinkedData{
				DisplayName: "Matin <Admin>",
				WebBaseURL:  "https://doratou.ir",
			},
			contains: []string{"Matin &lt;Admin&gt;", "https://doratou.ir"},
		},
		{
			name:     "start_unlinked",
			data:     StartUnlinkedData{WebBaseURL: "http://localhost:3000"},
			contains: []string{"/link 123456", "http://localhost:3000"},
		},
		{
			name:     "link_prompt",
			data:     LinkPromptData{},
			contains: []string{"/link 123456"},
		},
		{
			name:     "link_success",
			data:     LinkSuccessData{DisplayName: "Matin"},
			contains: []string{"Matin", "/settings"},
		},
		{
			name:     "link_error",
			data:     LinkErrorData{Message: "کد منقضی شده"},
			contains: []string{"کد منقضی شده"},
		},
		{
			name: "profile_linked",
			data: ProfileLinkedData{
				Name:          "Matin",
				FriendCode:    "DR-ABCDE",
				Wallet:        2500,
				Email:         "m@example.com",
				EmailVerified: true,
				Phone:         "09123456789",
				PhoneVerified: false,
			},
			contains: []string{"Matin", "DR-ABCDE", "2,500 توکن", "m@example.com", "09123456789", "تایید شده", "تایید نشده"},
		},
		{
			name:     "profile_unlinked",
			data:     ProfileUnlinkedData{},
			contains: []string{"متصل نیست"},
		},
		{
			name:     "settings",
			data:     SettingsData{},
			contains: []string{"تنظیمات اعلان‌های تلگرام"},
		},
		{
			name:     "unlink_confirm",
			data:     UnlinkConfirmData{},
			contains: []string{"قطع اتصال"},
		},
		{
			name:     "unlink_success",
			data:     UnlinkSuccessData{},
			contains: []string{"قطع شد"},
		},
		{
			name:     "unlink_cancelled",
			data:     UnlinkCancelledData{},
			contains: []string{"لغو شد"},
		},
		{
			name: "support",
			data: SupportData{
				SupportUsername: "@NOT_SET_IN_ENV",
				SupportEmail:    "not-set@example.com",
			},
			contains: []string{"@NOT_SET_IN_ENV", "not-set@example.com"},
		},
		{
			name:     "maram",
			data:     MaramData{MaramURL: "https://www.varzesh3.com"},
			contains: []string{"مرام و معرفت", "https://www.varzesh3.com"},
		},
		{
			name:     "help",
			data:     HelpData{},
			contains: []string{"/settings", "/maram"},
		},
		{
			name:     "ping",
			data:     PingData{},
			contains: []string{"من هنوز زنده ام", "https://www.aparat.com/v/juev3o9"},
		},
		{
			name:     "fallback_private",
			data:     FallbackPrivateData{},
			contains: []string{"/help"},
		},
		{
			name:     "action_friend_result accepted",
			data:     FriendActionResultData{Accepted: true, SenderName: "Sara"},
			contains: []string{"پذیرفته شد", "Sara"},
		},
		{
			name:     "action_invite_result rejected",
			data:     InviteActionResultData{Accepted: false, GroupName: "شمال"},
			contains: []string{"رد شد", "شمال"},
		},
		{
			name:     "action_error",
			data:     ActionErrorData{Message: "درخواست یافت نشد"},
			contains: []string{"درخواست یافت نشد"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out, err := r.RenderCommand(tc.data)
			if err != nil {
				t.Fatalf("RenderCommand(%q) error: %v", tc.name, err)
			}
			for _, want := range tc.contains {
				if !strings.Contains(out, want) {
					t.Errorf("RenderCommand(%q) = %q, want substring %q", tc.name, out, want)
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
