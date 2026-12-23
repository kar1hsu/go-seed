package model

import (
	"errors"
	"strconv"

	"github.com/kar1hsu/go-seed/services/system/resources"
)

const (
	MemberLoginRate    = "member.login_per_minute"
	MemberRegisterRate = "member.register_per_minute"
	AuditRetention     = "audit.retention_days"
)

// SettingRule describes an always-enabled integer owned by the application.
// The database stores its current value, never its editable bounds or permissions.
type SettingRule struct {
	Min, Max   int
	Permission string
}

func RuntimeRule(code string) (SettingRule, bool) {
	switch code {
	case MemberLoginRate, MemberRegisterRate:
		return SettingRule{1, 10000, resources.SettingMemberRate}, true
	case AuditRetention:
		return SettingRule{0, 3650, resources.SettingAuditRetention}, true
	}
	return SettingRule{}, false
}

func (r SettingRule) Parse(raw string) (int, error) {
	n, err := strconv.Atoi(raw)
	if err != nil || n < r.Min || n > r.Max || strconv.Itoa(n) != raw {
		return 0, errors.New("invalid runtime setting value")
	}
	return n, nil
}

func (s Setting) RuntimeValue() (int, error) {
	rule, ok := RuntimeRule(s.Code)
	if !ok || !s.Enabled || s.Type != "integer" || s.DictionaryCode != nil {
		return 0, errors.New("invalid runtime setting")
	}
	return rule.Parse(s.Value)
}
