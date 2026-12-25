// runtime verifies the actual final service image without external services.
// It deliberately does not embed time/tzdata: the image must provide it.
package main

import (
	"bytes"
	"crypto/x509"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

func check() error {
	if os.Getuid() != 65532 || os.Getgid() != 65532 {
		return fmt.Errorf("unexpected runtime identity: %d:%d", os.Getuid(), os.Getgid())
	}
	for _, name := range []string{"/bin/sh", "/bin/bash", "/usr/bin/apt-get", "/usr/local/go/bin/go"} {
		if _, err := os.Stat(name); !os.IsNotExist(err) {
			return fmt.Errorf("unexpected runtime tool: %s (%v)", name, err)
		}
	}
	certs, err := x509.SystemCertPool()
	if err != nil {
		return err
	}
	if len(certs.Subjects()) == 0 {
		return fmt.Errorf("missing CA roots")
	}
	expected := map[string]string{
		"Asia/Shanghai":    "20261031 +0800",
		"UTC":              "20261030 +0000",
		"America/New_York": "20261030 -0400",
	}
	zone, err := time.LoadLocation(os.Getenv("TZ"))
	if err != nil {
		return err
	}
	moment := time.Date(2026, 10, 30, 16, 5, 0, 0, time.UTC)
	if want, ok := expected[zone.String()]; !ok || moment.In(zone).Format("20060102 -0700") != want || moment.In(time.Local).Format("20060102 -0700") != want {
		return fmt.Errorf("unexpected configured/local timezone: %s/%s", zone, time.Local)
	}
	dir, err := os.MkdirTemp("/app/data/files", ".runtime-check-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	file := filepath.Join(dir, "sample.txt")
	if err = os.WriteFile(file, []byte("upload-volume-check"), 0600); err != nil {
		return err
	}
	data, err := os.ReadFile(file)
	if err != nil || string(data) != "upload-volume-check" {
		return fmt.Errorf("file readback failed: %v", err)
	}
	if len(os.Args) != 2 {
		return fmt.Errorf("expected relative config path")
	}
	config := filepath.Join("/app", os.Args[1])
	if err := filepath.WalkDir("/app", func(path string, d os.DirEntry, err error) error {
		if err == nil && filepath.Ext(path) == ".yaml" && path != config {
			return fmt.Errorf("unrelated config: %s", path)
		}
		return err
	}); err != nil {
		return err
	}
	if info, err := os.Stat(config); err != nil || !info.Mode().IsRegular() {
		return fmt.Errorf("missing service config: %s", config)
	}
	binaries := []string{"server", "probe"}
	for _, domain := range []string{"system", "member"} {
		command := domain + "ctl"
		if filepath.Dir(config) == "/app/services/"+domain+"/rpc/etc" {
			binaries = append(binaries, command)
		} else if _, err := os.Stat("/app/" + command); !os.IsNotExist(err) {
			return fmt.Errorf("unrelated command: %s", command)
		}
	}
	for _, binary := range binaries {
		out, err := exec.Command("/app/"+binary, "-h").CombinedOutput()
		if err != nil {
			return fmt.Errorf("cannot execute %s without shell: %w (%s)", binary, err, out)
		}
		if binary == "probe" {
			rpc := filepath.Base(filepath.Dir(filepath.Dir(config))) == "rpc"
			if !bytes.Contains(out, []byte("-http ")) || bytes.Contains(out, []byte("-rpc ")) != rpc {
				return fmt.Errorf("wrong probe for %s: %s", config, out)
			}
		}
	}
	fmt.Printf("PASS %s %s: isolated config and commands, nonroot, shellless, CA roots, writable fresh volume\n", config, zone)
	return nil
}

func main() {
	if err := check(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
