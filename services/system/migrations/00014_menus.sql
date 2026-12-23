-- +goose NO TRANSACTION
-- +goose Up
-- DDL commits independently in MySQL. Seed rows and grants in subsequent transactions.
ALTER TABLE audit_logs MODIFY target_key VARCHAR(96) NOT NULL;

CREATE TABLE IF NOT EXISTS menus (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    parent_id BIGINT UNSIGNED NOT NULL DEFAULT 0,
    kind VARCHAR(16) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    title VARCHAR(64) NOT NULL,
    path VARCHAR(192) CHARACTER SET ascii COLLATE ascii_general_ci NOT NULL DEFAULT '',
    component VARCHAR(192) CHARACTER SET ascii COLLATE ascii_bin NOT NULL DEFAULT '',
    permission VARCHAR(96) CHARACTER SET ascii COLLATE ascii_bin NOT NULL DEFAULT '',
    icon VARCHAR(48) CHARACTER SET ascii COLLATE ascii_bin NOT NULL DEFAULT '',
    sort INT UNSIGNED NOT NULL DEFAULT 0,
    hidden BOOLEAN NOT NULL DEFAULT FALSE,
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    built_in BOOLEAN NOT NULL DEFAULT FALSE,
    created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6),
    PRIMARY KEY (id),
    CONSTRAINT chk_menu_kind CHECK (kind IN ('directory','menu','button')),
    UNIQUE KEY uk_menus_path ((NULLIF(path, ''))),
    UNIQUE KEY uk_menus_permission ((NULLIF(permission, ''))),
    KEY idx_menu_parent (parent_id, sort, id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS role_menus (
    role_id BIGINT UNSIGNED NOT NULL,
    menu_id BIGINT UNSIGNED NOT NULL,
    PRIMARY KEY (role_id, menu_id),
    CONSTRAINT fk_role_menu_role FOREIGN KEY (role_id) REFERENCES roles(id) ON DELETE CASCADE,
    CONSTRAINT fk_role_menu_node FOREIGN KEY (menu_id) REFERENCES menus(id) ON DELETE RESTRICT
) ENGINE=InnoDB;

-- The parent menu is an implicit dependency. Store additional dependencies by stable ID.
CREATE TABLE IF NOT EXISTS menu_dependencies (
    menu_id BIGINT UNSIGNED NOT NULL,
    required_id BIGINT UNSIGNED NOT NULL,
    PRIMARY KEY (menu_id, required_id),
    CONSTRAINT fk_dep_menu FOREIGN KEY (menu_id) REFERENCES menus(id) ON DELETE CASCADE,
    CONSTRAINT fk_dep_required FOREIGN KEY (required_id) REFERENCES menus(id) ON DELETE RESTRICT
) ENGINE=InnoDB;

CREATE TABLE IF NOT EXISTS menu_states (
    id TINYINT UNSIGNED PRIMARY KEY,
    revision BIGINT UNSIGNED NOT NULL
) ENGINE=InnoDB;
