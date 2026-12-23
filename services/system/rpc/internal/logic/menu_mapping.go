package logic

import (
	"strconv"

	"github.com/kar1hsu/go-seed/services/system/internal/application/management"
	"github.com/kar1hsu/go-seed/services/system/internal/model"
	"github.com/kar1hsu/go-seed/services/system/rpc/pb"
)

func parseMenu(in *pb.MenuInput) (management.MenuInput, error) {
	var parent uint64
	if in.GetParentId() != "0" {
		id, err := management.ID(in.GetParentId())
		if err != nil {
			return management.MenuInput{}, err
		}
		parent = id
	}
	return management.MenuInput{ParentID: parent, Kind: in.Kind, Title: in.Title, Path: in.Path, Component: in.Component,
		Permission: in.Permission, Icon: in.Icon, Sort: in.Sort, Enabled: in.Enabled, Hidden: in.Hidden}, nil
}

func menuTree(tree *model.MenuTree) *pb.MenuTree {
	out := &pb.MenuTree{Revision: strconv.FormatUint(tree.Revision, 10)}
	for _, g := range tree.Groups {
		group := &pb.MenuGroup{Id: strconv.FormatUint(g.ID, 10), Title: g.Title, Sort: g.Sort, Enabled: g.Enabled, BuiltIn: g.BuiltIn, Icon: g.Icon, Hidden: g.Hidden}
		for _, p := range g.Pages {
			page := &pb.MenuPage{Id: strconv.FormatUint(p.ID, 10), Title: p.Title, Sort: p.Sort, Enabled: p.Enabled, BuiltIn: p.BuiltIn,
				Path: p.Path, Icon: p.Icon, Hidden: p.Hidden, Component: p.Component, Permission: p.Permission, Requires: p.Requires, Active: p.Active, Assigned: p.Assigned}
			for _, b := range p.Buttons {
				page.Buttons = append(page.Buttons, &pb.MenuButton{Id: strconv.FormatUint(b.ID, 10), Title: b.Title, Sort: b.Sort,
					Enabled: b.Enabled, BuiltIn: b.BuiltIn, Permission: b.Permission, Requires: b.Requires, Active: b.Active, Assigned: b.Assigned})
			}
			group.Pages = append(group.Pages, page)
		}
		out.Groups = append(out.Groups, group)
	}
	return out
}
