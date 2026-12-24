package taskx

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"testing"
)

func TestWorkerRoutesExactTypesAcrossDomains(t *testing.T) {
	module := func(name string) WorkerModule {
		kind := name + ".execute.v1"
		return WorkerModule{
			Name: name,
			Handlers: map[string]MessageHandler{
				kind: func(ctx context.Context, body []byte) error {
					if string(body) != name {
						return fmt.Errorf("wrong handler %s for %s", name, body)
					}
					return ctx.Err()
				},
			},
			Dispatch: func(ctx context.Context, publish Publish) error {
				return publish(ctx, name+"-1", kind, []byte(name))
			},
		}
	}
	system, member := module("system"), module("member")
	w, err := NewWorker(system, member)
	if err != nil {
		t.Fatal(err)
	}
	// Mutating the caller's maps after startup must not change routing.
	delete(system.Handlers, "system.execute.v1")
	var sent []string
	err = w.Dispatch(t.Context(), func(ctx context.Context, id, kind string, body []byte) error {
		sent = append(sent, id)
		return w.Handle(ctx, kind, body)
	})
	if err != nil || !slices.Equal(sent, []string{"system-1", "member-1"}) {
		t.Fatal(sent, err)
	}
	for _, kind := range []string{"", "report.execute.v1", "system.execute.v1.extra", "member.execute.v2"} {
		if !errors.Is(w.Handle(t.Context(), kind, nil), ErrMalformed) {
			t.Fatal("unregistered type reached a handler", kind)
		}
	}
	var g sync.WaitGroup
	for i := range 20 {
		g.Go(func() {
			name := []string{"system", "member"}[i%2]
			if err := w.Handle(t.Context(), name+".execute.v1", []byte(name)); err != nil {
				t.Error(err)
			}
		})
	}
	g.Wait()
}

func TestInvalidRegistrationsFailBeforeStartup(t *testing.T) {
	handler := func(context.Context, []byte) error { return nil }
	a := WorkerModule{Name: "a", Handlers: map[string]MessageHandler{"a.run": handler}}
	for i, modules := range [][]WorkerModule{
		nil, {{}}, {{Name: "a"}}, {{Name: " ", Handlers: a.Handlers}},
		{a, {Name: "a", Handlers: map[string]MessageHandler{"b.run": handler}}},
		{a, {Name: "b", Handlers: a.Handlers}},
		{{Name: "a", Handlers: map[string]MessageHandler{"": handler}}},
		{{Name: "a", Handlers: map[string]MessageHandler{"run": nil}}},
	} {
		if w, err := NewWorker(modules...); err == nil || w != nil {
			t.Errorf("invalid worker registration %d accepted", i)
		}
	}
	src := ScheduleSource{Name: "a", Scan: func(context.Context) error { return nil }}
	for i, sources := range [][]ScheduleSource{nil, {src, src}, {{Name: "a"}}, {{Name: "", Scan: src.Scan}}} {
		if s, err := NewScheduler(sources...); err == nil || s != nil {
			t.Errorf("invalid scheduler registration %d accepted", i)
		}
	}
}

func TestDispatchAndScanKeepFailuresIsolatedAndRespectCancellation(t *testing.T) {
	unavailable := errors.New("first domain unavailable")
	var calls []string
	invoke := func(name string) error {
		calls = append(calls, name)
		if name == "a" {
			return unavailable
		}
		return nil
	}
	var sources []ScheduleSource
	var modules []WorkerModule
	for _, name := range []string{"a", "b", "c"} {
		sources = append(sources, ScheduleSource{Name: name, Scan: func(context.Context) error { return invoke(name) }})
		modules = append(modules, WorkerModule{
			Name:     name,
			Handlers: map[string]MessageHandler{name: func(context.Context, []byte) error { return nil }},
			Dispatch: func(context.Context, Publish) error { return invoke(name) },
		})
	}
	modules[2].Dispatch = nil // A consumer-only module has no outbox.
	w, err := NewWorker(modules...)
	if err != nil {
		t.Fatal(err)
	}
	s, err := NewScheduler(sources...)
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Dispatch(t.Context(), nil); !errors.Is(err, unavailable) || !slices.Equal(calls, []string{"a", "b"}) {
		t.Fatal(calls, err)
	}
	calls = nil
	if err := s.Scan(t.Context()); !errors.Is(err, unavailable) || !slices.Equal(calls, []string{"a", "b", "c"}) {
		t.Fatal(calls, err)
	}
	calls = nil
	stopped, cancel := context.WithCancel(t.Context())
	cancel()
	if !errors.Is(s.Scan(stopped), context.Canceled) || !errors.Is(w.Dispatch(stopped, nil), context.Canceled) || len(calls) != 0 {
		t.Fatal("shutdown must stop new registrations", calls)
	}
}
