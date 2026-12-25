package authorization

import (
	"context"
	"errors"
	"slices"
	"sort"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/casbin/casbin/v3"
	casbinmodel "github.com/casbin/casbin/v3/model"
	"github.com/kar1hsu/go-seed/pkg/identity"
	"github.com/kar1hsu/go-seed/pkg/xerr"
	"github.com/kar1hsu/go-seed/services/system/internal/model"
	"github.com/kar1hsu/go-seed/services/system/internal/repository"
	"github.com/kar1hsu/go-seed/services/system/resources"
	"google.golang.org/grpc/codes"
	"gorm.io/gorm"
)

type Policy struct {
	Snapshot *repository.PolicySnapshot
	enforcer *casbin.SyncedEnforcer
	users    sync.Map // admin ID -> *grantEntry, discarded with this policy version
}

// Only grants are stable across requests. Never retain an account or a session here.
type grantEntry struct {
	once        sync.Once
	err         error
	roles       []string
	permissions []string
	superAdmin  bool
}

type Access struct {
	Admin       *model.Administrator
	Permissions []string
	Roles       []string
	SuperAdmin  bool
	Policy      *Policy
}
type Authorizer struct {
	tokens *identity.Verifier
	policy atomic.Pointer[Policy]
	mu     sync.Mutex
}

// NewDeferred authorizes durable jobs from current database policy without a signing key.
func NewDeferred() *Authorizer                  { return &Authorizer{} }
func New(tokens *identity.Verifier) *Authorizer { return &Authorizer{tokens: tokens} }
func (a *Authorizer) Current(ctx context.Context, tx *repository.RBAC, raw string) (*Access, error) {
	if a.tokens == nil {
		return nil, xerr.New(codes.Unauthenticated)
	}
	claims, err := a.tokens.Parse(raw)
	if err != nil {
		return nil, xerr.New(codes.Unauthenticated)
	}
	id, _ := strconv.ParseUint(claims.Subject, 10, 64)
	admin, version, err := tx.Auth().CurrentPolicy(ctx, id, claims.SessionID, claims.Version, time.Now().UTC())
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, xerr.New(codes.Unauthenticated)
	}
	if err != nil {
		return nil, err
	}
	return a.access(ctx, tx, admin, version)
}

// Deferred rechecks current account status and policy without storing or extending a login token.
func (a *Authorizer) Deferred(ctx context.Context, tx *repository.RBAC, id uint64) (*Access, error) {
	admin, err := tx.Admin(ctx, id)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, xerr.New(codes.PermissionDenied)
	}
	if err != nil {
		return nil, err
	}
	if !admin.Enabled {
		return nil, xerr.New(codes.PermissionDenied)
	}
	version, err := tx.Version(ctx)
	if err != nil {
		return nil, err
	}
	return a.access(ctx, tx, admin, version)
}

func (a *Authorizer) access(ctx context.Context, tx *repository.RBAC, admin *model.Administrator, version uint64) (*Access, error) {
	policy := a.policy.Load()
	if policy == nil || policy.Snapshot.Version != version {
		var err error
		policy, err = a.load(ctx, tx, version)
		if err != nil {
			return nil, err
		}
	}
	grants, err := policy.grantsFor(admin.ID)
	if err != nil {
		return nil, err
	}
	return &Access{
		Admin: admin, Policy: policy, SuperAdmin: grants.superAdmin,
		Roles: slices.Clone(grants.roles), Permissions: slices.Clone(grants.permissions),
	}, nil
}

func (p *Policy) grantsFor(id uint64) (*grantEntry, error) {
	value, ok := p.users.Load(id)
	if !ok {
		value, _ = p.users.LoadOrStore(id, &grantEntry{roles: []string{}, permissions: []string{}})
	}
	grants := value.(*grantEntry)
	grants.once.Do(func() { grants.err = p.compute(id, grants) })
	if grants.err != nil {
		// A later request can retry without a racing waiter deleting its result.
		p.users.CompareAndDelete(id, grants)
		return nil, grants.err
	}
	return grants, nil
}

func (p *Policy) compute(id uint64, grants *grantEntry) error {
	for _, role := range p.RolesFor(id) {
		if role.Enabled {
			grants.roles = append(grants.roles, role.Code)
			grants.superAdmin = grants.superAdmin || role.BuiltIn && role.Code == resources.SuperRole
		}
	}
	key := userKey(id)
	for _, permission := range p.Snapshot.Menus {
		if !permission.Active || permission.Permission == "" {
			continue
		}
		ok, err := p.enforcer.Enforce(key, permission.Permission)
		if err != nil {
			return err
		}
		if ok {
			grants.permissions = append(grants.permissions, permission.Permission)
		}
	}
	sort.Strings(grants.roles)
	sort.Strings(grants.permissions)
	return nil
}

func (a *Authorizer) load(ctx context.Context, tx *repository.RBAC, version uint64) (*Policy, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if current := a.policy.Load(); current != nil && current.Snapshot.Version == version {
		return current, nil
	}
	snapshot, err := tx.Snapshot(ctx)
	if err != nil {
		return nil, err
	}
	p, err := newPolicy(snapshot)
	if err != nil {
		return nil, err
	}
	if current := a.policy.Load(); current == nil || current.Snapshot.Version <= snapshot.Version {
		a.policy.Store(p)
	}
	return p, nil
}

func newPolicy(snapshot *repository.PolicySnapshot) (*Policy, error) {
	m, err := casbinmodel.NewModelFromString(resources.CasbinModel)
	if err != nil {
		return nil, err
	}
	e, err := casbin.NewSyncedEnforcer(m)
	if err != nil {
		return nil, err
	}
	e.EnableAutoSave(false)
	p := &Policy{Snapshot: snapshot, enforcer: e}
	for _, role := range snapshot.Roles {
		if !role.Enabled {
			continue
		}
		for _, permission := range p.RolePermissions(role.ID) {
			if _, err = e.AddPolicy(roleKey(role.ID), permission); err != nil {
				return nil, err
			}
		}
	}
	for _, member := range snapshot.Memberships {
		if _, err = e.AddGroupingPolicy(userKey(member.AdminID), roleKey(member.RoleID)); err != nil {
			return nil, err
		}
	}
	return p, nil
}
func userKey(id uint64) string { return "user:" + strconv.FormatUint(id, 10) }
func roleKey(id uint64) string { return "role:" + strconv.FormatUint(id, 10) }
func (a *Access) Has(permission string) bool {
	for _, code := range a.Permissions {
		if code == permission {
			return true
		}
	}
	return false
}
func (a *Access) Require(permission string) error {
	if !a.Has(permission) {
		return xerr.New(codes.PermissionDenied)
	}
	return nil
}
func (a *Access) Covers(permissions []string) bool {
	for _, code := range permissions {
		if !a.Has(code) {
			return false
		}
	}
	return true
}
func (p *Policy) RolesFor(id uint64) []model.Role {
	result := []model.Role{}
	for _, member := range p.Snapshot.Memberships {
		if member.AdminID == id {
			for _, role := range p.Snapshot.Roles {
				if role.ID == member.RoleID {
					result = append(result, role)
				}
			}
		}
	}
	sort.Slice(result, func(i, j int) bool { return result[i].ID < result[j].ID })
	return result
}
func (p *Policy) Assigned(id uint64) []string {
	return model.AssignedCodes(p.Snapshot.Menus, p.Snapshot.Grants, id)
}
func (p *Policy) RolePermissions(id uint64) []string {
	super := false
	for _, role := range p.Snapshot.Roles {
		if role.ID == id {
			super = role.BuiltIn && role.Code == resources.SuperRole
			break
		}
	}
	// Resolve prerequisites per role. Broken or incomplete grants cannot be
	// combined across unrelated roles to manufacture an action.
	effective := map[string]bool{}
	granted := map[uint64]bool{}
	for _, g := range p.Snapshot.Grants {
		if g.RoleID == id {
			granted[g.MenuID] = true
		}
	}
	for _, n := range p.Snapshot.Menus {
		if n.Active && n.Permission != "" && (super || granted[n.ID]) {
			effective[n.Permission] = true
		}
	}
	for changed := true; changed; {
		changed = false
		for _, n := range p.Snapshot.Menus {
			if !effective[n.Permission] {
				continue
			}
			for _, dep := range n.Requires {
				if !effective[dep] {
					delete(effective, n.Permission)
					changed = true
					break
				}
			}
		}
	}
	result := make([]string, 0, len(effective))
	for code := range effective {
		result = append(result, code)
	}
	sort.Strings(result)
	return result
}
func (a *Access) CanManageRole(role model.Role) bool {
	return !role.BuiltIn && (a.SuperAdmin || a.Covers(a.Policy.Assigned(role.ID)))
}
func (a *Access) CanAssignRole(role model.Role) bool {
	return role.Enabled && (a.SuperAdmin || !role.BuiltIn && a.Covers(a.Policy.Assigned(role.ID)))
}
func (a *Access) CanManageAdmin(id uint64) bool {
	if a.SuperAdmin {
		return true
	}
	for _, role := range a.Policy.RolesFor(id) {
		if role.BuiltIn || !a.Covers(a.Policy.Assigned(role.ID)) {
			return false
		}
	}
	return true
}
