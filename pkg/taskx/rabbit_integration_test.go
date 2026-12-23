//go:build integration

package taskx_test

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kar1hsu/go-seed/pkg/taskx"
	"github.com/kar1hsu/go-seed/pkg/taskx/taskxtest"
)

func TestRabbitRecoveryAndDeadLetter(t *testing.T) {
	config := taskxtest.Queue(t)
	broker := &taskx.Broker{Config: config, Concurrency: 2}
	conn, err := config.Dial()
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	ch, err := conn.Channel()
	if err != nil {
		t.Fatal(err)
	}
	defer ch.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	done := make(chan struct{})
	defer func() { cancel(); <-done }()
	var received atomic.Int32
	type message struct {
		id      string
		confirm chan error
	}
	work := make(chan message, 1)
	dispatch := func(ctx context.Context, publish taskx.Publish) error {
		select {
		case m := <-work:
			err := publish(ctx, m.id, "test", []byte(m.id))
			m.confirm <- err
			return err
		default:
			return nil
		}
	}
	go func() {
		defer close(done)
		broker.Run(ctx, dispatch, func(_ context.Context, kind string, body []byte) error {
			if kind != "test" || string(body) == "bad" {
				return taskx.ErrMalformed
			}
			if received.Add(1) == 1 {
				return errors.New("transient database outage")
			}
			return nil
		})
	}()
	send := func(id string) {
		t.Helper()
		confirm := make(chan error, 1)
		work <- message{id, confirm}
		select {
		case err := <-confirm:
			if err != nil {
				t.Fatal(err)
			}
		case <-ctx.Done():
			t.Fatal("missing publish confirmation")
		}
	}
	wait := func(test func() bool) {
		t.Helper()
		for !test() {
			if ctx.Err() != nil {
				t.Fatal("timeout waiting for RabbitMQ")
			}
			time.Sleep(25 * time.Millisecond)
		}
	}
	send("retry")
	wait(func() bool { return received.Load() == 2 })
	send("bad")
	wait(func() bool {
		msg, ok, err := ch.Get(config.Name+".dead", true)
		if err != nil {
			t.Fatal(err)
		}
		if ok && (msg.MessageId != "bad" || msg.DeliveryMode != 2) {
			t.Fatal("unexpected dead letter")
		}
		return ok
	})
	// A broker-side consumer cancellation must invalidate readiness and cause a redeclare.
	if _, err := ch.QueueDelete(config.Name, false, false, false); err != nil {
		t.Fatal(err)
	}
	wait(func() bool { return !broker.Ready() })
	wait(broker.Ready)
	send("after-recovery")
	wait(func() bool { return received.Load() == 3 })
}

// A timed-out publish used to tear down the consumer and cancel in-flight work
// after the process shutdown grace period, even with a healthy consumer.
func TestPublisherTimeoutDoesNotInterruptConsumer(t *testing.T) {
	config := taskxtest.Queue(t)
	broker := &taskx.Broker{Config: config, Concurrency: 1}
	ctx, stop := context.WithTimeout(context.Background(), 25*time.Second)
	done := make(chan struct{})
	defer func() { stop(); <-done }()
	started, interrupted, release, finished := make(chan struct{}), make(chan struct{}), make(chan struct{}), make(chan struct{})
	var calls atomic.Int32
	var faults atomic.Int32
	sent := false
	go func() {
		defer close(done)
		broker.Run(ctx, func(c context.Context, p taskx.Publish) error {
			if !sent {
				err := p(c, "long", "test", nil)
				sent = err == nil
				return err
			}
			select {
			case <-started:
				if faults.Load() < 3 {
					expired, cancel := context.WithCancel(c)
					cancel()
					err := p(expired, "deadline", "test", nil)
					if errors.Is(err, context.Canceled) {
						faults.Add(1)
					}
					return err
				}
			default:
			}
			return nil
		}, func(c context.Context, _ string, _ []byte) error {
			if calls.Add(1) != 1 {
				return nil
			}
			close(started)
			select {
			case <-release:
				close(finished)
				return nil
			case <-c.Done():
				close(interrupted)
				return c.Err()
			}
		})
	}()
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal("initial delivery missing")
	}
	select {
	case <-interrupted:
		t.Fatal("publisher cancelled handler")
	case <-time.After(taskx.WorkerShutdownTimeout + 4*time.Second):
	}
	close(release)
	select {
	case <-finished:
	case <-ctx.Done():
		t.Fatal("handler never finished")
	}
	if calls.Load() != 1 || faults.Load() != 3 || !broker.Ready() {
		t.Fatal(calls.Load(), faults.Load(), broker.Ready())
	}
}

func TestPersistentTransportFailureIsDeadLettered(t *testing.T) {
	config := taskxtest.Queue(t)
	broker := &taskx.Broker{Config: config, Concurrency: 1}
	conn, err := config.Dial()
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	ch, err := conn.Channel()
	if err != nil {
		t.Fatal(err)
	}
	defer ch.Close()
	ctx, stop := context.WithTimeout(context.Background(), 22*time.Second)
	done := make(chan struct{})
	defer func() { stop(); <-done }()
	var attempts atomic.Int32
	sent := false
	go func() {
		defer close(done)
		broker.Run(ctx, func(c context.Context, p taskx.Publish) error {
			if sent {
				return nil
			}
			err := p(c, "unavailable", "test", nil)
			sent = err == nil
			return err
		}, func(context.Context, string, []byte) error {
			attempts.Add(1)
			return errors.New("cannot persist decision")
		})
	}()
	for ctx.Err() == nil {
		time.Sleep(75 * time.Millisecond)
		if !broker.Ready() {
			continue
		}
		msg, ok, err := ch.Get(config.Name+".dead", true)
		if err != nil {
			t.Fatal(err)
		}
		if ok {
			if msg.MessageId != "unavailable" || attempts.Load() != 4 {
				t.Fatal("unexpected dead letter", msg.MessageId, attempts.Load())
			}
			return
		}
	}
	t.Fatal("delivery never stopped", attempts.Load())
}
