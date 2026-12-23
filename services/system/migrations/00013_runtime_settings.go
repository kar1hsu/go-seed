package migrations

import (
	"context"
	"database/sql"
	"fmt"
	"os"

	"github.com/kar1hsu/go-seed/services/system/internal/model"
	"github.com/pressly/goose/v3"
)

// Only the versioned migration can consume legacy overrides. A successful
// transaction records version 13 alongside all three settings, exactly once.
func runtimeSettingsMigration() *goose.Migration {
	return goose.NewGoMigration(13, &goose.GoFunc{RunTx: seedRuntimeSettings}, &goose.GoFunc{RunTx: func(ctx context.Context, tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, "DELETE FROM settings WHERE code IN (?, ?, ?)", model.MemberRegisterRate, model.MemberLoginRate, model.AuditRetention)
		return err
	}})
}

func seedRuntimeSettings(ctx context.Context, tx *sql.Tx) error {
	for _, s := range []struct{ code, name, description, legacy, value string }{
		{model.AuditRetention, "操作日志保留天数", "0 表示永久保留，清理任务按当前天数删除过期操作日志。", "AUDIT_RETENTION_DAYS", "0"},
		{model.MemberLoginRate, "会员登录限额", "每个 IP 每分钟允许的登录请求次数。", "MEMBER_LOGIN_RATE", "120"},
		{model.MemberRegisterRate, "会员注册限额", "每个 IP 每分钟允许的注册请求次数。", "MEMBER_REGISTER_RATE", "10"},
	} {
		if value := os.Getenv(s.legacy); value != "" {
			s.value = value
		}
		rule, ok := model.RuntimeRule(s.code)
		if _, err := rule.Parse(s.value); !ok || err != nil {
			return fmt.Errorf("invalid %s for %s (expected %d..%d)", s.legacy, s.code, rule.Min, rule.Max)
		}
		// Never silently repurpose an unrelated business setting with the same code.
		_, err := tx.ExecContext(ctx, `INSERT INTO settings
			(code, name, description, type, value, enabled, created_at, updated_at)
			VALUES (?, ?, ?, 'integer', ?, TRUE, UTC_TIMESTAMP(6), UTC_TIMESTAMP(6))`,
			s.code, s.name, s.description, s.value)
		if err != nil {
			return fmt.Errorf("seed reserved setting %s: %w", s.code, err)
		}
	}
	return nil
}
