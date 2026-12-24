//go:build integration

package management

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"testing/fstest"

	"github.com/kar1hsu/go-seed/pkg/dbx"
	"github.com/kar1hsu/go-seed/services/system/internal/model"
	"github.com/kar1hsu/go-seed/services/system/internal/repository"
	"github.com/kar1hsu/go-seed/services/system/migrations"
	"github.com/kar1hsu/go-seed/services/system/resources"
	"github.com/kar1hsu/go-seed/tests/fixtures/testdb"
	"github.com/pressly/goose/v3"
)

// Build an isolated pre-upgrade database using its published migration numbers.
// Exercise a real interrupted upgrade rather than mocking grant conversion.
func TestMenuUpgradeRetryAndPreserveGrants(t *testing.T) {
	db, err := dbx.OpenMigrationMySQL(testdb.MySQL(t))
	require(t, err)
	pool, err := db.DB()
	require(t, err)
	defer pool.Close()
	files, err := filepath.Glob("../../../migrations/*.sql")
	require(t, err)
	release := fstest.MapFS{}
	for _, file := range files {
		name := filepath.Base(file)
		if name[:5] > "00013" {
			continue
		}
		data, err := os.ReadFile(file)
		require(t, err)
		release[name] = &fstest.MapFile{Data: data}
	}
	provider, err := goose.NewProvider(goose.DialectMySQL, pool, release, goose.WithDisableGlobalRegistry(true))
	require(t, err)
	_, err = provider.UpTo(ctx, 12)
	require(t, err)
	existing := model.Setting{Code: model.MemberRegisterRate, Name: "Business", Type: "text", Value: "keep", Enabled: true}
	require(t, db.Create(&existing).Error)
	if _, err = provider.Up(ctx); err == nil {
		t.Fatal("overwrote an existing business key")
	}
	var count int64
	require(t, db.Model(&model.Setting{}).Count(&count).Error)
	if count != 1 {
		t.Fatal("incomplete runtime defaults were committed")
	}
	require(t, db.Model(&existing).Update("code", "business_keep").Error)
	_, err = provider.Up(ctx)
	require(t, err)
	exec := func(query string, values ...any) { t.Helper(); require(t, db.Exec(query, values...).Error) }
	exec("INSERT INTO roles(id,code,name,created_at,updated_at) VALUES(19,'editor','编辑',UTC_TIMESTAMP(6),UTC_TIMESTAMP(6))")
	exec("INSERT INTO administrators(id,username,display_name,password_hash,created_at,updated_at) VALUES(50,'owner','Owner','fixture',UTC_TIMESTAMP(6),UTC_TIMESTAMP(6))")
	exec("INSERT INTO admin_roles(admin_id,role_id) VALUES(50,19)")
	exec("INSERT INTO permissions (code,name,group_name,kind,active) VALUES ('system.dictionary.read','查看','字典','menu',TRUE),('system.dictionary.create','新增','字典','button',TRUE),('custom.history.read','历史','自定义','menu',FALSE),('custom.history.export','导出历史','自定义','button',TRUE)")
	exec("INSERT INTO permissions (code,name,group_name,kind,active) VALUES ('system.setting.read','查看','配置','menu',TRUE),('system.setting.update','编辑','配置','button',TRUE),('system.setting.member_rate','限额','配置','button',TRUE),('system.setting.audit_retention','保留期','配置','button',TRUE)")
	exec("INSERT INTO role_permissions SELECT 19,code FROM permissions")
	exec("UPDATE settings SET value='34' WHERE code=?", model.MemberLoginRate)
	exec("UPDATE menu_layouts SET revision=12,layout=? WHERE id=1", `[{"id":"custom","title":"旧目录","icon":"Menu","pages":[{"path":"/unknown"}]}]`)
	if err = migrations.Up(ctx, pool); err == nil {
		t.Fatal("unmappable layout silently discarded")
	}
	require(t, db.Table("role_permissions").Count(&count).Error)
	if count != 8 {
		t.Fatal("lost historical grants after failed upgrade")
	}
	require(t, db.Model(&model.Menu{}).Where("title=?", "旧目录").Count(&count).Error)
	if count != 0 {
		t.Fatal("partial layout survived rollback")
	}
	exec("UPDATE menu_layouts SET layout=? WHERE id=1", `[{"id":"custom","title":"旧目录","icon":"Menu","hidden":true,"pages":[{"path":"/system/dictionaries","title":"自定义字典","icon":"Key","hidden":true}]},{"id":"builtin-概览","title":"常用","icon":"House","pages":[{"path":"/monitor","title":"自定义监控","icon":"Monitor"},{"path":"/","title":"面板","icon":"DataBoard"}]}]`)
	require(t, migrations.Up(ctx, pool))
	exec("UPDATE menus SET title='保留改名' WHERE permission='system.dictionary.create'")
	require(t, migrations.Up(ctx, pool))
	for _, name := range []string{"permissions", "role_permissions", "menu_layouts"} {
		if db.Migrator().HasTable(name) {
			t.Fatalf("obsolete table %s left behind", name)
		}
	}
	snapshot, err := repository.NewRBAC(db).Snapshot(ctx)
	require(t, err)
	if snapshot.MenuRevision != 14 || len(snapshot.Memberships) != 1 || snapshot.Memberships[0] != (model.AdminRole{AdminID: 50, RoleID: 19}) {
		t.Fatal("layout version or admin grants changed")
	}
	if got := model.AssignedCodes(snapshot.Menus, snapshot.Grants, 19); !slices.Equal(got, []string{"custom.history.export", "custom.history.read", resources.DictionaryCreate, resources.DictionaryRead, resources.SettingRead, resources.SettingUpdate}) {
		t.Fatalf("unexpected grants %v", got)
	}
	tree := model.Tree(snapshot.Menus, snapshot.MenuRevision, nil)
	if len(tree.Groups) < 2 || tree.Groups[0].Title != "旧目录" || !tree.Groups[0].Hidden || len(tree.Groups[0].Pages) != 1 || tree.Groups[1].Title != "常用" || tree.Groups[1].Pages[0].Path != "/monitor" {
		t.Fatal("custom order or groups lost")
	}
	page := tree.Groups[0].Pages[0]
	if page.Title != "自定义字典" || !page.Hidden || !page.Active || page.Icon != "Key" || page.Buttons[0].Title != "保留改名" {
		t.Fatal("migration rewrote custom page or button")
	}
	for _, m := range snapshot.Menus {
		if m.Permission == "system.setting.member_rate" || m.Permission == "system.setting.audit_retention" {
			t.Fatal("retired permission still appears in menu tree")
		}
		if m.Permission == "custom.history.export" && (m.Kind != model.Button || !m.Active || !m.Assigned || len(m.Requires) != 0) {
			t.Fatal("lost a custom button or invented a new dependency")
		}
		if m.Permission == "custom.history.read" && (m.Active || !m.Hidden || !m.Assigned) {
			t.Fatal("retired permission became available or lost its grant")
		}
	}
	var changed model.Setting
	require(t, db.First(&changed, "code=?", model.MemberLoginRate).Error)
	if changed.Value != "34" {
		t.Fatal("overwrote runtime value")
	}
}
