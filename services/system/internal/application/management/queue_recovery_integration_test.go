//go:build integration

package management

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kar1hsu/go-seed/pkg/storage"
	"github.com/kar1hsu/go-seed/services/system/internal/application/jobs"
	"github.com/kar1hsu/go-seed/services/system/internal/model"
	"github.com/kar1hsu/go-seed/services/system/internal/repository"
	"github.com/kar1hsu/go-seed/services/system/internal/task"
)

func TestConfirmedDeliveryTimeoutAndLateConfirm(t *testing.T) {
	f := setup(t)
	_, worker := fileJobs(t, f)
	store := repository.NewFilesTasks(f.db)
	j := newTask(ctx, 0, task.Cleanup, "delayed", 0)
	require(t, store.CreateTask(ctx, j))
	var publishes atomic.Int32
	publish := func(context.Context, string, task.Payload) error { publishes.Add(1); return nil }
	require(t, worker.Dispatch(ctx, publish))
	var o model.TaskOutbox
	require(t, f.db.First(&o, j.ID).Error)
	if o.DeliveredAt == nil || o.AvailableAt.Sub(*o.DeliveredAt) != 10*time.Minute {
		t.Fatal("missing confirm timeout", o)
	}
	// An old 30s lease expiring must not requeue a confirmed backlog item.
	require(t, f.db.Exec("UPDATE task_outbox SET available_at=UTC_TIMESTAMP(6)-INTERVAL 1 SECOND,delivered_at=UTC_TIMESTAMP(6)-INTERVAL 31 SECOND").Error)
	require(t, worker.Dispatch(ctx, publish))
	if publishes.Load() != 1 {
		t.Fatal("confirmed backlog republished")
	}
	// Once genuinely overdue, concurrent dispatchers can publish only once.
	require(t, f.db.Exec("UPDATE task_outbox SET delivered_at=UTC_TIMESTAMP(6)-INTERVAL 11 MINUTE").Error)
	done := make(chan error, 4)
	for range cap(done) {
		go func() { done <- worker.Dispatch(ctx, publish) }()
	}
	for range cap(done) {
		require(t, <-done)
	}
	if publishes.Load() != 2 {
		t.Fatal("lost or duplicated compensation", publishes.Load())
	}
	require(t, f.db.Exec("UPDATE task_outbox SET delivered_at=NULL,available_at=UTC_TIMESTAMP(6)-INTERVAL 1 SECOND").Error)
	// Fast consumption can commit a business failure before publisher confirm.
	require(t, worker.Dispatch(ctx, func(c context.Context, _ string, p task.Payload) error {
		bad := jobs.New(store, repository.NewRBAC(f.db), f.a.authorizer, unavailableSpool{})
		return bad.Process(c, p)
	}))
	var retry model.TaskOutbox
	require(t, f.db.First(&retry, j.ID).Error)
	current, err := store.Task(ctx, j.ID, false)
	require(t, err)
	if retry.DeliveredAt != nil || !retry.AvailableAt.Equal(current.NextRunAt) || current.Status != "pending" || current.Attempts != 1 {
		t.Fatal("late confirm delayed retry", retry, current)
	}
}

type unavailableSpool struct{ storage.Store }

func (unavailableSpool) CleanupTemporary(context.Context, time.Time) error {
	return errors.New("storage busy")
}

type blockingDelete struct {
	storage.Store
	calls            atomic.Int32
	started, release chan struct{}
}

func (s *blockingDelete) Delete(c context.Context, key string) error {
	if s.calls.Add(1) == 1 {
		close(s.started)
		select {
		case <-s.release:
		case <-c.Done():
			return c.Err()
		}
	}
	return s.Store.Delete(c, key)
}

func TestConcurrentDeletionAndLeaseFencing(t *testing.T) {
	f := setup(t)
	objects, _ := fileJobs(t, f)
	store := repository.NewFilesTasks(f.db)
	for _, expire := range []bool{false, true} {
		file, err := f.a.CreateFile(ctx, f.root, "concurrent.txt", "text/plain", 5)
		require(t, err)
		require(t, objects.Put(ctx, file.ObjectKey, strings.NewReader("hello"), 5))
		_, err = f.a.CompleteFileUpload(ctx, f.root, file.ID)
		require(t, err)
		require(t, f.a.DeleteFile(ctx, f.root, file.ID))
		var job model.Task
		require(t, f.db.Where("file_id=?", file.ID).First(&job).Error)
		st := &blockingDelete{Store: objects, started: make(chan struct{}), release: make(chan struct{})}
		worker := func() *jobs.Service { return jobs.New(store, repository.NewRBAC(f.db), f.a.authorizer, st) }
		first, second := worker(), worker()
		payload := task.Payload{ID: job.ID, Generation: 1}
		finished := make(chan error, 1)
		go func() { finished <- first.Process(ctx, payload) }()
		select {
		case <-st.started:
		case <-time.After(5 * time.Second):
			t.Fatal("missing deletion")
		}
		running, err := store.Task(ctx, job.ID, false)
		require(t, err)
		require(t, f.db.Exec("UPDATE task_outbox SET available_at=UTC_TIMESTAMP(6)-INTERVAL 1 SECOND WHERE task_id=?", job.ID).Error)
		require(t, second.Dispatch(ctx, func(context.Context, string, task.Payload) error { return errors.New("live lease republished") }))
		require(t, second.Process(ctx, payload))
		cleanup := newTask(ctx, 0, task.Cleanup, fmt.Sprintf("overlap-%t", expire), 0)
		require(t, store.CreateTask(ctx, cleanup))
		require(t, second.Process(ctx, task.Payload{ID: cleanup.ID, Generation: 1}))
		if expire {
			require(t, f.db.Exec("UPDATE tasks SET lease_until=UTC_TIMESTAMP(6)-INTERVAL 1 SECOND WHERE id=?", job.ID).Error)
			ok, err := store.RenewExecution(ctx, running)
			require(t, err)
			if ok {
				t.Fatal("expired owner resurrected")
			}
			require(t, second.Process(ctx, payload))
		}
		close(st.release)
		require(t, <-finished)
		current, err := store.Task(ctx, job.ID, false)
		require(t, err)
		if st.calls.Load() != 1 {
			t.Fatal("duplicate deletion", st.calls.Load())
		}
		if !expire {
			if current.Status != "succeeded" || current.Attempts != 1 {
				t.Fatal(current)
			}
			continue
		}
		if current.Status != "pending" || current.Attempts != 2 {
			t.Fatal("old worker overwrote new owner", current)
		}
		// A hard crash leaves no release. After expiry the new owner can safely
		// repeat an idempotent delete, including when the object is already gone.
		require(t, f.db.Exec("UPDATE files SET delete_until=UTC_TIMESTAMP(6)-INTERVAL 1 SECOND WHERE id=?", file.ID).Error)
		require(t, f.db.Exec("UPDATE tasks SET next_run_at=UTC_TIMESTAMP(6)-INTERVAL 1 SECOND WHERE id=?", job.ID).Error)
		require(t, second.Process(ctx, payload))
		current, err = store.Task(ctx, job.ID, false)
		require(t, err)
		if current.Status != "succeeded" || current.Attempts != 3 {
			t.Fatal(current)
		}
	}
}

func TestScheduleErrorBackoffDoesNotStarveOtherPlans(t *testing.T) {
	f := setup(t)
	r := repository.NewSchedules(f.db)
	now, err := r.Now(ctx)
	require(t, err)
	past := now.Truncate(time.Hour).Add(-2 * time.Hour)
	var broken []model.Schedule
	for i := range 100 {
		broken = append(broken, model.Schedule{Name: fmt.Sprintf("future-%d", i), Kind: "system.unavailable.v2", Cron: "0 * * * *", Enabled: true, NextRunAt: &past, Misfire: "once", Revision: 1})
	}
	broken[0].Kind = task.Cleanup
	broken[0].Cron = "invalid"
	require(t, f.db.Create(&broken).Error)
	batch, err := r.Due(ctx)
	require(t, err)
	if len(batch) != 100 {
		t.Fatal(len(batch))
	}
	for _, row := range batch {
		if jobs.FireDue(ctx, r, row, time.UTC) == nil {
			t.Fatal("invalid plan accepted")
		}
	}
	second, err := r.Due(ctx)
	require(t, err)
	if len(second) != 1 {
		t.Fatal("healthy plan starved", len(second))
	}
	require(t, jobs.FireDue(ctx, r, second[0], time.UTC))
	var count int64
	require(t, f.db.Model(&model.Task{}).Count(&count).Error)
	if count != 1 {
		t.Fatal("healthy plan did not run")
	}
	row, err := r.Lock(ctx, batch[0].ID)
	require(t, err)
	if row.LastError == "" || row.RetryAfter == nil || !row.RetryAfter.After(now) || !row.NextRunAt.Equal(past) {
		t.Fatal("missing retry state", row)
	}
	require(t, f.a.UpdateSchedule(ctx, f.root, row.ID, "1", ScheduleInput{Name: row.Name, Cron: "15 * * * *", Enabled: true, Misfire: "once"}))
	require(t, r.Defer(ctx, batch[0], "stale"))
	row, err = r.Lock(ctx, row.ID)
	require(t, err)
	if row.LastError != "" || row.RetryAfter != nil {
		t.Fatal("edit still blocked by stale replica")
	}
	// Support can return after a rolling deployment. Scan the original slot.
	id := batch[1].ID
	require(t, f.db.Exec("UPDATE schedules SET kind=?,retry_after=UTC_TIMESTAMP(6)-INTERVAL 1 SECOND WHERE id=?", task.Cleanup, id).Error)
	rows, err := r.Due(ctx)
	require(t, err)
	if len(rows) != 1 || rows[0].ID != id {
		t.Fatal("backoff did not expire", len(rows))
	}
	require(t, jobs.FireDue(ctx, r, rows[0], time.UTC))
	row, err = r.Lock(ctx, id)
	require(t, err)
	if row.LastTaskID == 0 || row.RetryAfter != nil || row.LastError != "" {
		t.Fatal("failed schedule did not recover")
	}
}

type blockingSpool struct {
	storage.Store
	started, release chan struct{}
}

func (s *blockingSpool) CleanupTemporary(c context.Context, _ time.Time) error {
	close(s.started)
	select {
	case <-c.Done():
		return c.Err()
	case <-s.release:
		return nil
	}
}

func TestExecutionHeartbeat(t *testing.T) {
	f := setup(t)
	store := repository.NewFilesTasks(f.db)
	spool := &blockingSpool{started: make(chan struct{}), release: make(chan struct{})}
	worker := jobs.New(store, repository.NewRBAC(f.db), f.a.authorizer, spool)
	job := newTask(ctx, 0, task.Cleanup, "heartbeat", 0)
	require(t, store.CreateTask(ctx, job))
	done := make(chan error, 1)
	run, cancel := context.WithCancel(ctx)
	defer cancel()
	go func() { done <- worker.Process(run, task.Payload{ID: job.ID, Generation: 1}) }()
	select {
	case <-spool.started:
	case err := <-done:
		t.Fatal("task ended before heartbeat", err)
	case <-time.After(5 * time.Second):
		t.Fatal("task did not start")
	}
	initial, err := store.Task(ctx, job.ID, false)
	require(t, err)
	if initial.LeaseUntil == nil {
		t.Fatal("no initial lease")
	}
	deadline := time.Now().Add(30 * time.Second)
	for {
		time.Sleep(250 * time.Millisecond)
		current, err := store.Task(ctx, job.ID, false)
		require(t, err)
		if current.LeaseUntil != nil && current.LeaseUntil.After(*initial.LeaseUntil) {
			break
		}
		if time.Now().After(deadline) || current.Status != "running" {
			t.Fatal("heartbeat did not renew", current)
		}
	}
	require(t, f.db.Exec("UPDATE task_outbox SET available_at=UTC_TIMESTAMP(6)-INTERVAL 1 SECOND WHERE task_id=?", job.ID).Error)
	require(t, worker.Dispatch(ctx, func(context.Context, string, task.Payload) error { return errors.New("republished a renewed task") }))
	close(spool.release)
	require(t, <-done)
	current, err := store.Task(ctx, job.ID, false)
	require(t, err)
	ok, err := store.RenewExecution(ctx, initial)
	require(t, err)
	if ok || current.Status != "succeeded" || current.Attempts != 1 || current.LeaseUntil != nil {
		t.Fatal("unexpected terminal state", current)
	}
}
