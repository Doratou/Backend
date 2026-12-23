package bootstrap

import (
	"fmt"
	"strings"
)

type l2L1LimitRule struct {
	enabled bool
	l2Key   string
	l2Val   int
	l1Key   string
	l1Val   int
}

func (e *Environment) validate() error {
	if e.Wallet.MockSuccessPercent < 0 || e.Wallet.MockSuccessPercent > 100 {
		return fmt.Errorf("WALLET_MOCK_SUCCESS_PERCENT must be between 0 and 100")
	}
	if mode := strings.ToLower(strings.TrimSpace(e.EventBus.Mode)); mode != "" && mode != "sync" && mode != "async" {
		return fmt.Errorf("EVENT_BUS_MODE must be sync or async")
	}
	if e.SMS.RequestTimeout <= 0 {
		return fmt.Errorf("FERZZ_REQUEST_TIMEOUT must be positive")
	}
	if e.Cron.PremiumExpiringRatioPct <= 0 || e.Cron.PremiumExpiringRatioPct >= 100 {
		return fmt.Errorf("CRON_PREMIUM_EXPIRING_RATIO_PERCENT must be between 1 and 99")
	}
	if e.PoW.Difficulty < 0 {
		return fmt.Errorf("POW_DIFFICULTY must be non-negative")
	}
	if err := e.validateRateLimits(); err != nil {
		return err
	}
	return nil
}

func (e *Environment) validateRateLimits() error {
	rl := e.RateLimit
	if rl.Enabled {
		nonNegative := []struct {
			key string
			val int
		}{
			{"RL_GLOBAL_PER_MINUTE", rl.GlobalPerMinute},
			{"RL_OTP_PER_MINUTE", rl.OTPPerMinute},
			{"RL_AUTH_L1_PER_MINUTE", rl.AuthL1PerMinute},
			{"RL_AUTH_L2_PER_MINUTE", rl.AuthL2PerMinute},
			{"RL_CAPTCHA_L1_PER_MINUTE", rl.CaptchaL1PerMinute},
			{"RL_CAPTCHA_L2_PER_MINUTE", rl.CaptchaL2PerMinute},
			{"RL_LOOKUP_L1_PER_MINUTE", rl.LookupL1PerMinute},
			{"RL_LOOKUP_L2_PER_MINUTE", rl.LookupL2PerMinute},
			{"RL_AI_PER_MINUTE", rl.AIPerMinute},
			{"RL_WEATHER_PER_MINUTE", rl.WeatherPerMinute},
			{"RL_UPLOAD_PER_MINUTE", rl.UploadPerMinute},
			{"RL_DOWNLOAD_PER_MINUTE", rl.DownloadPerMinute},
			{"RL_SOCIAL_WRITE_PER_MINUTE", rl.SocialWritePerMinute},
			{"RL_GROUP_WRITE_PER_MINUTE", rl.GroupWritePerMinute},
			{"RL_READ_PER_MINUTE", rl.ReadPerMinute},
			{"RL_WS_CONNECT_PER_MINUTE", rl.WSConnectPerMinute},
			{"RL_ADMIN_PER_MINUTE", rl.AdminPerMinute},
		}
		for _, item := range nonNegative {
			if item.val < 0 {
				return fmt.Errorf("%s must be non-negative", item.key)
			}
		}
	}

	l2L1Rules := []l2L1LimitRule{
		{e.PoW.Enabled, "POW_L2_LIMIT", e.PoW.L2Limit, "POW_L1_LIMIT", e.PoW.L1Limit},
		{rl.Enabled, "RL_AUTH_L2_PER_MINUTE", rl.AuthL2PerMinute, "RL_AUTH_L1_PER_MINUTE", rl.AuthL1PerMinute},
		{rl.Enabled, "RL_CAPTCHA_L2_PER_MINUTE", rl.CaptchaL2PerMinute, "RL_CAPTCHA_L1_PER_MINUTE", rl.CaptchaL1PerMinute},
		{rl.Enabled, "RL_LOOKUP_L2_PER_MINUTE", rl.LookupL2PerMinute, "RL_LOOKUP_L1_PER_MINUTE", rl.LookupL1PerMinute},
	}
	for _, rule := range l2L1Rules {
		if rule.enabled && rule.l2Val > 0 && rule.l1Val > 0 && rule.l2Val >= rule.l1Val {
			return fmt.Errorf("%s (%d) must be strictly less than %s (%d)", rule.l2Key, rule.l2Val, rule.l1Key, rule.l1Val)
		}
	}
	return nil
}
