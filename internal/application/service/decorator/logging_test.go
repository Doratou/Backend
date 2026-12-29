package decorator

import (
	"context"
	"errors"
	"testing"

	"github.com/Doratou/Backend/internal/application/adapter"
	"github.com/Doratou/Backend/internal/application/dto"
	domainlogger "github.com/Doratou/Backend/internal/domain/logger"
)

type operationLog struct {
	domainlogger.Nop
	count  int
	fields []domainlogger.Field
}

func (l *operationLog) With(fields ...domainlogger.Field) domainlogger.Logger { return l }
func (l *operationLog) Info(_ context.Context, _ string, fields ...domainlogger.Field) {
	l.count++
	l.fields = fields
}

type purchaseStub struct {
	adapter.WalletService
	calls    int
	response *dto.WalletTransactionResponse
	err      error
	key      string
}

func (s *purchaseStub) Purchase(_ context.Context, _ int64, key string, _ dto.WalletPurchaseRequest) (*dto.WalletTransactionResponse, bool, error) {
	s.calls++
	s.key = key
	return s.response, true, s.err
}

func TestLoggingDecoratorPreservesResultsAndErrors(t *testing.T) {
	for _, fails := range []bool{false, true} {
		log := &operationLog{}
		stub := &purchaseStub{response: &dto.WalletTransactionResponse{ID: 99}}
		if fails {
			stub.err = errors.New("purchase failed")
		}
		service := NewWalletLoggingDecorator(stub, log)
		result, created, err := service.Purchase(context.Background(), 12, "private-idempotency-key", dto.WalletPurchaseRequest{})
		if result != stub.response || !created || err != stub.err || stub.calls != 1 || stub.key != "private-idempotency-key" {
			t.Fatal("decorator changed operation behavior")
		}
		if fails && log.count != 0 {
			t.Fatal("failed transaction logged as success")
		}
		if !fails && log.count != 1 {
			t.Fatal("success event missing")
		}
		for _, field := range log.fields {
			if field.Value == "private-idempotency-key" {
				t.Fatal("private key was logged")
			}
		}
	}
}

func TestOperationFieldsRejectCredentialsAndBodies(t *testing.T) {
	fields := operationFields(struct {
		ID                                 int64
		Password, AccessToken, Body, Title string
	}{7, "secret", "token", "payload", "private text"})
	if len(fields) != 1 || fields[0].Key != "id" || fields[0].Value != int64(7) {
		t.Fatal("operation fields must use an allow list")
	}
}
