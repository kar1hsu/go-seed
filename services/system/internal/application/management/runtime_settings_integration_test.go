//go:build integration

package management

import (
	"errors"
	"testing"
	"time"

	"github.com/kar1hsu/go-seed/pkg/dbx"
	"github.com/kar1hsu/go-seed/services/system/internal/model"
	"github.com/kar1hsu/go-seed/services/system/internal/repository"
	"github.com/kar1hsu/go-seed/services/system/migrations"
	"github.com/kar1hsu/go-seed/services/system/resources"
	"google.golang.org/grpc/codes"
	"gorm.io/gorm"
)

func runtimeSetting(t *testing.T, f *fixture, key string) model.Setting {
	t.Helper()
	rows, total, err := f.a.ListSettings(ctx, f.root, Query{Page: 1, PageSize: 10, Keyword: key, Enabled: "enabled"})
	require(t, err)
	if total != 1 || len(rows) != 1 || rows[0].Code != key || rows[0].Type != "integer" {
		t.Fatalf("missing built-in setting %q", key)
	}
	return rows[0]
}

func runtimeInput(item model.Setting, value string) SettingInput {
	return SettingInput{Name: item.Name, Description: item.Description, Enabled: true, Value: value}
}

func setRuntimeValue(t *testing.T, f *fixture, key, value string) {
	t.Helper()
	item := runtimeSetting(t, f, key)
	require(t, f.a.UpdateSetting(ctx, f.root, item.ID, runtimeInput(item, value), Revision(item.UpdatedAt)))
}

func TestRuntimeSettingsMigrationRollbackAndRetry(t *testing.T) {
	db, err := dbx.OpenMigrationMySQL(newManagementDatabase(t))
	require(t, err)
	pool, err := db.DB()
	require(t, err)
	defer pool.Close()
	check := func(want int64) {
		t.Helper()
		var count int64
		require(t, db.Model(&model.Setting{}).Where("code IN ?", []string{
			model.AuditRetention, model.MemberLoginRate, model.MemberRegisterRate,
		}).Count(&count).Error)
		if count != want {
			t.Fatalf("found %d reserved settings, want %d", count, want)
		}
	}
	// Failing on the last of the three inserts must roll back the first two.
	t.Setenv("AUDIT_RETENTION_DAYS", "30")
	t.Setenv("MEMBER_LOGIN_RATE", "70")
	t.Setenv("MEMBER_REGISTER_RATE", "0")
	if err := migrations.Up(ctx, pool); err == nil {
		t.Fatal("invalid legacy value accepted")
	}
	check(0)
	t.Setenv("MEMBER_REGISTER_RATE", "9")
	existing := model.Setting{Code: model.MemberRegisterRate, Name: "Business", Type: "text", Value: "keep", Enabled: true}
	require(t, db.Create(&existing).Error)
	if err := migrations.Up(ctx, pool); err == nil {
		t.Fatal("reserved key conflict accepted")
	}
	check(1)
	var kept model.Setting
	require(t, db.First(&kept, existing.ID).Error)
	if kept.Type != existing.Type || kept.Value != existing.Value || kept.Code != existing.Code {
		t.Fatal("existing business setting was overwritten")
	}
	require(t, db.Model(&existing).Update("code", "business.keep").Error)
	require(t, migrations.Up(ctx, pool))
	check(3)
}

func TestRuntimeSettingsMigrationOnce(t *testing.T) {
	t.Setenv("MEMBER_LOGIN_RATE", "57")
	t.Setenv("MEMBER_REGISTER_RATE", "6")
	t.Setenv("AUDIT_RETENTION_DAYS", "90")
	f := setup(t)
	for key, expected := range map[string]string{model.MemberLoginRate: "57", model.MemberRegisterRate: "6", model.AuditRetention: "90"} {
		if got := runtimeSetting(t, f, key).Value; got != expected {
			t.Fatalf("%s: got %s, want %s", key, got, expected)
		}
	}
	setRuntimeValue(t, f, model.MemberLoginRate, "13")
	t.Setenv("MEMBER_LOGIN_RATE", "99999")
	db, err := f.db.DB()
	require(t, err)
	require(t, migrations.Up(ctx, db))
	login, register, err := f.b.MemberRateLimits(ctx)
	require(t, err)
	if login != 13 || register != 6 {
		t.Fatalf("reapplying migrations overwrote runtime settings: %d/%d", login, register)
	}
}

func TestRuntimeSettingsProtectionAndLiveRead(t *testing.T) {
	f := setup(t)
	id, editor := f.user(t, "runtime_editor")
	base := f.role(t, "runtime_base", resources.SettingRead, resources.SettingUpdate)
	f.assign(t, id, base)
	for _, key := range []string{model.MemberLoginRate, model.MemberRegisterRate, model.AuditRetention} {
		item := runtimeSetting(t, f, key)
		input := runtimeInput(item, "5")
		rev := Revision(item.UpdatedAt)
		_, err := f.a.CreateSetting(ctx, f.root, key, "integer", input)
		code(t, err, codes.InvalidArgument)
		code(t, f.b.UpdateSetting(ctx, editor, item.ID, input, rev), codes.PermissionDenied)
		code(t, f.a.DeleteSetting(ctx, f.root, item.ID, rev), codes.FailedPrecondition)
		for _, value := range []string{"-1", "10001", "01", "3.5", ""} {
			code(t, f.a.UpdateSetting(ctx, f.root, item.ID, runtimeInput(item, value), rev), codes.InvalidArgument)
		}
		bad := "0"
		if key == model.AuditRetention {
			bad = "3651"
		}
		code(t, f.a.UpdateSetting(ctx, f.root, item.ID, runtimeInput(item, bad), rev), codes.InvalidArgument)
		input.Enabled = false
		code(t, f.a.UpdateSetting(ctx, f.root, item.ID, input, rev), codes.FailedPrecondition)
		input.Enabled, input.Name = true, "renamed"
		code(t, f.a.UpdateSetting(ctx, f.root, item.ID, input, rev), codes.FailedPrecondition)
	}
	rates := f.role(t, "rates", resources.SettingRead, resources.SettingUpdate, resources.SettingMemberRate)
	f.assign(t, id, rates)
	audit := runtimeSetting(t, f, model.AuditRetention)
	code(t, f.b.UpdateSetting(ctx, editor, audit.ID, runtimeInput(audit, "30"), Revision(audit.UpdatedAt)), codes.PermissionDenied)
	login := runtimeSetting(t, f, model.MemberLoginRate)
	require(t, f.a.UpdateSetting(ctx, editor, login.ID, runtimeInput(login, "1"), Revision(login.UpdatedAt)))
	code(t, f.b.UpdateSetting(ctx, editor, login.ID, runtimeInput(login, "7"), Revision(login.UpdatedAt)), codes.Aborted)
	setRuntimeValue(t, f, model.MemberRegisterRate, "10000")
	l, r, err := f.b.MemberRateLimits(ctx)
	require(t, err)
	if l != 1 || r != 10000 {
		t.Fatalf("another replica read stale rates %d/%d", l, r)
	}
	var logs int64
	require(t, f.db.Model(&model.AuditLog{}).Where("actor_id = ? AND action = ? AND target_key = ?", id, resources.SettingUpdate, login.Code).Count(&logs).Error)
	if logs != 1 {
		t.Fatalf("unexpected rate change audit count %d", logs)
	}
	f.assign(t, id, base)
	item := runtimeSetting(t, f, login.Code)
	code(t, f.a.UpdateSetting(ctx, editor, item.ID, runtimeInput(item, "3"), Revision(item.UpdatedAt)), codes.PermissionDenied)
}

func TestRuntimeSettingsFailClosed(t *testing.T) {
	f := setup(t)
	setRuntimeValue(t, f, model.MemberLoginRate, "8")
	callback := "test:runtime_audit_failure"
	require(t, f.db.Callback().Create().Before("gorm:create").Register(callback, func(tx *gorm.DB) {
		if tx.Statement.Table == "audit_logs" {
			tx.AddError(errors.New("injected audit failure"))
		}
	}))
	t.Cleanup(func() { f.db.Callback().Create().Remove(callback) })
	item := runtimeSetting(t, f, model.MemberLoginRate)
	code(t, f.a.UpdateSetting(ctx, f.root, item.ID, runtimeInput(item, "2"), Revision(item.UpdatedAt)), codes.Unavailable)
	login, _, err := f.b.MemberRateLimits(ctx)
	require(t, err)
	if login != 8 {
		t.Fatal("failed audit changed live limit")
	}
	require(t, f.db.Model(&item).Update("enabled", false).Error)
	_, _, err = f.a.MemberRateLimits(ctx)
	code(t, err, codes.Unavailable)
	code(t, f.a.DeleteSetting(ctx, f.root, item.ID, Revision(item.UpdatedAt)), codes.FailedPrecondition)
	require(t, f.db.Delete(&item).Error)
	_, _, err = f.a.MemberRateLimits(ctx)
	code(t, err, codes.Unavailable)
}

func TestPruneInvalidPolicyAndBatchBound(t *testing.T) {
	f := setup(t)
	now := time.Now().UTC().Truncate(time.Microsecond)
	old := make([]model.AuditLog, 1001)
	for i := range old {
		old[i] = model.AuditLog{Action: "test", TargetType: "test", ChangesJSON: "[]", CreatedAt: now.AddDate(0, 0, -8)}
	}
	require(t, f.db.CreateInBatches(old, 200).Error)
	boundary := model.AuditLog{Action: "test", TargetType: "test", ChangesJSON: "[]", CreatedAt: now.AddDate(0, 0, -7)}
	require(t, f.db.Create(&boundary).Error)
	audit := repository.NewRBAC(f.db).Audit()
	check := func(expected int64) {
		t.Helper()
		var count int64
		require(t, f.db.Model(&model.AuditLog{}).Where("action = ?", "test").Count(&count).Error)
		if count != expected {
			t.Fatalf("retained %d logs, want %d", count, expected)
		}
	}
	setRuntimeValue(t, f, model.AuditRetention, "7")
	check(1002)
	require(t, audit.Prune(ctx, now))
	check(2)
	setRuntimeValue(t, f, model.AuditRetention, "0")
	require(t, audit.Prune(ctx, now))
	check(2)
	for _, value := range []string{"", "bad", "-1", "3651"} {
		require(t, f.db.Model(&model.Setting{}).Where("code = ?", model.AuditRetention).Update("value", value).Error)
		if audit.Prune(ctx, now) == nil {
			t.Fatal("invalid policy accepted")
		}
		check(2)
	}
	require(t, f.db.Where("code = ?", model.AuditRetention).Delete(&model.Setting{}).Error)
	if audit.Prune(ctx, now) == nil {
		t.Fatal("missing policy accepted")
	}
	check(2)
}
