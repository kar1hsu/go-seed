//go:build integration

// Package testdb provisions disposable databases for integration tests.
package testdb

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/kar1hsu/go-seed/pkg/dbx"
)

// MySQL creates a new schema and registers cleanup before the first DDL.
// Never read MYSQL_DATABASE here. It belongs to the running application.
func MySQL(t testing.TB) dbx.MySQLConfig {
	t.Helper()
	port, err := strconv.Atoi(os.Getenv("MYSQL_PORT"))
	if err != nil {
		t.Fatal(err)
	}
	config := dbx.MySQLConfig{Host: os.Getenv("MYSQL_HOST"), Port: port, Database: "mysql", User: "root", Password: os.Getenv("MYSQL_ROOT_PASSWORD"), MaxOpenConns: 12, MaxIdleConns: 2, ConnMaxLifetime: time.Minute}
	admin, err := dbx.OpenMigrationMySQL(config)
	if err != nil {
		t.Fatal(err)
	}
	adminPool, _ := admin.DB()
	t.Cleanup(func() { adminPool.Close() })
	suffix := make([]byte, 10)
	_, err = rand.Read(suffix)
	if err != nil {
		t.Fatal(err)
	}
	name := "system_test_" + hex.EncodeToString(suffix)
	ddl, stop := context.WithTimeout(context.Background(), 90*time.Second)
	defer stop()
	// Register cleanup before issuing DDL: a lost response can still create the fixture.
	t.Cleanup(func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()
		if err := admin.WithContext(cleanup).Exec("DROP DATABASE IF EXISTS `" + name + "`").Error; err != nil {
			t.Error(err)
		}
	})
	if err := admin.WithContext(ddl).Exec("CREATE DATABASE `" + name + "` CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci").Error; err != nil {
		t.Fatal(err)
	}
	config.Database = name
	return config
}
