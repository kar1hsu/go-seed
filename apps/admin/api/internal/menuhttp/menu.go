// Package menuhttp maps the navigation contract shared by the session and menu endpoints.
package menuhttp

import (
	"context"

	"github.com/kar1hsu/go-seed/apps/admin/api/internal/types"
	"github.com/kar1hsu/go-seed/services/system/rpc/pb"
	"github.com/zeromicro/go-zero/core/trace"
)

func Tree(in *pb.MenuTree) types.MenuTree {
	tree := types.MenuTree{Revision: in.GetRevision(), Groups: []types.MenuGroup{}}
	for _, g := range in.GetGroups() {
		group := types.MenuGroup{Id: g.Id, Title: g.Title, Sort: g.Sort, Enabled: g.Enabled, BuiltIn: g.BuiltIn, Icon: g.Icon, Hidden: g.Hidden, Pages: []types.MenuPage{}}
		for _, p := range g.Pages {
			page := types.MenuPage{Id: p.Id, Title: p.Title, Sort: p.Sort, Enabled: p.Enabled, BuiltIn: p.BuiltIn, Path: p.Path, Icon: p.Icon, Hidden: p.Hidden,
				Component: p.Component, Permission: p.Permission, Requires: append([]string{}, p.Requires...), Active: p.Active, Assigned: p.Assigned, Buttons: []types.MenuButton{}}
			for _, b := range p.Buttons {
				page.Buttons = append(page.Buttons, types.MenuButton{Id: b.Id, Title: b.Title, Sort: b.Sort, Enabled: b.Enabled, BuiltIn: b.BuiltIn,
					Permission: b.Permission, Requires: append([]string{}, b.Requires...), Active: b.Active, Assigned: b.Assigned})
			}
			group.Pages = append(group.Pages, page)
		}
		tree.Groups = append(tree.Groups, group)
	}
	return tree
}

func Response(ctx context.Context, in *pb.MenuTree, err error) (*types.MenuTreeResponse, error) {
	if err != nil {
		return nil, err
	}
	return &types.MenuTreeResponse{Message: "ok", Data: Tree(in), TraceId: trace.TraceIDFromContext(ctx)}, nil
}
