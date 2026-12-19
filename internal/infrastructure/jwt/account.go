package jwt

import "context"

// AccountSessionChecker validates the current account and its session version.
type AccountSessionChecker interface {
	CheckAccountSession(context.Context, int64, int64) error
}

// CheckAccountSession checks that a verified token still belongs to a usable session.
func (maker *JWTMaker) CheckAccountSession(ctx context.Context, userID, version int64) error {
	if maker.accounts == nil {
		return nil
	}
	return maker.accounts.CheckAccountSession(ctx, userID, version)
}
