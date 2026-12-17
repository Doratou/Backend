package service

import (
	"context"
	"errors"
	"testing"

	"github.com/Doratou/Backend/internal/domain/entity"
	"github.com/Doratou/Backend/internal/domain/event"
	"github.com/Doratou/Backend/internal/domain/exception"
	"github.com/Doratou/Backend/internal/domain/finance"
	domainDB "github.com/Doratou/Backend/internal/domain/repository/DB"
	"github.com/Doratou/Backend/internal/infrastructure/eventbus/inmemory"
)

type pubTestTrxManager struct {
	inTx      bool
	committed bool
	commitErr error
}

func (m *pubTestTrxManager) WithTransaction(ctx context.Context, fn func(trxCtx context.Context) error) error {
	m.committed = false
	m.inTx = true
	err := fn(ctx)
	m.inTx = false
	if err != nil {
		return err
	}
	if m.commitErr != nil {
		return m.commitErr
	}
	m.committed = true
	return nil
}

type capturedPubEvent struct {
	ev        event.Event
	insideTx  bool
	committed bool
}

func newSyncBus() *inmemory.InMemoryBus {
	return inmemory.NewInMemoryBus(inmemory.Config{Mode: inmemory.ModeSync})
}

func subscribeCaptured[E event.Event](t *testing.T, bus *inmemory.InMemoryBus, trx *pubTestTrxManager, out *[]capturedPubEvent) {
	t.Helper()
	if _, err := event.Subscribe(bus, func(_ context.Context, ev E) error {
		record := capturedPubEvent{ev: ev}
		if trx != nil {
			record.insideTx = trx.inTx
			record.committed = trx.committed
		}
		*out = append(*out, record)
		return nil
	}); err != nil {
		t.Fatalf("subscribe %T failed: %v", *new(E), err)
	}
}

func assertPostCommitEvent(t *testing.T, rec capturedPubEvent) {
	t.Helper()
	if rec.insideTx {
		t.Fatalf("event %T (%s) published inside active transaction", rec.ev, rec.ev.EventType())
	}
	if !rec.committed {
		t.Fatalf("event %T (%s) published before transaction commit", rec.ev, rec.ev.EventType())
	}
}

type pubTestUserRepo struct {
	domainDB.UserRepository
	users map[int64]*entity.User
}

func (m *pubTestUserRepo) FindByID(_ context.Context, id int64) (*entity.User, error) {
	if u, ok := m.users[id]; ok {
		return u, nil
	}
	return nil, exception.ErrUserNotFound
}

type pubTestURLResolver struct{}

func (pubTestURLResolver) ResolveAccessURLs(_ context.Context, _ int64, _ []int64) (map[int64]string, error) {
	return map[int64]string{}, nil
}

type pubTestBalanceRepo struct {
	domainDB.FinancialBalanceRepository
	data finance.BalanceData
	err  error
}

func (m *pubTestBalanceRepo) LoadBalanceData(_ context.Context, _ int64) (finance.BalanceData, error) {
	if m.err != nil {
		return finance.BalanceData{}, m.err
	}
	return m.data, nil
}

var errSimulatedCommit = errors.New("simulated commit failure")
