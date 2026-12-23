//go:build integration

package management

import (
	"slices"
	"strconv"
	"testing"

	"github.com/kar1hsu/go-seed/services/system/internal/model"
	"github.com/kar1hsu/go-seed/services/system/migrations"
	"github.com/kar1hsu/go-seed/services/system/resources"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func (f *fixture) menu(t *testing.T, key string) model.Menu {
	t.Helper()
	var m model.Menu
	require(t, f.db.Where("permission=?", key).First(&m).Error)
	return m
}

func TestMenuConcurrencyAndScope(t *testing.T) {
	f := setup(t)
	id, reader := f.user(t, "menu_reader")
	_, err := f.b.GetMenuTree(ctx, reader)
	code(t, err, codes.PermissionDenied)
	f.assign(t, id, f.role(t, "menu_read", resources.MenuRead))
	initial, err := f.a.GetMenuTree(ctx, reader)
	require(t, err)
	rev := strconv.FormatUint(initial.Revision, 10)
	m := f.menu(t, resources.DictionaryRead)
	in := inputOf(m)
	in.Title = "业务字典"
	in.Hidden = true
	in.Sort = 4
	_, err = f.b.UpdateMenu(ctx, reader, rev, m.ID, in)
	code(t, err, codes.PermissionDenied)
	f.assign(t, id, f.role(t, "menu_layout", resources.MenuRead, resources.MenuUpdate))
	_, err = f.b.CreateMenu(ctx, reader, rev, in)
	code(t, err, codes.PermissionDenied)
	_, err = f.b.DeleteMenu(ctx, reader, rev, m.ID)
	code(t, err, codes.PermissionDenied)
	for _, change := range []func(*MenuInput){func(n *MenuInput) { n.Path = "/changed" }, func(n *MenuInput) { n.Enabled = false }} {
		x := in
		change(&x)
		_, err = f.a.UpdateMenu(ctx, reader, rev, m.ID, x)
		code(t, err, codes.PermissionDenied)
	}
	results := make(chan error, 2)
	for _, s := range []*Service{f.a, f.b} {
		go func() { _, err := s.UpdateMenu(ctx, reader, rev, m.ID, in); results <- err }()
	}
	got := []codes.Code{status.Code(<-results), status.Code(<-results)}
	if !slices.Contains(got, codes.OK) || !slices.Contains(got, codes.Aborted) {
		t.Fatalf("unexpected writes: %v", got)
	}
	if saved := f.menu(t, resources.DictionaryRead); saved.Title != in.Title || !saved.Hidden || saved.Sort != 4 {
		t.Fatal("layout not saved")
	}
	again, err := f.b.UpdateMenu(ctx, reader, f.menuRevision(t), m.ID, in)
	require(t, err)
	if again.Revision != initial.Revision+1 {
		t.Fatal("no-op edit advanced the menu revision")
	}
	var n int64
	require(t, f.db.Model(&model.AuditLog{}).Where("action=?", resources.MenuUpdate).Count(&n).Error)
	if n != 1 {
		t.Fatalf("unexpected audit count %d", n)
	}
	_, err = f.b.DeleteMenu(ctx, f.root, f.menuRevision(t), m.ID)
	code(t, err, codes.FailedPrecondition)
	var group model.Menu
	require(t, f.db.First(&group, m.ParentID).Error)
	g := inputOf(group)
	g.Enabled = false
	_, err = f.a.UpdateMenu(ctx, f.root, f.menuRevision(t), group.ID, g)
	code(t, err, codes.FailedPrecondition)
	var groupCheck model.Menu
	require(t, f.db.First(&groupCheck, group.ID).Error)
	if !groupCheck.Enabled {
		t.Fatal("core permissions were disabled")
	}
}

func TestMenuLifecycleAndRoleGrants(t *testing.T) {
	f := setup(t)
	dir := MenuInput{Kind: model.Directory, Title: "业务报表", Icon: "DataBoard", Enabled: true}
	_, err := f.a.CreateMenu(ctx, f.root, f.menuRevision(t), dir)
	require(t, err)
	var directory model.Menu
	require(t, f.db.Where("kind=? AND title=?", model.Directory, dir.Title).First(&directory).Error)
	gid := directory.ID
	original := f.menu(t, resources.DictionaryRead)
	page := MenuInput{Kind: model.Page, Title: "报表", Icon: "Grid", Enabled: true, ParentID: gid, Path: "/reports", Component: original.Component, Permission: "reports.list.read"}
	_, err = f.a.CreateMenu(ctx, f.root, f.menuRevision(t), page)
	require(t, err)
	pid := f.menu(t, page.Permission).ID
	btn := MenuInput{Kind: model.Button, ParentID: pid, Title: "导出", Permission: "reports.list.export", Enabled: true}
	old := f.menuRevision(t)
	_, err = f.a.CreateMenu(ctx, f.root, old, btn)
	require(t, err)
	bid := f.menu(t, btn.Permission).ID
	role := f.role(t, "report_role")
	uid, token := f.user(t, "report_user")
	f.assign(t, uid, role)
	grant := func(rev string, codes ...string) error {
		return f.a.GrantRole(ctx, f.root, role, codes, f.roleRevision(t, role), rev)
	}
	code(t, grant(old, original.Permission), codes.Aborted)
	code(t, grant(f.menuRevision(t), page.Permission), codes.InvalidArgument)
	code(t, grant(f.menuRevision(t), btn.Permission), codes.InvalidArgument)
	require(t, grant(f.menuRevision(t), original.Permission, page.Permission, btn.Permission))
	check := func(on bool) {
		t.Helper()
		access, tree, err := f.b.CurrentNavigation(ctx, token)
		require(t, err)
		if access.Has(page.Permission) != on || access.Has(btn.Permission) != on || !access.Has(original.Permission) {
			t.Fatal("effective permissions inconsistent")
		}
		found := false
		for _, g := range tree.Groups {
			for _, p := range g.Pages {
				if len(p.Buttons) > 0 || p.Assigned {
					t.Fatal("management metadata in session")
				}
				if p.Path == page.Path {
					found = true
				}
			}
		}
		if found != on {
			t.Fatalf("navigation availability %v want %v", found, on)
		}
	}
	check(true)
	for _, id := range []uint64{bid, pid, gid} {
		_, err = f.b.DeleteMenu(ctx, f.root, f.menuRevision(t), id)
		code(t, err, codes.FailedPrecondition)
	}
	rebind := btn
	rebind.Permission = "reports.list.delete"
	_, err = f.a.UpdateMenu(ctx, f.root, f.menuRevision(t), bid, rebind)
	code(t, err, codes.FailedPrecondition)
	dir.Enabled = false
	_, err = f.a.UpdateMenu(ctx, f.root, f.menuRevision(t), gid, dir)
	require(t, err)
	check(false)
	access, err := f.b.Current(ctx, f.root)
	require(t, err)
	if !slices.Contains(access.Policy.Assigned(role), btn.Permission) {
		t.Fatal("disabled grant erased")
	}
	require(t, grant(f.menuRevision(t), original.Permission, page.Permission, btn.Permission))
	other := f.role(t, "other_role")
	code(t, f.a.GrantRole(ctx, f.root, other, []string{original.Permission, page.Permission}, f.roleRevision(t, other), f.menuRevision(t)), codes.PermissionDenied)
	dir.Enabled = true
	_, err = f.a.UpdateMenu(ctx, f.root, f.menuRevision(t), gid, dir)
	require(t, err)
	check(true)
	originalInput := inputOf(original)
	originalInput.Enabled = false
	_, err = f.a.UpdateMenu(ctx, f.root, f.menuRevision(t), original.ID, originalInput)
	require(t, err)
	_, _, err = f.b.ListDictionaries(ctx, token, Query{Page: 1, PageSize: 20, Enabled: "all"})
	code(t, err, codes.PermissionDenied)
	a, err := f.b.Current(ctx, token)
	require(t, err)
	if a.Has(page.Permission) || a.Has(btn.Permission) {
		t.Fatal("disabled page bypassed by alias")
	}
	originalInput.Enabled = true
	_, err = f.a.UpdateMenu(ctx, f.root, f.menuRevision(t), original.ID, originalInput)
	require(t, err)
	check(true)
	pool, err := f.db.DB()
	require(t, err)
	require(t, migrations.Up(ctx, pool))
	check(true)
	require(t, grant(f.menuRevision(t), original.Permission))
	check(false)
	for _, id := range []uint64{bid, pid, gid} {
		_, err = f.a.DeleteMenu(ctx, f.root, f.menuRevision(t), id)
		require(t, err)
	}
}
