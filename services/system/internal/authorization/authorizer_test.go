package authorization

import (
	"context"
	"slices"
	"sync"
	"testing"

	"github.com/kar1hsu/go-seed/services/system/internal/model"
	"github.com/kar1hsu/go-seed/services/system/internal/repository"
	"github.com/kar1hsu/go-seed/services/system/resources"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestDisabledRoleIsManageableOnlyWithinExistingAuthority(t *testing.T) {
	role := model.Role{ID: 1, Enabled: false}
	policy := &Policy{Snapshot: &repository.PolicySnapshot{Roles: []model.Role{role}, Menus: []model.Menu{{ID: 1, Permission: "example.read", Active: true}}, Grants: []model.RoleMenu{{RoleID: 1, MenuID: 1}}, Memberships: []model.AdminRole{{AdminID: 2, RoleID: 1}}}}
	a := &Access{Permissions: []string{"example.read"}, Policy: policy}
	if !a.CanManageRole(role) || a.CanAssignRole(role) {
		t.Fatal("disabled role grant/management confused")
	}
	a.Permissions = nil
	if a.CanManageRole(role) || a.CanManageAdmin(2) {
		t.Fatal("disabled role bypasses authority bounds")
	}
	role.BuiltIn = true
	a.SuperAdmin = true
	if a.CanManageRole(role) {
		t.Fatal("built-in role became editable")
	}
}
func TestWorkerAuthorizerCannotAcceptBearerTokens(t *testing.T) {
	_, err := NewDeferred().Current(context.Background(), nil, "forged")
	if status.Code(err) != codes.Unauthenticated {
		t.Fatal(err)
	}
}

func TestConcurrentGrantsAreIsolated(t *testing.T) {
	p, err := newPolicy(&repository.PolicySnapshot{
		Version: 7,
		Menus: []model.Menu{
			{ID: 1, Permission: resources.UserRead, Active: true},
			{ID: 2, Permission: resources.MenuRead, Active: true},
			{ID: 3, Permission: resources.MenuCreate, Active: false},
		},
		Roles: []model.Role{
			{ID: 1, Code: resources.SuperRole, Enabled: true, BuiltIn: true},
			{ID: 2, Code: "reader", Enabled: true},
		},
		Memberships: []model.AdminRole{{AdminID: 10, RoleID: 1}, {AdminID: 20, RoleID: 2}},
		Grants:      []model.RoleMenu{{RoleID: 2, MenuID: 1}},
	})
	if err != nil {
		t.Fatal(err)
	}
	a := NewDeferred()
	a.policy.Store(p)
	var wg sync.WaitGroup
	for range 16 {
		wg.Go(func() {
			for _, id := range []uint64{10, 20} {
				admin := &model.Administrator{ID: id}
				access, err := a.access(t.Context(), nil, admin, 7)
				if err != nil {
					t.Error(err)
					return
				}
				roles, permissions := []string{"reader"}, []string{resources.UserRead}
				if id == 10 {
					roles, permissions = []string{resources.SuperRole}, []string{resources.MenuRead, resources.UserRead}
				}
				if access.Admin != admin || access.SuperAdmin != (id == 10) ||
					!slices.Equal(access.Roles, roles) || !slices.Equal(access.Permissions, permissions) {
					t.Errorf("unexpected grants for admin %d", id)
					return
				}
				access.Roles[0], access.Permissions[0] = "modified", "modified"
			}
		})
	}
	wg.Wait()
	// Prove a warm read no longer invokes Casbin for this account.
	p.enforcer.ClearPolicy()
	access, err := a.access(t.Context(), nil, &model.Administrator{ID: 20}, 7)
	if err != nil || !access.Has(resources.UserRead) || !slices.Equal(access.Roles, []string{"reader"}) {
		t.Fatal("caller mutated cached grants", err)
	}
}

func TestNonBuiltInRoleCannotGrantSuperAdmin(t *testing.T) {
	p, err := newPolicy(&repository.PolicySnapshot{
		Menus:       []model.Menu{{ID: 1, Permission: resources.UserRead, Active: true}},
		Roles:       []model.Role{{ID: 1, Code: resources.SuperRole, Enabled: true}},
		Memberships: []model.AdminRole{{AdminID: 10, RoleID: 1}},
	})
	if err != nil {
		t.Fatal(err)
	}
	g, err := p.grantsFor(10)
	if err != nil || g.superAdmin || len(g.permissions) != 0 {
		t.Fatal("untrusted super role", err)
	}
}
