//go:build integration

package management

import (
	"errors"
	"testing"
	"time"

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

func TestRuntimeSettingsMigrationOnce(t *testing.T) {
	t.Setenv("MEMBER_LOGIN_RATE", "57")
	t.Setenv("MEMBER_REGISTER_RATE", "6")
	t.Setenv("AUDIT_RETENTION_DAYS", "90")
	f := setup(t)
	for key, expected := range map[string]string{model.MemberLoginRate: "120", model.MemberRegisterRate: "10", model.AuditRetention: "0"} {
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
	if login != 13 || register != 10 {
		t.Fatalf("reapplying migrations overwrote runtime settings: %d/%d", login, register)
	}
}

func TestUnderscoreCodeUpgrade(t *testing.T) {
	f := setup(t)
	db, err := f.db.DB()
	require(t, err)
	exec := func(query string, args ...any) {
		t.Helper()
		require(t, f.db.Exec(query, args...).Error)
	}
	// Recreate version 17 in this test's private schema, with a referenced
	// dictionary, a business key and a customized built-in setting.
	exec("DELETE FROM goose_db_version WHERE version_id = 18")
	exec("UPDATE settings SET code='member.login_per_minute', value='37' WHERE code=?", model.MemberLoginRate)
	exec("INSERT INTO dictionaries(code, name, created_at, updated_at) VALUES ('order.status', '订单状态', NOW(), NOW()), ('order_status', '冲突', NOW(), NOW())")
	exec("INSERT INTO dictionary_items(dictionary_id, value, label, sort, enabled) SELECT id, 'ok.v1', '已确认', 0, TRUE FROM dictionaries WHERE code='order.status'")
	exec("INSERT INTO settings(code, name, type, value, dictionary_code, created_at, updated_at) VALUES ('order.default_status', '默认状态', 'dictionary', 'ok.v1', 'order.status', NOW(), NOW())")
	var before model.Setting
	require(t, f.db.First(&before, "code = ?", "order.default_status").Error)
	var dict model.Dictionary
	require(t, f.db.First(&dict, "code = ?", "order.status").Error)
	if err := migrations.Up(ctx, db); err == nil {
		t.Fatal("dictionary collision should roll back the whole migration")
	}
	var current model.Setting
	require(t, f.db.First(&current, before.ID).Error)
	if current.Code != before.Code || current.DictionaryCode == nil || *current.DictionaryCode != "order.status" {
		t.Fatal("failed upgrade changed a key or its dictionary reference")
	}
	exec("DELETE FROM dictionaries WHERE code='order_status'")
	exec("INSERT INTO settings(code, name, type, value, created_at, updated_at) VALUES ('order_default_status', '冲突', 'text', 'keep', NOW(), NOW())")
	if err := migrations.Up(ctx, db); err == nil {
		t.Fatal("setting collision should stop the migration")
	}
	exec("DELETE FROM settings WHERE code='order_default_status' AND value='keep'")
	require(t, migrations.Up(ctx, db))
	require(t, migrations.Up(ctx, db))
	require(t, f.db.First(&current, before.ID).Error)
	if current.Code != "order_default_status" || current.DictionaryCode == nil || *current.DictionaryCode != "order_status" || current.Value != "ok.v1" || !current.UpdatedAt.Equal(before.UpdatedAt) {
		t.Fatal("upgrade did not preserve the original setting and its binding")
	}
	detail, err := f.a.GetDictionary(ctx, f.root, dict.ID)
	require(t, err)
	if detail.Record.Code != "order_status" || len(detail.Items) != 1 || detail.Items[0].Value != current.Value {
		t.Fatal("dictionary ID or item changed")
	}
	login, _, err := f.b.MemberRateLimits(ctx)
	require(t, err)
	if login != 37 {
		t.Fatal("upgrade overwrote a customized rate")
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
