package model

import "strconv"

const (
	MemberLoginRate    = "member_login_per_minute"
	MemberRegisterRate = "member_register_per_minute"
	AuditRetention     = "audit_retention_days"
)

// Integer checks the value at the point of use. Settings CRUD has no
// knowledge of which keys are consumed or what range a consumer supports.
func (s Setting) Integer(min, max int) (int, bool) {
	if !s.Enabled || s.Type != "integer" || s.DictionaryCode != nil {
		return 0, false
	}
	n, err := strconv.Atoi(s.Value)
	if err != nil || n < min || n > max || strconv.Itoa(n) != s.Value {
		return 0, false
	}
	return n, true
}
