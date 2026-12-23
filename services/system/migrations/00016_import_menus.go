package migrations

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"

	"github.com/pressly/goose/v3"
)

func menuMigration() *goose.Migration {
	return goose.NewGoMigration(16, &goose.GoFunc{RunTx: importMenus}, nil)
}

// Old IDs identify the default directories, while the URL identifies a shipped page.
// Keep this decoding local to the one-time migration.
type layoutGroup struct {
	ID, Title, Icon string
	Hidden          bool
	Pages           []struct {
		Title, Path, Icon string
		Hidden            bool
	}
}

func importLayout(ctx context.Context, tx *sql.Tx, groups []layoutGroup) error {
	if len(groups) == 0 {
		return nil
	}
	rows, err := tx.QueryContext(ctx, "SELECT id,title FROM menus WHERE kind='directory'")
	if err != nil {
		return err
	}
	defer rows.Close()
	byName := map[string]int64{}
	for rows.Next() {
		var id int64
		var title string
		if err = rows.Scan(&id, &title); err != nil {
			return err
		}
		byName["builtin-"+title] = id
	}
	if err = rows.Err(); err != nil {
		return err
	}
	seen := map[string]bool{}
	paths := map[string]bool{}
	// Leave new/unplaced pages available after the administrator's custom layout.
	if _, err = tx.ExecContext(ctx, "UPDATE menus SET sort=sort+10000 WHERE kind IN ('directory','menu')"); err != nil {
		return err
	}
	for i, group := range groups {
		if group.ID == "" || seen[group.ID] {
			return fmt.Errorf("invalid or duplicate menu group %q", group.ID)
		}
		seen[group.ID] = true
		id := byName[group.ID]
		if id != 0 {
			if _, err = tx.ExecContext(ctx, "UPDATE menus SET title=?,icon=?,hidden=?,sort=? WHERE id=?", group.Title, group.Icon, group.Hidden, (i+1)*10, id); err != nil {
				return err
			}
		} else {
			res, err := tx.ExecContext(ctx, "INSERT INTO menus (kind,title,icon,hidden,sort) VALUES ('directory',?,?,?,?)", group.Title, group.Icon, group.Hidden, (i+1)*10)
			if err != nil {
				return err
			}
			id, err = res.LastInsertId()
			if err != nil {
				return err
			}
		}
		for j, page := range group.Pages {
			if paths[page.Path] {
				return fmt.Errorf("duplicate existing page %q", page.Path)
			}
			paths[page.Path] = true
			result, err := tx.ExecContext(ctx, "UPDATE menus SET parent_id=?,title=?,icon=?,hidden=?,sort=? WHERE kind='menu' AND BINARY path=?", id, page.Title, page.Icon, page.Hidden, (j+1)*10, page.Path)
			if err != nil {
				return err
			}
			if n, err := result.RowsAffected(); err != nil || n != 1 {
				return fmt.Errorf("unmapped existing page %q", page.Path)
			}
		}
	}
	for name, id := range byName {
		if seen[name] {
			continue
		}
		if _, err = tx.ExecContext(ctx, "DELETE FROM menus WHERE id=? AND NOT EXISTS (SELECT 1 FROM (SELECT DISTINCT parent_id FROM menus) AS children WHERE parent_id=?)", id, id); err != nil {
			return err
		}
	}
	return nil
}

// Keep the original kind and grants of custom keys without inventing a URL,
// component, or implied access to another page. The old table stores no parent ID.
func importUnmapped(ctx context.Context, tx *sql.Tx) error {
	var total, buttons int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*),COUNT(CASE WHEN p.kind='button' THEN 1 END)
		FROM permissions p LEFT JOIN menus m ON m.permission=p.code WHERE m.id IS NULL`).Scan(&total, &buttons); err != nil || total == 0 {
		return err
	}
	result, err := tx.ExecContext(ctx, `INSERT INTO menus (kind,title,icon,hidden,sort)
		VALUES ('directory','未关联页面','FolderOpened',TRUE,999999)`)
	if err != nil {
		return err
	}
	group, err := result.LastInsertId()
	if err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO menus (parent_id,kind,title,icon,permission,hidden,enabled)
		SELECT ?,'menu',p.name,'Document',p.code,TRUE,p.active
		FROM permissions p LEFT JOIN menus m ON m.permission=p.code
		WHERE m.id IS NULL AND p.kind='menu' ORDER BY p.code`, group); err != nil || buttons == 0 {
		return err
	}
	result, err = tx.ExecContext(ctx, `INSERT INTO menus (parent_id,kind,title,icon,hidden)
		VALUES (?,'menu','未关联按钮','Document',TRUE)`, group)
	if err != nil {
		return err
	}
	page, err := result.LastInsertId()
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO menus (parent_id,kind,title,permission,enabled)
		SELECT ?,'button',p.name,p.code,p.active
		FROM permissions p LEFT JOIN menus m ON m.permission=p.code
		WHERE m.id IS NULL AND p.kind='button' ORDER BY p.code`, page)
	return err
}

func importMenus(ctx context.Context, tx *sql.Tx) error {
	var version, revision uint64
	var raw []byte
	if err := tx.QueryRowContext(ctx, "SELECT version FROM policy_states WHERE id=1 FOR UPDATE").Scan(&version); err != nil {
		return err
	}
	if err := tx.QueryRowContext(ctx, "SELECT revision,layout FROM menu_layouts WHERE id=1 FOR UPDATE").Scan(&revision, &raw); err != nil {
		return err
	}
	var groups []layoutGroup
	if err := json.Unmarshal(raw, &groups); err != nil {
		return err
	}
	if err := importLayout(ctx, tx, groups); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE menus m JOIN permissions p ON p.code=m.permission SET m.enabled=p.active`); err != nil {
		return err
	}
	if err := importUnmapped(ctx, tx); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO role_menus (role_id,menu_id)
		SELECT rp.role_id,m.id FROM role_permissions rp JOIN menus m ON m.permission=rp.permission_code`); err != nil {
		return err
	}
	var missing int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM permissions p
		LEFT JOIN menus m ON m.permission=p.code
		LEFT JOIN role_permissions rp ON rp.permission_code=p.code
		LEFT JOIN role_menus rm ON rm.role_id=rp.role_id AND rm.menu_id=m.id
		WHERE m.id IS NULL OR m.kind<>p.kind OR m.enabled<>p.active OR (rp.role_id IS NOT NULL AND rm.role_id IS NULL)`).Scan(&missing); err != nil {
		return err
	}
	if missing != 0 {
		return fmt.Errorf("unmapped permissions or role grants: %d", missing)
	}
	if _, err := tx.ExecContext(ctx, "INSERT INTO menu_states (id,revision) VALUES (1,?)", revision+1); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, "UPDATE policy_states SET version=version+1 WHERE id=1")
	return err
}
