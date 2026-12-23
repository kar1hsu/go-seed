package model

import (
	"errors"
	"sort"
	"time"
)

const (
	Directory = "directory"
	Page      = "menu"
	Button    = "button"
)

type Menu struct {
	ID                                             uint64 `gorm:"primaryKey"`
	ParentID                                       uint64
	Kind, Title, Path, Component, Permission, Icon string
	Sort                                           int64
	Hidden, Enabled, BuiltIn                       bool
	CreatedAt, UpdatedAt                           time.Time

	// Derived from this policy snapshot. No client-provided activation state
	// or dependency graph is accepted when creating or editing a node.
	Active   bool     `gorm:"-"`
	Assigned bool     `gorm:"-"`
	Requires []string `gorm:"-"`
}

type MenuState struct {
	ID       uint8 `gorm:"primaryKey"`
	Revision uint64
}
type MenuDependency struct {
	MenuID, RequiredID uint64
}
type RoleMenu struct {
	RoleID uint64 `gorm:"primaryKey"`
	MenuID uint64 `gorm:"primaryKey"`
}

type MenuPage struct {
	Menu
	Buttons []Menu
}
type MenuGroup struct {
	Menu
	Pages []MenuPage
}
type MenuTree struct {
	Revision uint64
	Groups   []MenuGroup
}

// ResolveMenus derives effective availability, including disabled ancestors and
// cross-page prerequisites. An invalid graph must never yield a partial policy.
func ResolveMenus(nodes []Menu, deps []MenuDependency, grants []RoleMenu) error {
	invalid := errors.New("invalid menu hierarchy or permission dependency")
	byID := make(map[uint64]*Menu, len(nodes))
	byCode := make(map[string]*Menu, len(nodes))
	protected := map[string]*Menu{}
	for i := range nodes {
		n := &nodes[i]
		if n.ID == 0 || byID[n.ID] != nil {
			return invalid
		}
		byID[n.ID] = n
		if n.BuiltIn && n.Kind == Page && n.Component != "" {
			protected[n.Component] = n
		}
		n.Requires = nil
		n.Active = false
		n.Assigned = false
		if n.Permission != "" {
			if byCode[n.Permission] != nil {
				return invalid
			}
			byCode[n.Permission] = n
		}
	}
	for i := range nodes {
		n := &nodes[i]
		p := byID[n.ParentID]
		switch n.Kind {
		case Directory:
			if n.ParentID != 0 || n.Permission != "" {
				return invalid
			}
		case Page:
			// Aliases cannot replace the access check of the shipped component.
			if original := protected[n.Component]; original != nil && original.ID != n.ID && original.Permission != "" {
				n.Requires = append(n.Requires, original.Permission)
			}
			if p == nil || p.Kind != Directory {
				return invalid
			}
		case Button:
			if p == nil || p.Kind != Page || n.Permission == "" {
				return invalid
			}
			if p.Permission != "" {
				n.Requires = append(n.Requires, p.Permission)
			}
		default:
			return invalid
		}
	}
	for _, d := range deps {
		node, required := byID[d.MenuID], byID[d.RequiredID]
		if node == nil || required == nil || required.Permission == "" || node.Permission == "" {
			return invalid
		}
		node.Requires = append(node.Requires, required.Permission)
	}
	for _, g := range grants {
		n := byID[g.MenuID]
		if n == nil || n.Permission == "" {
			return invalid
		}
		n.Assigned = true
	}
	state := map[uint64]uint8{}
	var visit func(*Menu) error
	visit = func(n *Menu) error {
		if state[n.ID] == 2 {
			return nil
		}
		if state[n.ID] == 1 {
			return invalid
		}
		state[n.ID] = 1
		n.Active = n.Enabled
		if original := protected[n.Component]; original != nil && original.ID != n.ID {
			if err := visit(original); err != nil {
				return err
			}
			n.Active = n.Active && original.Active
		}
		if parent := byID[n.ParentID]; parent != nil {
			if err := visit(parent); err != nil {
				return err
			}
			n.Active = n.Active && parent.Active
		}
		for _, code := range n.Requires {
			req := byCode[code]
			if req == nil {
				return invalid
			}
			if err := visit(req); err != nil {
				return err
			}
			n.Active = n.Active && req.Active
		}
		state[n.ID] = 2
		return nil
	}
	for i := range nodes {
		if err := visit(&nodes[i]); err != nil {
			return err
		}
	}
	return nil
}

// Tree returns a detached presentation of the sorted snapshot. With an access
// check, exclude unavailable pages and never send management-only button data.
func Tree(nodes []Menu, revision uint64, has func(string) bool) *MenuTree {
	groups := map[uint64][]Menu{}
	for _, node := range nodes {
		groups[node.ParentID] = append(groups[node.ParentID], node)
	}
	tree := &MenuTree{Revision: revision}
	for _, g := range groups[0] {
		group := MenuGroup{Menu: g}
		for _, p := range groups[g.ID] {
			page := MenuPage{Menu: p}
			if has != nil {
				if !p.Active || p.Path == "" || p.Component == "" || p.Permission != "" && !has(p.Permission) {
					continue
				}
				page.Assigned = false
				page.Requires = nil
			} else {
				page.Buttons = groups[p.ID]
			}
			group.Pages = append(group.Pages, page)
		}
		if has == nil || len(group.Pages) > 0 {
			tree.Groups = append(tree.Groups, group)
		}
	}
	return tree
}

// Return every assigned code, including inactive assignments for auditing,
// scope checks and explicit revocation after temporary disablement.
func AssignedCodes(nodes []Menu, grants []RoleMenu, role uint64) []string {
	set := map[uint64]bool{}
	for _, g := range grants {
		if g.RoleID == role {
			set[g.MenuID] = true
		}
	}
	result := []string{}
	for _, n := range nodes {
		if set[n.ID] {
			result = append(result, n.Permission)
		}
	}
	sort.Strings(result)
	return result
}
