-- +goose Up
-- +goose NO TRANSACTION
ALTER TABLE settings
    ADD COLUMN dictionary_code VARCHAR(64) CHARACTER SET ascii COLLATE ascii_bin NULL AFTER value,
    ADD INDEX idx_settings_dictionary (dictionary_code),
    ADD CONSTRAINT fk_settings_dictionary FOREIGN KEY (dictionary_code) REFERENCES dictionaries(code) ON DELETE RESTRICT;

-- +goose Down
-- Converting dictionary values to plain text keeps the stored values readable by older versions.
UPDATE settings SET type = 'text' WHERE type = 'dictionary';
ALTER TABLE settings DROP FOREIGN KEY fk_settings_dictionary, DROP INDEX idx_settings_dictionary, DROP COLUMN dictionary_code;
