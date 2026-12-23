-- +goose NO TRANSACTION
-- +goose Up
-- Version 16 verifies every previous grant before committing. Stop old writers before upgrading.
DROP TABLE IF EXISTS role_permissions;
DROP TABLE IF EXISTS permissions;
DROP TABLE IF EXISTS menu_layouts;
