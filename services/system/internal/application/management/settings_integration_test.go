//go:build integration

package management

import (
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/kar1hsu/go-seed/services/system/internal/model"
	"github.com/kar1hsu/go-seed/services/system/internal/repository"
	"github.com/kar1hsu/go-seed/services/system/resources"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"gorm.io/gorm"
)

func dictionaryInput() DictionaryInput {
	return DictionaryInput{Name: "订单状态", Enabled: true, Items: []model.DictionaryItem{{Value: "pending", Label: "待处理", Sort: 20, Enabled: true}, {Value: "done", Label: "已完成", Sort: 10, Enabled: true}}}
}
func TestSettingsCRUDPermissionsAndAudit(t *testing.T) {
	f := setup(t)
	readerID, reader := f.user(t, "settings_reader")
	role := f.role(t, "dictionary_reader", resources.DictionaryRead)
	f.assign(t, readerID, role)
	query := Query{Page: 1, PageSize: 20, Enabled: "all"}
	_, err := f.b.CreateDictionary(ctx, reader, "order_status", dictionaryInput())
	code(t, err, codes.PermissionDenied)
	_, _, err = f.b.ListSettings(ctx, reader, query)
	code(t, err, codes.PermissionDenied)
	version, err := repository.NewRBAC(f.db).Version(ctx)
	require(t, err)
	dict, err := f.a.CreateDictionary(ctx, f.root, "order_status", dictionaryInput())
	require(t, err)
	_, err = f.b.CreateDictionary(ctx, f.root, "order_status", dictionaryInput())
	code(t, err, codes.AlreadyExists)
	read, err := f.b.GetDictionary(ctx, reader, dict.Record.ID)
	require(t, err)
	if len(read.Items) != 2 || read.Items[0].Value != "done" {
		t.Fatal("items not persisted/sorted")
	}
	rows, total, err := f.b.ListDictionaries(ctx, reader, query)
	require(t, err)
	if len(rows) != 1 || total != 1 || rows[0].ItemCount != 2 {
		t.Fatal("list summary mismatch")
	}
	query.Keyword = "订单"
	rows, total, err = f.b.ListDictionaries(ctx, reader, query)
	require(t, err)
	if len(rows) != 1 || total != 1 || rows[0].ID != dict.Record.ID {
		t.Fatal("dictionary name search mismatch")
	}
	query.Keyword = "%"
	_, total, err = f.a.ListDictionaries(ctx, f.root, query)
	require(t, err)
	if total != 0 {
		t.Fatal("search wildcard was not escaped")
	}
	query.Keyword = ""
	code(t, f.a.DeleteDictionary(ctx, f.root, dict.Record.ID, Revision(dict.Record.UpdatedAt)), codes.FailedPrecondition)
	input := dictionaryInput()
	input.Enabled = false
	input.Items = input.Items[:1]
	input.Items[0].Label = "等待处理"
	code(t, f.b.UpdateDictionary(ctx, reader, dict.Record.ID, input, Revision(dict.Record.UpdatedAt)), codes.PermissionDenied)
	require(t, f.a.UpdateDictionary(ctx, f.root, dict.Record.ID, input, Revision(dict.Record.UpdatedAt)))
	code(t, f.b.UpdateDictionary(ctx, f.root, dict.Record.ID, input, Revision(dict.Record.UpdatedAt)), codes.Aborted)
	dict, err = f.a.GetDictionary(ctx, f.root, dict.Record.ID)
	require(t, err)
	if len(dict.Items) != 1 || dict.Items[0].Label != "等待处理" {
		t.Fatal("item replacement lost")
	}
	require(t, f.b.DeleteDictionary(ctx, f.root, dict.Record.ID, Revision(dict.Record.UpdatedAt)))
	_, err = f.a.GetDictionary(ctx, f.root, dict.Record.ID)
	code(t, err, codes.NotFound)
	var remaining int64
	require(t, f.db.Model(&model.DictionaryItem{}).Where("dictionary_id = ?", dict.Record.ID).Count(&remaining).Error)
	if remaining != 0 {
		t.Fatal("orphan dictionary items")
	}
	setting, err := f.a.CreateSetting(ctx, f.root, "page_limit", "integer", SettingInput{Name: "每页数量", Value: "20", Enabled: true})
	require(t, err)
	_, err = f.b.CreateSetting(ctx, f.root, "page_limit", "integer", SettingInput{Name: "重复", Value: "20"})
	code(t, err, codes.AlreadyExists)
	code(t, f.b.UpdateSetting(ctx, f.root, setting.ID, SettingInput{Name: "数量", Value: "wrong"}, Revision(setting.UpdatedAt)), codes.InvalidArgument)
	code(t, f.b.DeleteSetting(ctx, f.root, setting.ID, Revision(setting.UpdatedAt)), codes.FailedPrecondition)
	require(t, f.b.UpdateSetting(ctx, f.root, setting.ID, SettingInput{Name: "每页数量", Value: "50", Enabled: false}, Revision(setting.UpdatedAt)))
	query.Keyword = setting.Code
	list, total, err := f.a.ListSettings(ctx, f.root, query)
	require(t, err)
	if len(list) != 1 || total != 1 || list[0].Value != "50" || list[0].Type != "integer" {
		t.Fatal("setting update mismatch")
	}
	code(t, f.b.DeleteSetting(ctx, f.root, setting.ID, Revision(setting.UpdatedAt)), codes.Aborted)
	require(t, f.b.DeleteSetting(ctx, f.root, setting.ID, Revision(list[0].UpdatedAt)))
	after, err := repository.NewRBAC(f.db).Version(ctx)
	require(t, err)
	if after != version {
		t.Fatal("ordinary settings must not rebuild policies")
	}
	var logs []model.AuditLog
	require(t, f.db.Where("target_type IN ?", []string{"dictionary", "setting"}).Order("id").Find(&logs).Error)
	if len(logs) != 6 {
		t.Fatalf("audit mutations: %d", len(logs))
	}
	if !strings.Contains(logs[1].ChangesJSON, "等待处理") || !strings.Contains(logs[4].ChangesJSON, "50") {
		t.Fatal("audit snapshots missing")
	}
	for _, log := range logs {
		if log.ActorID != f.rootID {
			t.Fatal("wrong audit actor")
		}
	}
	f.assign(t, readerID)
	_, _, err = f.b.ListDictionaries(ctx, reader, query)
	code(t, err, codes.PermissionDenied)
}
func TestSettingKeywordSearch(t *testing.T) {
	f := setup(t)
	active, err := f.a.CreateSetting(ctx, f.root, "feature_boolean_flag", "boolean", SettingInput{Name: "布尔开关", Value: "true", Enabled: true})
	require(t, err)
	_, err = f.a.CreateSetting(ctx, f.root, "feature_booleanxflag", "boolean", SettingInput{Name: "备用开关", Value: "false"})
	require(t, err)
	for _, tt := range []struct {
		keyword, enabled string
		wantActive       bool
	}{
		{"布尔", "all", true},
		{"布尔", "disabled", false},
		{"开关", "enabled", true},
		{"boolean_flag", "all", true},
		{"BOOLEAN_FLAG", "all", false},
		{"%", "all", false},
	} {
		t.Run(tt.keyword+"/"+tt.enabled, func(t *testing.T) {
			rows, total, err := f.a.ListSettings(ctx, f.root, Query{Page: 1, PageSize: 20, Keyword: tt.keyword, Enabled: tt.enabled})
			require(t, err)
			if tt.wantActive {
				if total != 1 || len(rows) != 1 || rows[0].ID != active.ID {
					t.Errorf("expected only setting %d, got %d rows (total %d)", active.ID, len(rows), total)
				}
			} else if total != 0 || len(rows) != 0 {
				t.Errorf("expected empty result, got %d rows (total %d)", len(rows), total)
			}
		})
	}
}

func TestSettingsConcurrentRevisionAndAuditRollback(t *testing.T) {
	f := setup(t)
	dict, err := f.a.CreateDictionary(ctx, f.root, "order_status", dictionaryInput())
	require(t, err)
	in := dictionaryInput()
	in.Enabled = false
	var wg sync.WaitGroup
	results := make(chan error, 2)
	for _, service := range []*Service{f.a, f.b} {
		wg.Add(1)
		go func(s *Service) {
			defer wg.Done()
			results <- s.UpdateDictionary(ctx, f.root, dict.Record.ID, in, Revision(dict.Record.UpdatedAt))
		}(service)
	}
	wg.Wait()
	close(results)
	counts := map[codes.Code]int{}
	for err := range results {
		counts[status.Code(err)]++
	}
	if counts[codes.OK] != 1 || counts[codes.Aborted] != 1 {
		t.Fatalf("concurrent writes: %v", counts)
	}
	current, err := f.a.GetDictionary(ctx, f.root, dict.Record.ID)
	require(t, err)
	setting, err := f.a.CreateSetting(ctx, f.root, "site_title", "text", SettingInput{Name: "站点", Value: "GoSeed", Enabled: false})
	require(t, err)
	// Force the last write to fail: parents, children, values and deletions must all roll back.
	callback := "test:settings_audit_failure"
	require(t, f.db.Callback().Create().Before("gorm:create").Register(callback, func(tx *gorm.DB) {
		if tx.Statement.Table == "audit_logs" {
			tx.AddError(errors.New("injected audit failure"))
		}
	}))
	t.Cleanup(func() { f.db.Callback().Create().Remove(callback) })
	broken := dictionaryInput()
	broken.Items = broken.Items[:1]
	broken.Name = "should rollback"
	code(t, f.b.UpdateDictionary(ctx, f.root, current.Record.ID, broken, Revision(current.Record.UpdatedAt)), codes.Unavailable)
	code(t, f.b.DeleteDictionary(ctx, f.root, current.Record.ID, Revision(current.Record.UpdatedAt)), codes.Unavailable)
	_, err = f.b.CreateDictionary(ctx, f.root, "failed_create", dictionaryInput())
	code(t, err, codes.Unavailable)
	code(t, f.b.UpdateSetting(ctx, f.root, setting.ID, SettingInput{Name: "changed", Value: "new"}, Revision(setting.UpdatedAt)), codes.Unavailable)
	code(t, f.b.DeleteSetting(ctx, f.root, setting.ID, Revision(setting.UpdatedAt)), codes.Unavailable)
	_, err = f.b.CreateSetting(ctx, f.root, "failed_setting", "boolean", SettingInput{Name: "failed", Value: "true"})
	code(t, err, codes.Unavailable)
	unchanged, err := f.a.GetDictionary(ctx, f.root, current.Record.ID)
	require(t, err)
	if unchanged.Record.Name != current.Record.Name || len(unchanged.Items) != 2 || Revision(unchanged.Record.UpdatedAt) != Revision(current.Record.UpdatedAt) {
		t.Fatal("dictionary audit failure did not roll back")
	}
	list, total, err := f.a.ListSettings(ctx, f.root, Query{Page: 1, PageSize: 20, Enabled: "all", Keyword: "site_title"})
	require(t, err)
	if total != 1 || list[0].Value != "GoSeed" || list[0].Name != "站点" {
		t.Fatal("setting audit failure did not roll back")
	}
	_, total, err = f.a.ListDictionaries(ctx, f.root, Query{Page: 1, PageSize: 20, Enabled: "all"})
	require(t, err)
	if total != 1 {
		t.Fatal("failed create persisted")
	}
}

func TestSettingDictionaryReferences(t *testing.T) {
	f := setup(t)
	input := dictionaryInput()
	input.Items = append(input.Items, model.DictionaryItem{Value: "off", Label: "已停用"})
	d, err := f.a.CreateDictionary(ctx, f.root, "order_status", input)
	require(t, err)
	other := dictionaryInput()
	other.Enabled = false
	disabled, err := f.a.CreateDictionary(ctx, f.root, "disabled", other)
	require(t, err)
	create := func(raw, key, value string) (*model.Setting, error) {
		return f.a.CreateSetting(ctx, raw, "order_initial", "dictionary", SettingInput{
			Name: "初始状态", DictionaryCode: key, Value: value, Enabled: true,
		})
	}
	for _, tc := range [][2]string{{"missing", "pending"}, {"disabled", "pending"}, {"order_status", "off"}, {"order_status", "Pending"}, {"order_status", "missing"}} {
		_, err = create(f.root, tc[0], tc[1])
		code(t, err, codes.InvalidArgument)
	}
	id, editor := f.user(t, "setting_editor")
	role := f.role(t, "setting_only", resources.SettingRead, resources.SettingCreate, resources.SettingUpdate)
	f.assign(t, id, role)
	_, err = create(editor, d.Record.Code, "pending")
	code(t, err, codes.PermissionDenied)

	s, err := create(f.root, d.Record.Code, "pending")
	require(t, err)
	if s.DictionaryCode == nil || *s.DictionaryCode != d.Record.Code || s.ValueLabel != "待处理" || s.DictionaryName != input.Name {
		t.Fatalf("create binding: %+v", s)
	}
	revision := Revision(d.Record.UpdatedAt)
	for _, change := range []string{"dictionary", "disable", "remove", "rename"} {
		next := dictionaryInput()
		switch change {
		case "dictionary":
			next.Enabled = false
		case "disable":
			next.Items[0].Enabled = false
		case "remove":
			next.Items = next.Items[1:]
		case "rename":
			next.Items[0].Value = "new"
		}
		code(t, f.b.UpdateDictionary(ctx, f.root, d.Record.ID, next, revision), codes.FailedPrecondition)
	}
	input.Name = "流程状态"
	input.Items[0].Label = "等待处理"
	input.Items[0].Sort = 7
	require(t, f.b.UpdateDictionary(ctx, f.root, d.Record.ID, input, revision))
	q := Query{Page: 1, PageSize: 10, Enabled: "all", Keyword: "初始"}
	read := func(raw string) model.Setting {
		t.Helper()
		rows, total, err := f.a.ListSettings(ctx, raw, q)
		require(t, err)
		if len(rows) != 1 || total != 1 || rows[0].ID != s.ID || rows[0].DictionaryCode == nil {
			t.Fatal("missing dictionary reference")
		}
		return rows[0]
	}
	if got := read(f.root); got.Value != "pending" || got.ValueLabel != "等待处理" || got.DictionaryName != "流程状态" || Revision(got.UpdatedAt) != Revision(s.UpdatedAt) {
		t.Fatalf("labels should resolve without modifying the setting: %+v", got)
	}
	if got := read(editor); got.Value != "pending" || got.ValueLabel != "" || got.DictionaryName != "" {
		t.Fatal("unexpected dictionary label exposure")
	}
	update := SettingInput{Name: s.Name, Value: "done", DictionaryCode: d.Record.Code}
	code(t, f.a.UpdateSetting(ctx, editor, s.ID, update, Revision(s.UpdatedAt)), codes.PermissionDenied)
	update.DictionaryCode = disabled.Record.Code
	code(t, f.a.UpdateSetting(ctx, f.root, s.ID, update, Revision(s.UpdatedAt)), codes.InvalidArgument)
	other.Enabled = true
	require(t, f.a.UpdateDictionary(ctx, f.root, disabled.Record.ID, other, Revision(disabled.Record.UpdatedAt)))
	require(t, f.b.UpdateSetting(ctx, f.root, s.ID, update, Revision(s.UpdatedAt)))
	changed := read(f.root)
	if changed.Enabled || *changed.DictionaryCode != "disabled" || changed.ValueLabel != "已完成" {
		t.Fatalf("failed to rebind: %+v", changed)
	}
	var log model.AuditLog
	require(t, f.db.Where("target_key = ? AND action = ?", s.Code, resources.SettingUpdate).First(&log).Error)
	if !strings.Contains(log.ChangesJSON, "dictionaryCode") || !strings.Contains(log.ChangesJSON, "order_status") || !strings.Contains(log.ChangesJSON, "disabled") {
		t.Fatal("dictionary binding not audited")
	}
	// Disabled settings are still references. A value must not silently disappear.
	next, err := f.a.GetDictionary(ctx, f.root, disabled.Record.ID)
	require(t, err)
	other.Enabled = false
	code(t, f.b.UpdateDictionary(ctx, f.root, disabled.Record.ID, other, Revision(next.Record.UpdatedAt)), codes.FailedPrecondition)
	require(t, f.b.DeleteSetting(ctx, f.root, s.ID, Revision(changed.UpdatedAt)))
	require(t, f.b.UpdateDictionary(ctx, f.root, disabled.Record.ID, other, Revision(next.Record.UpdatedAt)))
	next, err = f.a.GetDictionary(ctx, f.root, disabled.Record.ID)
	require(t, err)
	require(t, f.a.DeleteDictionary(ctx, f.root, disabled.Record.ID, Revision(next.Record.UpdatedAt)))
}

func TestSettingDictionaryConcurrentDisableAndBind(t *testing.T) {
	f := setup(t)
	d, err := f.a.CreateDictionary(ctx, f.root, "race_options", dictionaryInput())
	require(t, err)
	start := make(chan struct{})
	created := make(chan error, 1)
	go func() {
		<-start
		_, err := f.a.CreateSetting(ctx, f.root, "race_setting", "dictionary", SettingInput{Name: "状态", Enabled: true, DictionaryCode: d.Record.Code, Value: "pending"})
		created <- err
	}()
	next := dictionaryInput()
	next.Items[0].Enabled = false
	close(start)
	disabled := f.b.UpdateDictionary(ctx, f.root, d.Record.ID, next, Revision(d.Record.UpdatedAt))
	bound := <-created
	if disabled == nil {
		code(t, bound, codes.InvalidArgument)
	} else {
		require(t, bound)
		code(t, disabled, codes.FailedPrecondition)
	}
}
