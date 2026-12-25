package subscriber

import "github.com/Doratou/Backend/internal/domain/event"

type subscriptionBatch struct {
	subs []event.Subscription
}

func (b *subscriptionBatch) add(s event.Subscription, err error) error {
	if err != nil {
		for _, existing := range b.subs {
			existing.Unsubscribe()
		}
		return err
	}
	b.subs = append(b.subs, s)
	return nil
}
