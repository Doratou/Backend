package ai

import (
	"time"

	"github.com/Doratou/Backend/internal/application/adapter"
)

type AvalAIConfig struct {
	APIKey  string
	BaseURL string // مثلا https://api.avalai.ir/v1
	Model   string // مثلا gpt-4o-mini
	Timeout time.Duration
}

func NewAvalAIClient(cfg AvalAIConfig) adapter.LLMClient {
	return NewOpenAICompatibleClient(OpenAICompatibleConfig{
		ProviderName: ProviderAvalAI,
		APIKey:       cfg.APIKey,
		BaseURL:      cfg.BaseURL,
		Model:        cfg.Model,
		Timeout:      cfg.Timeout,
	})
}
