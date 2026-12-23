// Package resources contains server-enforced permission keys and the published Vue component and icon names.
package resources

import (
	_ "embed"
	"encoding/json"
)

const (
	ScheduleRun           = "system.schedule.run"
	ScheduleDelete        = "system.schedule.delete"
	ScheduleUpdate        = "system.schedule.update"
	ScheduleCreate        = "system.schedule.create"
	ScheduleRead          = "system.schedule.read"
	MenuCreate            = "system.menu.create"
	MenuDelete            = "system.menu.delete"
	MenuManage            = "system.menu.manage"
	MenuRead              = "system.menu.read"
	MenuUpdate            = "system.menu.update"
	FileRead              = "system.file.read"
	FileUpload            = "system.file.upload"
	FileDelete            = "system.file.delete"
	TaskRead              = "system.task.read"
	TaskExport            = "system.task.export"
	TaskRetry             = "system.task.retry"
	DictionaryRead        = "system.dictionary.read"
	DictionaryCreate      = "system.dictionary.create"
	DictionaryUpdate      = "system.dictionary.update"
	DictionaryDelete      = "system.dictionary.delete"
	SettingRead           = "system.setting.read"
	SettingCreate         = "system.setting.create"
	SettingUpdate         = "system.setting.update"
	SettingMemberRate     = "system.setting.member_rate"
	SettingAuditRetention = "system.setting.audit_retention"
	SettingDelete         = "system.setting.delete"

	UserRead       = "system.user.read"
	UserCreate     = "system.user.create"
	UserUpdate     = "system.user.update"
	UserAssignRole = "system.user.assign_role"
	RoleRead       = "system.role.read"
	RoleCreate     = "system.role.create"
	RoleUpdate     = "system.role.update"
	RoleGrant      = "system.role.grant"
	RoleDelete     = "system.role.delete"
	AuditRead      = "system.audit.read"
	SuperRole      = "super_admin"
)

//go:embed casbin_model.conf
var CasbinModel string

//go:embed components.generated.json
var components []byte

//go:embed icons.generated.json
var icons []byte

func Components() (map[string]bool, error) { return manifest(components) }
func Icons() (map[string]bool, error)      { return manifest(icons) }

func manifest(data []byte) (map[string]bool, error) {
	var names []string
	if err := json.Unmarshal(data, &names); err != nil {
		return nil, err
	}
	result := make(map[string]bool, len(names))
	for _, name := range names {
		result[name] = true
	}
	return result, nil
}
