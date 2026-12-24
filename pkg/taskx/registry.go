package taskx

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// Publish sends a versioned envelope. The domain owns the payload and delivery ID.
type Publish func(ctx context.Context, id, kind string, body []byte) error
type Dispatch func(context.Context, Publish) error
type MessageHandler func(context.Context, []byte) error

var ErrMalformed = errors.New("invalid task message")

// WorkerModule registers a domain's consumers and optional transactional outbox.
type WorkerModule struct {
	Name     string
	Handlers map[string]MessageHandler
	Dispatch Dispatch
}

type Worker struct {
	handlers map[string]MessageHandler
	outboxes []Dispatch
}

// NewWorker takes a snapshot at startup. No global registration or prefix routing.
func NewWorker(modules ...WorkerModule) (*Worker, error) {
	if len(modules) == 0 {
		return nil, errors.New("worker has no modules")
	}
	w := &Worker{handlers: make(map[string]MessageHandler)}
	seen := make(map[string]bool)
	for _, m := range modules {
		if !validName(m.Name) || seen[m.Name] || len(m.Handlers) == 0 {
			return nil, fmt.Errorf("invalid or duplicate worker module %q", m.Name)
		}
		seen[m.Name] = true
		for kind, handle := range m.Handlers {
			if !validName(kind) || handle == nil || w.handlers[kind] != nil {
				return nil, fmt.Errorf("invalid or duplicate message type %q in %q", kind, m.Name)
			}
			w.handlers[kind] = handle
		}
		if m.Dispatch != nil {
			w.outboxes = append(w.outboxes, m.Dispatch)
		}
	}
	return w, nil
}

func validName(name string) bool {
	return name != "" && !strings.ContainsAny(name, " \r\n\t")
}

func (w *Worker) Handle(ctx context.Context, kind string, body []byte) error {
	handle := w.handlers[kind]
	if handle == nil {
		return ErrMalformed
	}
	return handle(ctx, body)
}

func (w *Worker) Dispatch(ctx context.Context, publish Publish) error {
	return runAll(ctx, len(w.outboxes), func(i int) error {
		return w.outboxes[i](ctx, publish)
	})
}

// ScheduleSource registers a scan, not a business handler. A scan only
// materializes due work. The worker owns execution and retries.
type ScheduleSource struct {
	Name string
	Scan func(context.Context) error
}

type Scheduler struct {
	scans []func(context.Context) error
}

func NewScheduler(sources ...ScheduleSource) (*Scheduler, error) {
	if len(sources) == 0 {
		return nil, errors.New("scheduler has no sources")
	}
	s := &Scheduler{}
	seen := make(map[string]bool)
	for _, source := range sources {
		if !validName(source.Name) || seen[source.Name] || source.Scan == nil {
			return nil, fmt.Errorf("invalid or duplicate schedule source %q", source.Name)
		}
		seen[source.Name] = true
		s.scans = append(s.scans, source.Scan)
	}
	return s, nil
}

func (s *Scheduler) Scan(ctx context.Context) error {
	return runAll(ctx, len(s.scans), func(i int) error { return s.scans[i](ctx) })
}

// Serialize access to the publisher. One domain's failed scan must not
// prevent the others from running while this pass still has time.
func runAll(ctx context.Context, count int, call func(int) error) error {
	var failures []error
	for i := range count {
		if err := ctx.Err(); err != nil {
			failures = append(failures, err)
			break
		}
		if err := call(i); err != nil {
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
}
