package jobs

import (
	"testing"
	"time"
)

func TestCSVFormulaNeutralization(t *testing.T) {
	for _, value := range []string{"=1+1", "+SUM(A1)", "-1+2", "@SUM(A1)", "  =cmd", "\tvalue", "\rvalue"} {
		if got := CSVCell(value); got != "'"+value {
			t.Errorf("unsafe cell %q", got)
		}
	}
	if CSVCell("正常文本") != "正常文本" {
		t.Fatal("ordinary text changed")
	}
}

func TestNextUsesServiceTimezone(t *testing.T) {
	now := time.Date(2026, 3, 1, 15, 59, 57, 0, time.UTC)
	next, err := Next("0 0 * * *", now, time.FixedZone("UTC+8", 8*3600))
	if err != nil || !next.Equal(now.Add(3*time.Second)) || next.Location() != time.UTC {
		t.Fatal(next, err)
	}
	for _, expr := range []string{"@every 10s", "TZ=UTC 2 3 * * *", "0 0 1 * * *", "*/0 1 * * *", "0 0 31 2 *", "60 * * * *", "* * * * *\n"} {
		if _, err := Next(expr, now, time.UTC); err == nil {
			t.Error("accepted invalid schedule", expr)
		}
	}
}
