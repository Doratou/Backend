package decorator

import (
	"context"
	"errors"
	"testing"

	"github.com/Doratou/Backend/internal/application/adapter"
	"github.com/Doratou/Backend/internal/application/dto"
	"github.com/Doratou/Backend/internal/domain/enum"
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

type adjustmentStub struct {
	adapter.WalletService
	result  *dto.AdminWalletTransactionResponse
	created bool
	err     error
}

func (s *adjustmentStub) AdminAdjust(context.Context, int64, int64, string, dto.AdminWalletAdjustmentRequest) (*dto.AdminWalletTransactionResponse, bool, error) {
	return s.result, s.created, s.err
}

func TestWalletAdjustmentLogsOnlyCommittedChange(t *testing.T) {
	log := &operationLog{}
	stub := &adjustmentStub{
		result:  &dto.AdminWalletTransactionResponse{WalletTransactionResponse: dto.WalletTransactionResponse{ID: 99}},
		created: true,
	}
	service := NewWalletLoggingDecorator(stub, log)
	note := "private admin note"
	request := dto.AdminWalletAdjustmentRequest{
		Direction: enum.WalletAdjustmentIncrease, TokenAmount: 50, Reason: enum.WalletAdjustmentGift, Note: &note,
	}
	const key = "private-idempotency-key"
	failed := errors.New("adjustment failed")
	for _, attempt := range []struct {
		created bool
		err     error
	}{
		{true, nil},
		{false, nil},
		{false, failed},
	} {
		stub.created, stub.err = attempt.created, attempt.err
		result, created, err := service.AdminAdjust(context.Background(), 1, 2, key, request)
		if result != stub.result || created != attempt.created || err != attempt.err {
			t.Fatal("decorator changed operation behavior")
		}
	}
	if log.count != 1 {
		t.Fatalf("expected one audit event, got %d", log.count)
	}
	fields := make(map[string]any)
	for _, field := range log.fields {
		fields[field.Key] = field.Value
		if field.Value == key || field.Value == note || field.Value == &note {
			t.Fatal("private adjustment information was logged")
		}
	}
	if fields["event"] != "admin.wallet.adjustment_applied" || fields["admin_id"] != int64(1) ||
		fields["target_user_id"] != int64(2) || fields["transaction_id"] != int64(99) || fields["token_amount"] != int64(50) {
		t.Fatalf("missing audit fields: %v", fields)
	}
}
