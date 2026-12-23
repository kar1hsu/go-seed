-- +goose NO TRANSACTION
-- +goose Up
ALTER TABLE files
    ADD delete_owner VARCHAR(64) CHARACTER SET ascii NOT NULL DEFAULT '',
    ADD delete_until DATETIME(6) NULL,
    ADD deferred_by BIGINT UNSIGNED NOT NULL DEFAULT 0,
    ADD INDEX idx_files_deferred (deferred_by, status);
ALTER TABLE schedules
    ADD retry_after DATETIME(6) NULL,
    ADD last_error VARCHAR(128) NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE schedules DROP COLUMN retry_after, DROP COLUMN last_error;
ALTER TABLE files DROP INDEX idx_files_deferred, DROP COLUMN delete_owner, DROP COLUMN delete_until, DROP COLUMN deferred_by;
