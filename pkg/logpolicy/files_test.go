package logpolicy

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/zeromicro/go-zero/core/logx"
)

func TestLimits(t *testing.T) {
	for _, k := range []string{"LOG_MAX_SIZE_MB", "LOG_MAX_BACKUPS", "LOG_KEEP_DAYS"} {
		t.Setenv(k, "")
		if err := os.Unsetenv(k); err != nil {
			t.Fatal(err)
		}
	}
	c := logx.LogConf{Mode: "file", Path: t.TempDir()}
	stop, err := Configure(&c)
	if err != nil {
		t.Fatal(err)
	}
	stop()
	if c.Rotation != "size" || c.MaxSize != 20 || c.MaxBackups != 4 ||
		!archive.MatchString("access-"+time.Now().Format(c.FileTimeFormat)+".log") {
		t.Fatalf("unexpected rotation settings: %+v", c)
	}
	for k, over := range map[string]string{"LOG_MAX_SIZE_MB": "10241", "LOG_MAX_BACKUPS": "1001", "LOG_KEEP_DAYS": "3651"} {
		for _, bad := range []string{"", "0", "-1", "012", "2.5", over} {
			t.Setenv(k, bad)
			if stop, err := Configure(&c); err == nil {
				stop()
				t.Fatalf("accepted %s=%q", k, bad)
			}
		}
		t.Setenv(k, "1")
	}
}

func TestCleanupRequiresARealLogDirectory(t *testing.T) {
	for _, c := range []logx.LogConf{{Mode: "file"}, {Mode: "volume", Path: t.TempDir()}} {
		if stop, err := Configure(&c); err == nil {
			stop()
			t.Fatal("accepted incomplete log path")
		}
	}
	dir := t.TempDir()
	name := filepath.Join(dir, "access-20250101-010101.100.log")
	if err := os.WriteFile(name, nil, 0600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "worker")
	if err := os.Symlink(dir, link); err != nil {
		t.Skipf("cannot create directory symlink: %v", err)
	}
	if err := pruneArchives(link, true, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(name); err != nil {
		t.Fatalf("cleanup followed a directory symlink: %v", err)
	}
}

func TestQuietReplicasExpireArchivesByLastWrite(t *testing.T) {
	t.Setenv("LOG_MAX_SIZE_MB", "2")
	t.Setenv("LOG_MAX_BACKUPS", "3")
	t.Setenv("LOG_KEEP_DAYS", "1")
	root := filepath.Join(t.TempDir(), "worker")
	old := time.Now().Add(-48 * time.Hour)
	files := map[string]bool{
		"previous/access-20250101-010101.100.log":       true,
		"current/slow-20250101-010101.100000001.log.gz": true,
		"current/access.log":                            false,
		"current/access-custom.log":                     false,
		"current/nested/stat-20250101-010101.100.log":   false,
		"current/error-20250101-010101.100.log":         false,
	}
	for name := range files {
		file := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, nil, 0600); err != nil {
			t.Fatal(err)
		}
		// A recently rotated archive can have a very old name.
		if name != "current/error-20250101-010101.100.log" {
			if err := os.Chtimes(file, old, old); err != nil {
				t.Fatal(err)
			}
		}
	}
	c := logx.LogConf{Mode: "file", ServiceName: "worker", Path: filepath.Join(root, "current")}
	stop, err := Configure(&c)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	if c.MaxSize != 2 || c.MaxBackups != 3 || c.KeepDays != 0 {
		t.Fatalf("logx should enforce size and count only: %+v", c)
	}
	for name, expired := range files {
		if _, err := os.Stat(filepath.Join(root, name)); (expired && !os.IsNotExist(err)) || (!expired && err != nil) {
			t.Errorf("file %s: expired=%t, stat=%v", name, expired, err)
		}
	}
}
