//go:build integration

package management

import (
	"errors"
	"strconv"
	"testing"
	"time"

	"github.com/kar1hsu/go-seed/services/system/internal/application/jobs"
	"github.com/kar1hsu/go-seed/services/system/internal/model"
	"github.com/kar1hsu/go-seed/services/system/internal/repository"
	"github.com/kar1hsu/go-seed/services/system/internal/task"
	"github.com/kar1hsu/go-seed/services/system/resources"
	"google.golang.org/grpc/codes"
	"gorm.io/gorm"
)

func TestScheduleManagement(t *testing.T) {
	f := setup(t)
	id, reader := f.user(t, "schedule_reader")
	q := Query{Page: 1, PageSize: 20, Enabled: "all"}
	_, _, err := f.a.ListSchedules(ctx, reader, q)
	code(t, err, codes.PermissionDenied)
	f.assign(t, id, f.role(t, "schedule_read", resources.ScheduleRead))
	rows, total, err := f.b.ListSchedules(ctx, reader, q)
	require(t, err)
	if total != 1 || !rows[0].Builtin || !rows[0].Enabled || rows[0].NextRunAt == nil {
		t.Fatal(rows)
	}
	builtin := rows[0]
	input := ScheduleInput{Name: "夜间清理", Cron: "5 2 * * *", Misfire: "skip", Enabled: true}
	const key = "6fd751c2-44ab-4c6d-8d04-80b2e4e0dc99"
	code(t, f.a.CreateSchedule(ctx, reader, task.Cleanup, input), codes.PermissionDenied)
	code(t, f.a.UpdateSchedule(ctx, reader, builtin.ID, "1", input), codes.PermissionDenied)
	code(t, f.a.DeleteSchedule(ctx, reader, builtin.ID, "1"), codes.PermissionDenied)
	_, err = f.a.RunSchedule(ctx, reader, builtin.ID, "1", key)
	code(t, err, codes.PermissionDenied)
	for _, kind := range []string{"unknown", task.Delete, task.Export} {
		code(t, f.a.CreateSchedule(ctx, f.root, kind, input), codes.InvalidArgument)
	}
	for _, field := range []string{"cron", "misfire", "name"} {
		bad := input
		switch field {
		case "cron":
			bad.Cron = "@hourly"
		case "misfire":
			bad.Misfire = "all"
		case "name":
			bad.Name = ""
		}
		code(t, f.a.CreateSchedule(ctx, f.root, task.Cleanup, bad), codes.InvalidArgument)
	}
	require(t, f.a.CreateSchedule(ctx, f.root, task.Cleanup, input))
	q.Keyword = "夜间"
	q.Enabled = "enabled"
	rows, total, err = f.b.ListSchedules(ctx, reader, q)
	require(t, err)
	if total != 1 || len(rows) != 1 || rows[0].NextRunAt == nil || rows[0].Builtin {
		t.Fatal(rows)
	}
	row := rows[0]
	code(t, f.b.DeleteSchedule(ctx, f.root, row.ID, "1"), codes.FailedPrecondition)
	_, err = f.a.RunSchedule(ctx, f.root, row.ID, "1", "bad")
	code(t, err, codes.InvalidArgument)
	job, err := f.a.RunSchedule(ctx, f.root, row.ID, "1", key)
	require(t, err)
	retry, err := f.b.RunSchedule(ctx, f.root, row.ID, "1", key)
	require(t, err)
	if job.ID != retry.ID || job.TriggerSource != "manual" || job.ScheduleName != input.Name || job.ScheduledAt != nil {
		t.Fatal(job, retry)
	}
	for _, keyword := range []string{"夜间", task.Cleanup, strconv.FormatUint(job.ID, 10)} {
		history, count, err := f.a.ListTasks(ctx, f.root, FileTaskQuery{Page: 1, PageSize: 20, Keyword: keyword})
		require(t, err)
		if count != 1 || len(history) != 1 || history[0].ID != job.ID {
			t.Fatalf("missing task for %q", keyword)
		}
	}
	rows, _, err = f.b.ListSchedules(ctx, reader, q)
	require(t, err)
	if rows[0].LastTaskID != job.ID || rows[0].LastStatus != "pending" || !row.NextRunAt.Equal(*rows[0].NextRunAt) {
		t.Fatal(rows)
	}
	input.Enabled = false
	require(t, f.b.UpdateSchedule(ctx, f.root, row.ID, "1", input))
	code(t, f.a.UpdateSchedule(ctx, f.root, row.ID, "1", input), codes.Aborted)
	_, err = f.a.RunSchedule(ctx, f.root, row.ID, "2", key)
	code(t, err, codes.FailedPrecondition)
	code(t, f.a.DeleteSchedule(ctx, f.root, row.ID, "1"), codes.Aborted)
	require(t, f.a.DeleteSchedule(ctx, f.root, row.ID, "2"))
	require(t, f.db.First(job, job.ID).Error)
	input.Name = builtin.Name
	require(t, f.a.UpdateSchedule(ctx, f.root, builtin.ID, "1", input))
	code(t, f.a.DeleteSchedule(ctx, f.root, builtin.ID, "2"), codes.FailedPrecondition)
	for action, want := range map[string]int64{resources.ScheduleCreate: 1, resources.ScheduleUpdate: 2, resources.ScheduleRun: 1, resources.ScheduleDelete: 1} {
		var count int64
		require(t, f.db.Model(&model.AuditLog{}).Where("action = ?", action).Count(&count).Error)
		if count != want {
			t.Fatalf("%s: got %d", action, count)
		}
	}
	require(t, f.db.Callback().Create().Before("gorm:create").Register("test:schedule-audit", func(tx *gorm.DB) {
		if tx.Statement.Table == "audit_logs" {
			tx.AddError(errors.New("audit unavailable"))
		}
	}))
	input.Name = "未保存的计划"
	code(t, f.a.CreateSchedule(ctx, f.root, task.Cleanup, input), codes.Unavailable)
	var count int64
	require(t, f.db.Model(&model.Schedule{}).Count(&count).Error)
	if count != 1 {
		t.Fatal("schedule escaped audit rollback")
	}
}

func TestScheduleRegistrationAcrossReplicas(t *testing.T) {
	f := setup(t)
	store := repository.NewSchedules(f.db)
	rows, err := store.Due(ctx)
	require(t, err)
	if len(rows) != 1 {
		t.Fatal(rows)
	}
	candidate := rows[0]
	now, err := store.Now(ctx)
	require(t, err)
	future := now.Add(2 * time.Hour)
	setSlot := func(slot time.Time) {
		require(t, f.db.Model(&model.Schedule{}).Where("id = ?", candidate.ID).Update("next_run_at", slot).Error)
		candidate.NextRunAt = &slot
	}
	input := ScheduleInput{Name: "test", Cron: "0 " + strconv.Itoa(future.Hour()) + " * * *", Misfire: "skip", Enabled: true}
	require(t, f.a.UpdateSchedule(ctx, f.root, candidate.ID, "1", input))
	// An obsolete scan cannot fire a changed schedule or an early candidate.
	require(t, jobs.FireDue(ctx, store, candidate, time.UTC))
	setSlot(future)
	require(t, jobs.FireDue(ctx, store, candidate, time.UTC))
	past := future.Truncate(time.Hour).Add(-48 * time.Hour)
	setSlot(past)
	require(t, jobs.FireDue(ctx, store, candidate, time.UTC))
	rows, err = store.Due(ctx)
	require(t, err)
	if len(rows) != 0 {
		t.Fatal("skip failed to advance")
	}
	var n int64
	require(t, f.db.Model(&model.Task{}).Count(&n).Error)
	if n != 0 {
		t.Fatal("obsolete or missed task executed")
	}
	setSlot(past)
	input.Misfire = "once"
	require(t, f.a.UpdateSchedule(ctx, f.root, candidate.ID, "2", input))
	// Simulate even a complete loss of the Redis lease while a replica is paused.
	result := make(chan error, 8)
	for range cap(result) {
		go func() { result <- jobs.FireDue(ctx, repository.NewSchedules(f.db), candidate, time.UTC) }()
	}
	for range cap(result) {
		require(t, <-result)
	}
	var job model.Task
	require(t, f.db.First(&job).Error)
	if job.ScheduledAt == nil || !job.ScheduledAt.Equal(past) || job.TriggerSource != "cron" {
		t.Fatal(job)
	}
	input.Enabled = false
	setSlot(past.Add(time.Hour))
	require(t, f.b.UpdateSchedule(ctx, f.root, candidate.ID, "3", input))
	require(t, jobs.FireDue(ctx, store, candidate, time.UTC))
	for _, table := range []string{"tasks", "task_outbox"} {
		require(t, f.db.Table(table).Count(&n).Error)
		if n != 1 {
			t.Fatalf("unexpected registrations %s: %d", table, n)
		}
	}
}
