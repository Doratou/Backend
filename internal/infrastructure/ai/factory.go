package ai

import (
	"fmt"
	"strings"

	"github.com/Doratou/Backend/bootstrap"
	"github.com/Doratou/Backend/internal/application/adapter"
)

const (
	ProviderAvalAI      = "avalai"
	ProviderTokenRouter = "tokenrouter"
)

// NewClientFromEnv selects and builds the configured LLMClient and returns the
// client along with the active model identifier.
func NewClientFromEnv(
	aiCfg bootstrap.AIConfig,
	avalaiCfg bootstrap.AvalAIConfig,
	tokenRouterCfg bootstrap.TokenRouterConfig,
) (adapter.LLMClient, string, error) {
	provider := strings.ToLower(strings.TrimSpace(aiCfg.Provider))
	if provider == "" {
		provider = ProviderAvalAI
	}

	switch provider {
	case ProviderAvalAI:
		return NewAvalAIClient(AvalAIConfig{
			APIKey:  avalaiCfg.APIKey,
			BaseURL: avalaiCfg.BaseURL,
			Model:   avalaiCfg.Model,
			Timeout: aiCfg.RequestTimeout,
		}), avalaiCfg.Model, nil
	case ProviderTokenRouter:
		return NewOpenAICompatibleClient(OpenAICompatibleConfig{
			ProviderName: ProviderTokenRouter,
			APIKey:       tokenRouterCfg.APIKey,
			BaseURL:      tokenRouterCfg.BaseURL,
			Model:        tokenRouterCfg.Model,
			Timeout:      aiCfg.RequestTimeout,
		}), tokenRouterCfg.Model, nil
	default:
		return nil, "", fmt.Errorf("unsupported AI_PROVIDER %q (supported: %s, %s)", aiCfg.Provider, ProviderAvalAI, ProviderTokenRouter)
	}
}
