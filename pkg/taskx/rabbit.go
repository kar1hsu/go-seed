package taskx

import (
	"context"
	"errors"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
	"github.com/zeromicro/go-zero/core/logx"
)

// Each session has independent publishing and consuming connections so that
// broker flow control on publishers cannot block consumer acknowledgements.
type Broker struct {
	Config      Config
	Concurrency int
	publishing  atomic.Bool
	consuming   atomic.Bool
}
type Handler func(context.Context, string, []byte) error
type Publish func(context.Context, string, string, []byte) error
type Dispatch func(context.Context, Publish) error

var ErrMalformed = errors.New("invalid task message")
var errDisconnected = errors.New("RabbitMQ session unavailable")

func (b *Broker) Ready() bool { return b.publishing.Load() && b.consuming.Load() }

// Only process shutdown is shared. A publisher failure must never cancel an
// unrelated handler, and consumer recovery must not stop outbox delivery.
func (b *Broker) Run(ctx context.Context, dispatch Dispatch, handle Handler) {
	var group sync.WaitGroup
	group.Go(func() { reconnect(ctx, "publisher", func() error { return b.produce(ctx, dispatch) }) })
	group.Go(func() { reconnect(ctx, "consumer", func() error { return b.consumeSession(ctx, handle) }) })
	group.Wait()
}

func reconnect(ctx context.Context, role string, session func() error) {
	for ctx.Err() == nil {
		err := session()
		if ctx.Err() != nil {
			return
		}
		logx.Errorw("RabbitMQ session unavailable; reconnecting", logx.Field("role", role), logx.Field("errorType", errorType(err)))
		select {
		case <-ctx.Done():
			return
		case <-time.After(2 * time.Second):
		}
	}
}

func errorType(err error) string {
	var broker *amqp.Error
	if errors.As(err, &broker) {
		return strconv.Itoa(broker.Code)
	}
	return "connection or publish failure"
}

func openChannel(c Config) (*amqp.Connection, *amqp.Channel, error) {
	conn, err := c.Dial()
	if err != nil {
		return nil, nil, err
	}
	ch, err := conn.Channel()
	if err != nil {
		closeConnection(conn)
		return nil, nil, err
	}
	return conn, ch, nil
}
func closeConnection(conn *amqp.Connection) { _ = conn.CloseDeadline(time.Now().Add(time.Second)) }

func declare(ch *amqp.Channel, name string) error {
	if _, err := ch.QueueDeclare(name+".dead", true, false, false, false, amqp.Table{"x-queue-type": "quorum"}); err != nil {
		return err
	}
	_, err := ch.QueueDeclare(name, true, false, false, false, amqp.Table{
		"x-queue-type": "quorum", "x-dead-letter-exchange": "", "x-dead-letter-routing-key": name + ".dead",
	})
	return err
}

// One outstanding publish per channel. A mandatory return precedes its confirm.
// On any uncertain result discard this session; the outbox lease permits retry.
func publisher(ch *amqp.Channel, name string) Publish {
	returned := ch.NotifyReturn(make(chan amqp.Return, 1))
	return func(ctx context.Context, id, kind string, body []byte) error {
		confirm, err := ch.PublishWithDeferredConfirmWithContext(ctx, "", name, true, false, amqp.Publishing{
			MessageId: id, Type: kind, ContentType: "application/json", DeliveryMode: amqp.Persistent, Body: body,
		})
		if err != nil {
			return err
		}
		if confirm == nil {
			return errDisconnected
		}
		ok, err := confirm.WaitContext(ctx)
		if err != nil {
			return err
		}
		if !ok {
			return errDisconnected
		}
		select {
		case <-returned:
			return errors.New("RabbitMQ message unroutable")
		default:
			return nil
		}
	}
}

func (b *Broker) produce(ctx context.Context, dispatch Dispatch) error {
	conn, ch, err := openChannel(b.Config)
	if err != nil {
		return err
	}
	defer closeConnection(conn)
	if err = declare(ch, b.Config.Name); err != nil {
		return err
	}
	if err = ch.Confirm(false); err != nil {
		return err
	}
	closed := ch.NotifyClose(make(chan *amqp.Error, 1))
	publish := publisher(ch, b.Config.Name)
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	b.publishing.Store(true)
	defer b.publishing.Store(false)
	for ctx.Err() == nil {
		call, cancel := context.WithTimeout(ctx, 5*time.Second)
		var transportErr error
		err = dispatch(call, func(c context.Context, id, kind string, body []byte) error {
			if transportErr != nil {
				return transportErr
			}
			// amqp091-go cannot interrupt a blocked socket write via context alone.
			stop := context.AfterFunc(c, func() { closeConnection(conn) })
			transportErr = publish(c, id, kind, body)
			if !stop() && transportErr == nil {
				transportErr = errDisconnected
			}
			return transportErr
		})
		cancel()
		if transportErr != nil {
			return transportErr
		}
		if err != nil && ctx.Err() == nil {
			logx.Errorw("outbox unavailable; delivery will be retried")
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-closed:
			return errDisconnected
		case <-ticker.C:
		}
	}
	return ctx.Err()
}

func (b *Broker) consumeSession(ctx context.Context, handle Handler) error {
	conn, ch, err := openChannel(b.Config)
	if err != nil {
		return err
	}
	defer closeConnection(conn)
	if err = declare(ch, b.Config.Name); err != nil {
		return err
	}
	if err = ch.Qos(b.Concurrency, 0, false); err != nil {
		return err
	}
	closed := ch.NotifyClose(make(chan *amqp.Error, 1))
	cancelled := ch.NotifyCancel(make(chan string, 1))
	delivery, err := ch.Consume(b.Config.Name, "", false, false, false, false, nil)
	if err != nil {
		return err
	}
	accepting, stop := context.WithCancel(ctx)
	defer stop()
	work, abort := context.WithCancel(context.WithoutCancel(ctx))
	defer abort()
	var wg sync.WaitGroup
	for range b.Concurrency {
		wg.Go(func() {
			defer stop()
			for accepting.Err() == nil {
				select {
				case <-accepting.Done():
					return
				case msg, ok := <-delivery:
					if !ok || accepting.Err() != nil {
						return
					}
					if consume(work, msg, handle) != nil {
						return
					}
				}
			}
		})
	}
	b.consuming.Store(true)
	select {
	case <-accepting.Done():
	case <-closed:
	case <-cancelled:
	}
	b.consuming.Store(false)
	stop()
	// After losing a consumer, let bounded handlers persist their decisions.
	// The eight-second grace period applies only to actual process shutdown.
	drained := make(chan struct{})
	go func() { wg.Wait(); close(drained) }()
	select {
	case <-drained:
	case <-ctx.Done():
		select {
		case <-drained:
		case <-time.After(WorkerShutdownTimeout):
			abort()
			closeConnection(conn)
			<-drained
		}
	}
	return errDisconnected
}

// The quorum queue increments x-delivery-count for basic.reject, including
// on RabbitMQ 4.3 where explicit nack/requeue no longer counts as a failure.
func retryDelay(msg amqp.Delivery) time.Duration {
	var n int64
	switch count := msg.Headers["x-delivery-count"].(type) {
	case int64:
		n = count
	case int32:
		n = int64(count)
	case nil:
		if msg.Redelivered {
			return 0
		}
	default:
		return 0
	}
	if n < 0 || n >= 3 {
		return 0
	}
	return time.Second << n
}

func consume(ctx context.Context, msg amqp.Delivery, handle Handler) error {
	err := handle(ctx, msg.Type, msg.Body)
	if err == nil {
		return msg.Ack(false)
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	delay := retryDelay(msg)
	if errors.Is(err, ErrMalformed) || delay == 0 {
		logx.Errorw("task delivery rejected", logx.Field("malformed", errors.Is(err, ErrMalformed)))
		return msg.Reject(false)
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(delay):
		return msg.Reject(true)
	}
}
