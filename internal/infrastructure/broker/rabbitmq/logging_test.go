package rabbitmq

import (
	"context"
	"strings"
	"testing"

	domain_broker "github.com/Doratou/Backend/internal/domain/broker"
)

func TestHandlerPanicReturnsFailureForExistingRetryPath(t *testing.T) {
	err := invokeHandler(context.Background(), func(context.Context, domain_broker.Delivery) error { panic("handler failed") }, nil)
	if err == nil || !strings.Contains(err.Error(), "handler failed") {
		t.Fatal("panic should return an error to the existing retry flow")
	}
}
