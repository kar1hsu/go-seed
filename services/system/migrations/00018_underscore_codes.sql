-- +goose Up
-- Keep IDs, values, revisions and the existing foreign key. A duplicate target
-- code must fail the entire transaction, including any detached references.
UPDATE settings SET code = REPLACE(code, '.', '_') WHERE code LIKE '%.%';

DROP TEMPORARY TABLE IF EXISTS migration_18_dictionary_links;
CREATE TEMPORARY TABLE migration_18_dictionary_links (
    id BIGINT UNSIGNED NOT NULL PRIMARY KEY,
    new_code VARCHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL
) ENGINE=InnoDB;
INSERT INTO migration_18_dictionary_links (id, new_code)
SELECT id, REPLACE(dictionary_code, '.', '_')
FROM settings WHERE dictionary_code LIKE '%.%' FOR UPDATE;

UPDATE settings s JOIN migration_18_dictionary_links l ON l.id = s.id
SET s.dictionary_code = NULL;
UPDATE dictionaries SET code = REPLACE(code, '.', '_') WHERE code LIKE '%.%';
UPDATE settings s JOIN migration_18_dictionary_links l ON l.id = s.id
SET s.dictionary_code = l.new_code;
DROP TEMPORARY TABLE migration_18_dictionary_links;
