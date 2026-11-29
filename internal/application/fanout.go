package application

import (
	"context"
	"errors"
	"fmt"

	"github.com/Juanqu261/conn/internal/protocol"
)

// write runs fn in one read-write transaction whose AppendEvent also creates
// the event's Bell tower notifications and bridge deliveries. Every
// qualifying write path therefore notifies and enqueues in the same
// transaction as its event (decision 0014), and nothing is notified or sent
// for an event that does not commit.
func (p *Projects) write(ctx context.Context, fn func(Tx) error) error {
	return p.Store.Write(ctx, func(tx Tx) error {
		return fn(fanoutTx{Tx: tx, projects: p})
	})
}

type fanoutTx struct {
	Tx
	projects *Projects
}

func (t fanoutTx) AppendEvent(ctx context.Context, event protocol.EventEnvelope) (int64, error) {
	sequence, err := t.Tx.AppendEvent(ctx, event)
	if err != nil {
		return 0, err
	}
	event.EventSequence = sequence
	if err := t.projects.notifyEvent(ctx, t.Tx, event); err != nil {
		return 0, fmt.Errorf("notify %s: %w", event.EventType(), err)
	}
	if err := t.projects.enqueueBridges(ctx, t.Tx, event); err != nil {
		return 0, fmt.Errorf("enqueue bridges for %s: %w", event.EventType(), err)
	}
	return sequence, nil
}

func isNotFound(err error) bool { return errors.Is(err, ErrNotFound) }
