package management

import (
	"context"
	"regexp"
	"strconv"
	"strings"

	"github.com/kar1hsu/go-seed/pkg/xerr"
	"github.com/kar1hsu/go-seed/services/system/internal/audit"
	"github.com/kar1hsu/go-seed/services/system/internal/authorization"
	"github.com/kar1hsu/go-seed/services/system/internal/model"
	"github.com/kar1hsu/go-seed/services/system/internal/repository"
	"github.com/kar1hsu/go-seed/services/system/resources"
	"google.golang.org/grpc/codes"
)

type MenuInput struct {
	ParentID                                       uint64
	Kind, Title, Path, Component, Permission, Icon string
	Sort                                           int64
	Enabled, Hidden                                bool
}

func inputOf(m model.Menu) MenuInput {
	return MenuInput{Kind: m.Kind, ParentID: m.ParentID, Title: m.Title, Path: m.Path, Permission: m.Permission, Icon: m.Icon, Component: m.Component, Hidden: m.Hidden, Enabled: m.Enabled, Sort: m.Sort}
}

func (s *Service) menuTree(ctx context.Context, raw, permission string) (*model.MenuTree, error) {
	var tree *model.MenuTree
	err := s.runData(ctx, raw, permission, false, func(_ *repository.RBAC, a *authorization.Access) error {
		snapshot := a.Policy.Snapshot
		tree = model.Tree(snapshot.Menus, snapshot.MenuRevision, nil)
		return nil
	})
	return tree, err
}

func (s *Service) GetMenuTree(ctx context.Context, raw string) (*model.MenuTree, error) {
	return s.menuTree(ctx, raw, resources.MenuRead)
}

func (s *Service) Permissions(ctx context.Context, raw string) (*model.MenuTree, error) {
	return s.menuTree(ctx, raw, resources.RoleRead)
}

func (s *Service) CurrentNavigation(ctx context.Context, raw string) (*authorization.Access, *model.MenuTree, error) {
	a, err := s.Current(ctx, raw)
	if err != nil {
		return nil, nil, err
	}
	snapshot := a.Policy.Snapshot
	return a, model.Tree(snapshot.Menus, snapshot.MenuRevision, a.Has), nil
}

var (
	routePattern      = regexp.MustCompile(`^/[a-zA-Z0-9_-]+(/[a-zA-Z0-9_-]+)*$`)
	permissionPattern = regexp.MustCompile(`^[a-z][a-z0-9_]*\.[a-z][a-z0-9_]*\.[a-z][a-z0-9_]*$`)
)

func validPath(path string) bool {
	if len(path) > 192 || !routePattern.MatchString(path) {
		return false
	}
	switch strings.Split(strings.ToLower(path), "/")[1] {
	case "login", "forbidden", "api", "admin-api", "readyz", "healthz", "assets":
		return false
	}
	return true
}

func validIcon(icon string) bool {
	switch icon {
	case "Menu", "DataBoard", "Monitor", "Document", "InfoFilled", "Lock", "User", "Key", "Collection", "Setting", "FolderOpened", "Timer", "Calendar", "Tools", "Files", "Folder", "House", "OfficeBuilding", "Tickets", "List", "Edit", "Picture", "Bell", "Coin", "DataAnalysis", "Shop", "Grid", "Management", "Operation", "Box":
		return true
	}
	return false
}

func findMenu(nodes []model.Menu, id uint64) model.Menu {
	for _, m := range nodes {
		if m.ID == id {
			return m
		}
	}
	return model.Menu{}
}

func isCore(m model.Menu) bool {
	if !m.BuiltIn {
		return false
	}
	switch m.Permission {
	case resources.MenuRead, resources.MenuUpdate, resources.MenuCreate, resources.MenuDelete, resources.MenuManage,
		resources.RoleRead, resources.RoleGrant, resources.UserRead, resources.UserAssignRole:
		return true
	}
	return m.Path == "/" || m.Path == "/account/security"
}

func (s *Service) validateMenu(nodes []model.Menu, old model.Menu, in MenuInput, a *authorization.Access) error {
	invalid := xerr.New(codes.InvalidArgument)
	conflict := xerr.New(codes.FailedPrecondition)
	if !validName(in.Title) || in.Title != strings.TrimSpace(in.Title) || in.Sort < 0 || in.Sort > 999999 {
		return invalid
	}
	if old.ID != 0 {
		if in.Kind != old.Kind {
			return invalid
		}
		if old.BuiltIn && (in.Permission != old.Permission || in.Component != old.Component || in.Kind == model.Button && in.ParentID != old.ParentID || isCore(old) && in.Path != old.Path) {
			return conflict
		}
		if old.Assigned && (in.Permission != old.Permission || in.Component != old.Component || in.Kind == model.Button && in.ParentID != old.ParentID) {
			return conflict
		}
		// An existing layout editor can keep arranging titles and icons. Editing
		// routing or authorization requires an explicit additional permission.
		if in.Permission != old.Permission || in.Path != old.Path || in.Component != old.Component || in.Enabled != old.Enabled ||
			(in.ParentID != old.ParentID && (in.Kind == model.Button || findMenu(nodes, old.ParentID).Enabled != findMenu(nodes, in.ParentID).Enabled)) {
			if err := a.Require(resources.MenuManage); err != nil {
				return err
			}
		}
	}
	parent := findMenu(nodes, in.ParentID)
	if in.Permission != "" && (!permissionPattern.MatchString(in.Permission) || len(in.Permission) > 96) {
		return invalid
	}
	switch in.Kind {
	case model.Directory:
		if in.ParentID != 0 || in.Permission != "" || in.Path != "" || in.Component != "" || !validIcon(in.Icon) {
			return invalid
		}
	case model.Page:
		if parent.Kind != model.Directory || !validIcon(in.Icon) {
			return invalid
		}
		if !old.BuiltIn && in.Permission == "" {
			return invalid
		}
		if !(old.BuiltIn && old.Path == "/" && in.Path == "/") && !validPath(in.Path) {
			return invalid
		}
		if !s.components[in.Component] {
			return invalid
		}
	case model.Button:
		if parent.Kind != model.Page || in.Permission == "" || in.Path != "" || in.Component != "" || in.Hidden || in.Icon != "" {
			return invalid
		}
	default:
		return invalid
	}
	for _, other := range nodes {
		if other.ID == old.ID {
			continue
		}
		if in.Path != "" && strings.EqualFold(in.Path, other.Path) || in.Permission != "" && in.Permission == other.Permission {
			return xerr.New(codes.AlreadyExists)
		}
		if other.Kind == model.Page && other.BuiltIn && in.Component == other.Component && other.Permission != "" && !a.Has(other.Permission) && in.Component != old.Component {
			return xerr.New(codes.PermissionDenied)
		}
	}
	return nil
}

func (s *Service) CreateMenu(ctx context.Context, raw, revision string, in MenuInput) (*model.MenuTree, error) {
	return s.changeMenu(ctx, raw, revision, resources.MenuCreate, 0, in)
}

func (s *Service) UpdateMenu(ctx context.Context, raw, revision string, id uint64, in MenuInput) (*model.MenuTree, error) {
	return s.changeMenu(ctx, raw, revision, resources.MenuUpdate, id, in)
}

func (s *Service) DeleteMenu(ctx context.Context, raw, revision string, id uint64) (*model.MenuTree, error) {
	return s.changeMenu(ctx, raw, revision, resources.MenuDelete, id, MenuInput{})
}

func (s *Service) changeMenu(ctx context.Context, raw, revision, action string, id uint64, in MenuInput) (*model.MenuTree, error) {
	var tree *model.MenuTree
	err := s.run(ctx, raw, action, true, func(tx *repository.RBAC, a *authorization.Access) error {
		snapshot := a.Policy.Snapshot
		if revision != strconv.FormatUint(snapshot.MenuRevision, 10) {
			return xerr.New(codes.Aborted)
		}
		old := findMenu(snapshot.Menus, id)
		if action != resources.MenuCreate && old.ID == 0 {
			return xerr.New(codes.NotFound)
		}
		var before, after audit.Snapshot
		node := old
		if old.ID != 0 {
			before = audit.Menu(old)
		}
		if action == resources.MenuDelete {
			if old.BuiltIn || old.Assigned {
				return xerr.New(codes.FailedPrecondition)
			}
			for _, n := range snapshot.Menus {
				if n.ParentID == id {
					return xerr.New(codes.FailedPrecondition)
				}
				for _, dep := range n.Requires {
					if dep == old.Permission {
						return xerr.New(codes.FailedPrecondition)
					}
				}
			}
			if err := tx.DeleteMenu(ctx, id); err != nil {
				return err
			}
		} else {
			if err := s.validateMenu(snapshot.Menus, old, in, a); err != nil {
				return err
			}
			if action == resources.MenuUpdate && in == inputOf(old) {
				tree = model.Tree(snapshot.Menus, snapshot.MenuRevision, nil)
				return errNoChange
			}
			node = model.Menu{ID: id, ParentID: in.ParentID, Kind: in.Kind, Title: in.Title, Path: in.Path, Component: in.Component,
				Permission: in.Permission, Icon: in.Icon, Sort: in.Sort, Hidden: in.Hidden, Enabled: in.Enabled, BuiltIn: old.BuiltIn}
			if action == resources.MenuCreate {
				if err := tx.CreateMenu(ctx, &node); err != nil {
					return err
				}
			} else {
				if err := tx.UpdateMenu(ctx, &node); err != nil {
					return err
				}
			}
			after = audit.Menu(node)
		}
		nodes, err := tx.Menus(ctx, snapshot.Grants)
		if err != nil {
			return err
		}
		for _, n := range nodes {
			if isCore(n) && !n.Active {
				return xerr.New(codes.FailedPrecondition)
			}
		}
		if err := tx.AdvanceMenu(ctx); err != nil {
			return err
		}
		key := node.Permission
		if key == "" {
			key = strconv.FormatUint(node.ID, 10)
		}
		if err := appendAudit(ctx, tx, a, action, "menu", node.ID, key, node.Title, before, after); err != nil {
			return err
		}
		tree = model.Tree(nodes, snapshot.MenuRevision+1, nil)
		return nil
	})
	return tree, err
}
