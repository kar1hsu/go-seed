-- +goose NO TRANSACTION
-- +goose Up
CREATE TABLE schedules (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
    name VARCHAR(64) NOT NULL,
    kind VARCHAR(64) CHARACTER SET ascii NOT NULL,
    cron VARCHAR(128) CHARACTER SET ascii NOT NULL,
    misfire VARCHAR(8) CHARACTER SET ascii NOT NULL,
    enabled BOOLEAN NOT NULL,
    builtin BOOLEAN NOT NULL DEFAULT FALSE,
    next_run_at DATETIME(6) NULL,
    last_task_id BIGINT UNSIGNED NOT NULL DEFAULT 0,
    revision BIGINT UNSIGNED NOT NULL DEFAULT 1,
    UNIQUE KEY uk_schedule_name (name),
    KEY idx_schedule_due (enabled, next_run_at, id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
INSERT INTO schedules (name, kind, cron, misfire, enabled, builtin, next_run_at)
VALUES ('定时清理', 'system.upload_cleanup.v1', '0 * * * *', 'once', TRUE, TRUE,
        DATE_FORMAT(UTC_TIMESTAMP(), '%Y-%m-%d %H:00:00'));
-- Keep the execution snapshot even if an administrator later changes or deletes the plan.
ALTER TABLE tasks
    ADD schedule_name VARCHAR(64) NOT NULL DEFAULT '',
    ADD scheduled_at DATETIME(6) NULL,
    ADD trigger_source VARCHAR(12) CHARACTER SET ascii NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE tasks DROP COLUMN schedule_name, DROP COLUMN scheduled_at, DROP COLUMN trigger_source;
DROP TABLE schedules;
