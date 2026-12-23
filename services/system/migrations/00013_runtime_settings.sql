-- +goose Up
-- Insert all reserved keys in a single transaction. Never overwrite business settings.
INSERT INTO settings (code, name, description, type, value, enabled, created_at, updated_at)
VALUES
    ('audit_retention_days', '操作日志保留天数', '0 表示永久保留，清理任务按当前天数删除过期操作日志。', 'integer', '0', TRUE, UTC_TIMESTAMP(6), UTC_TIMESTAMP(6)),
    ('member_login_per_minute', '会员登录限额', '每个 IP 每分钟允许的登录请求次数。', 'integer', '120', TRUE, UTC_TIMESTAMP(6), UTC_TIMESTAMP(6)),
    ('member_register_per_minute', '会员注册限额', '每个 IP 每分钟允许的注册请求次数。', 'integer', '10', TRUE, UTC_TIMESTAMP(6), UTC_TIMESTAMP(6));

-- +goose Down
DELETE FROM settings WHERE code IN ('audit_retention_days', 'member_login_per_minute', 'member_register_per_minute');
