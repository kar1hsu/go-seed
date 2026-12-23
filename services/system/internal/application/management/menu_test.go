package management

import (
	"testing"

	"github.com/kar1hsu/go-seed/services/system/internal/authorization"
	"github.com/kar1hsu/go-seed/services/system/internal/model"
	"github.com/kar1hsu/go-seed/services/system/resources"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestMenuValidation(t *testing.T) {
	icons, err := resources.Icons()
	if err != nil {
		t.Fatal(err)
	}
	s := &Service{icons: icons, components: map[string]bool{"reports/ReportPage": true}}
	nodes := []model.Menu{
		{ID: 1, Kind: model.Directory, Enabled: true},
		{ID: 2, Kind: model.Page, ParentID: 1, Path: "/existing", Permission: "reports.list.read", Enabled: true},
	}
	valid := MenuInput{Kind: model.Page, ParentID: 1, Title: "Report", Path: "/reports/weekly", Component: "reports/ReportPage", Icon: "DataBoard", Permission: "reports.weekly.read", Enabled: true}
	for _, tc := range []struct {
		name   string
		change func(*MenuInput)
		code   codes.Code
	}{
		{"valid", func(in *MenuInput) {}, codes.OK},
		{"external", func(in *MenuInput) { in.Path = "https://example.org" }, codes.InvalidArgument},
		{"relative", func(in *MenuInput) { in.Path = "/foo/../bar" }, codes.InvalidArgument},
		{"reserved", func(in *MenuInput) { in.Path = "/Login" }, codes.InvalidArgument},
		{"query", func(in *MenuInput) { in.Path = "/admin?redirect=1" }, codes.InvalidArgument},
		{"bad parent", func(in *MenuInput) { in.ParentID = 2 }, codes.InvalidArgument},
		{"missing permission", func(in *MenuInput) { in.Permission = "" }, codes.InvalidArgument},
		{"invalid permission", func(in *MenuInput) { in.Permission = "reports.*" }, codes.InvalidArgument},
		{"missing view", func(in *MenuInput) { in.Component = "auth/pages/LoginPage" }, codes.InvalidArgument},
		{"duplicate path", func(in *MenuInput) { in.Path = "/EXISTING" }, codes.AlreadyExists},
		{"duplicate permission", func(in *MenuInput) { in.Permission = "reports.list.read" }, codes.AlreadyExists},
		{"invalid sort", func(in *MenuInput) { in.Sort = -1 }, codes.InvalidArgument},
		{"library icon", func(in *MenuInput) { in.Icon = "WalletFilled" }, codes.OK},
		{"unknown icon", func(in *MenuInput) { in.Icon = "UnlistedIcon" }, codes.InvalidArgument},
		{"case sensitive icon", func(in *MenuInput) { in.Icon = "databoard" }, codes.InvalidArgument},
		{"icon", func(in *MenuInput) { in.Icon = "<script>" }, codes.InvalidArgument},
		{"type", func(in *MenuInput) { in.Kind = "link" }, codes.InvalidArgument},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input := valid
			tc.change(&input)
			if err := s.validateMenu(nodes, model.Menu{}, input, &authorization.Access{}); status.Code(err) != tc.code {
				t.Fatalf("got %v want %v", err, tc.code)
			}
		})
	}
}

func TestMenuDependenciesAndNavigation(t *testing.T) {
	nodes := []model.Menu{
		{ID: 1, Kind: model.Directory, Enabled: true},
		{ID: 2, Kind: model.Page, ParentID: 1, Enabled: true, BuiltIn: true, Component: "reports/ListPage", Path: "/reports", Permission: "reports.list.read"},
		{ID: 3, Kind: model.Button, ParentID: 2, Enabled: true, Permission: "reports.list.export"},
		{ID: 4, Kind: model.Page, ParentID: 1, Enabled: true, Component: "reports/ListPage", Path: "/copy", Permission: "reports.copy.read"},
	}
	if err := model.ResolveMenus(nodes, nil, []model.RoleMenu{{RoleID: 2, MenuID: 3}}); err != nil {
		t.Fatal(err)
	}
	if !nodes[2].Assigned || len(nodes[2].Requires) != 1 || nodes[2].Requires[0] != nodes[1].Permission || len(nodes[3].Requires) != 1 || nodes[3].Requires[0] != nodes[1].Permission {
		t.Fatal("missing page dependency")
	}
	tree := model.Tree(nodes, 1, func(code string) bool { return code == nodes[1].Permission })
	if len(tree.Groups) != 1 || len(tree.Groups[0].Pages) != 1 || len(tree.Groups[0].Pages[0].Buttons) != 0 {
		t.Fatal("unauthorized navigation or management fields exposed")
	}
	nodes[1].Enabled = false
	if err := model.ResolveMenus(nodes, nil, nil); err != nil || nodes[2].Active || nodes[3].Active {
		t.Fatalf("inactive page did not disable buttons and aliases: %v", err)
	}
	if err := model.ResolveMenus(nodes, []model.MenuDependency{{MenuID: 2, RequiredID: 3}}, nil); err == nil {
		t.Fatal("dependency cycle accepted")
	}
	if err := model.ResolveMenus(nodes, nil, []model.RoleMenu{{MenuID: 42}}); err == nil {
		t.Fatal("orphan grant accepted")
	}
}
