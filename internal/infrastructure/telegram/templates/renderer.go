package templates

import (
	"bytes"
	"embed"
	"fmt"
	"html/template"
	"strconv"
	"strings"
	"unicode/utf8"
)

const maxTelegramMessageRunes = 4000

//go:embed commands/*.html notifications/*.html
var templateFS embed.FS

// Renderer renders embedded Telegram HTML templates for bot commands and notifications.
type Renderer struct {
	commands      *template.Template
	notifications *template.Template
}

// NewRenderer parses all embedded Telegram HTML templates.
func NewRenderer() (*Renderer, error) {
	funcs := template.FuncMap{
		"orDefault":   orDefault,
		"formatToman": FormatToman,
		"inc":         func(i int) int { return i + 1 },
		"sub":         func(a, b int) int { return a - b },
	}

	cmdTmpl, err := template.New("commands").Funcs(funcs).ParseFS(templateFS, "commands/*.html")
	if err != nil {
		return nil, fmt.Errorf("telegram templates: parse commands: %w", err)
	}

	notifTmpl, err := template.New("notifications").Funcs(funcs).ParseFS(templateFS, "notifications/*.html")
	if err != nil {
		return nil, fmt.Errorf("telegram templates: parse notifications: %w", err)
	}

	return &Renderer{
		commands:      cmdTmpl,
		notifications: notifTmpl,
	}, nil
}

// MustNewRenderer creates a Renderer from embedded templates and panics on invalid template syntax.
func MustNewRenderer() *Renderer {
	r, err := NewRenderer()
	if err != nil {
		panic(err)
	}
	return r
}

// RenderCommand renders a typed CommandTemplateData using its embedded commands/<name> template
// and truncates safely to Telegram's rune limit.
func (r *Renderer) RenderCommand(data CommandTemplateData) (string, error) {
	if r == nil || r.commands == nil {
		return "", fmt.Errorf("telegram templates: command renderer is not initialized")
	}
	if data == nil {
		return "", fmt.Errorf("telegram templates: command template data is nil")
	}
	name := data.TemplateName()
	var buf bytes.Buffer
	if err := r.commands.ExecuteTemplate(&buf, name, data); err != nil {
		return "", fmt.Errorf("telegram templates: execute command %q: %w", name, err)
	}
	return TruncateRunes(strings.TrimSpace(buf.String()), maxTelegramMessageRunes), nil
}

// RenderNotification renders a template from notifications/<name> and truncates safely to Telegram's rune limit.
func (r *Renderer) RenderNotification(name string, data any) (string, error) {
	if r == nil || r.notifications == nil {
		return "", fmt.Errorf("telegram templates: notification renderer is not initialized")
	}
	var buf bytes.Buffer
	if err := r.notifications.ExecuteTemplate(&buf, name, data); err != nil {
		return "", fmt.Errorf("telegram templates: execute notification %q: %w", name, err)
	}
	return TruncateRunes(strings.TrimSpace(buf.String()), maxTelegramMessageRunes), nil
}

func orDefault(val, fallback string) string {
	if trimmed := strings.TrimSpace(val); trimmed != "" {
		return trimmed
	}
	return fallback
}

// FormatToman formats an integer amount in Toman with comma thousand separators.
func FormatToman(amount int64) string {
	sign := ""
	if amount < 0 {
		sign = "-"
		amount = -amount
	}
	s := strconv.FormatInt(amount, 10)
	if len(s) <= 3 {
		return sign + s
	}
	var b strings.Builder
	b.WriteString(sign)
	rem := len(s) % 3
	if rem > 0 {
		b.WriteString(s[:rem])
		if len(s) > rem {
			b.WriteByte(',')
		}
	}
	for i := rem; i < len(s); i += 3 {
		if i > rem {
			b.WriteByte(',')
		}
		b.WriteString(s[i : i+3])
	}
	return b.String()
}

// TruncateRunes truncates s to at most max runes, appending "..." when truncated.
func TruncateRunes(s string, max int) string {
	if max <= 0 || utf8.RuneCountInString(s) <= max {
		return s
	}
	var b strings.Builder
	count := 0
	for _, r := range s {
		if count >= max-3 {
			break
		}
		b.WriteRune(r)
		count++
	}
	b.WriteString("...")
	return b.String()
}
