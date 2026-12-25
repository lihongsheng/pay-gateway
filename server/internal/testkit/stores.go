// Package testkit supplies isolated stores for integration and repository tests.
// Do not import it from application code.
package testkit

import (
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// MySQL runs GORM's MySQL dialect on a mock database/sql connection.
// SQL expectations run in order and are always checked, including after t.Fatal.
func MySQL(t testing.TB) (*gorm.DB, sqlmock.Sqlmock) {
	t.Helper()
	conn, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("unmet MySQL expectations: %v", err)
		}
		mock.ExpectClose()
		if err := conn.Close(); err != nil {
			t.Errorf("close MySQL mock: %v", err)
		}
	})
	db, err := gorm.Open(mysql.New(mysql.Config{Conn: conn, SkipInitializeWithVersion: true}), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	return db, mock
}

// Redis starts a fresh in-memory server. Use FastForward for deterministic TTL tests.
func Redis(t testing.TB) (*redis.Client, *miniredis.Miniredis) {
	t.Helper()
	server := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: server.Addr(), MaxRetries: -1, DisableIdentity: true})
	t.Cleanup(func() {
		if err := client.Close(); err != nil {
			t.Errorf("close Redis mock: %v", err)
		}
	})
	return client, server
}
