// Package logpolicy configures file rotation for GoSeed services.
package logpolicy

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"time"

	"github.com/zeromicro/go-zero/core/logx"
)

// Accept both the original millisecond names and new nanosecond names.
var archive = regexp.MustCompile(`^(access|error|severe|slow|stat)-[0-9]{8}-[0-9]{6}\.[0-9]{3}([0-9]{6})?\.log(\.gz)?$`)

// Configure runs before the process-wide logx writer is initialized.
func Configure(c *logx.LogConf) (func(), error) {
	if c.Mode != "file" && c.Mode != "volume" {
		return func() {}, nil
	}
	// Refuse an incomplete path before a cleanup could target the working directory.
	if c.Path == "" {
		return nil, logx.ErrLogPathNotSet
	}
	if c.Mode == "volume" && c.ServiceName == "" {
		return nil, logx.ErrLogServiceNameNotSet
	}
	for _, option := range []struct {
		key             string
		dst             *int
		fallback, limit int
	}{
		{"LOG_MAX_SIZE_MB", &c.MaxSize, 20, 10240},
		{"LOG_MAX_BACKUPS", &c.MaxBackups, 4, 1000},
		{"LOG_KEEP_DAYS", &c.KeepDays, 7, 3650},
	} {
		value, ok := os.LookupEnv(option.key)
		if !ok {
			if *option.dst == 0 {
				*option.dst = option.fallback
			}
			value = strconv.Itoa(*option.dst)
		}
		n, err := strconv.Atoi(value)
		if err != nil || n < 1 || n > option.limit || strconv.Itoa(n) != value {
			return nil, fmt.Errorf("%s must be 1..%d", option.key, option.limit)
		}
		*option.dst = n
	}
	c.Rotation = "size"
	c.FileTimeFormat = "20060102-150405.000000000"
	// logx names an archive when the active file is opened. Enforce age by
	// last write instead, even if the service is too quiet to rotate again.
	keep := time.Duration(c.KeepDays) * 24 * time.Hour
	c.KeepDays = 0
	root := filepath.Clean(c.Path)
	replicas := c.ServiceName == "worker" || c.ServiceName == "scheduler"
	if c.Mode == "volume" {
		root, replicas = filepath.Join(root, c.ServiceName), true
	} else if replicas && filepath.Base(filepath.Dir(root)) == c.ServiceName {
		root = filepath.Dir(root)
	}
	prune := func() {
		if err := pruneArchives(root, replicas, time.Now().Add(-keep)); err != nil {
			log.Printf("prune log archives: %v", err)
		}
	}
	prune()
	done := make(chan struct{})
	go func() {
		ticker := time.NewTicker(time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				prune()
			case <-done:
				return
			}
		}
	}()
	return func() { close(done) }, nil
}

// Inspect only the service directory and, for replicated services, its
// immediate hostname directories. Never follow links or remove active files.
func pruneArchives(root string, replicas bool, cutoff time.Time) error {
	dir, err := os.Lstat(root)
	if os.IsNotExist(err) || (err == nil && !dir.IsDir()) {
		return nil
	}
	if err != nil {
		return err
	}
	entries, err := os.ReadDir(root)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, entry := range entries {
		path := filepath.Join(root, entry.Name())
		if replicas && entry.IsDir() {
			if err := pruneArchives(path, false, cutoff); err != nil {
				return err
			}
			continue
		}
		if !entry.Type().IsRegular() || !archive.MatchString(entry.Name()) {
			continue
		}
		info, err := entry.Info()
		if err == nil && info.ModTime().Before(cutoff) {
			err = os.Remove(path)
		}
		// Another replica can have removed the same archive.
		if err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}
