package volt

import (
	"context"
	"database/sql"
	"testing"

	"dbent"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// TestShutdownHandlerWithoutRedis: with Redis off (REDIS_STATUS=false) the
// kernel has no Redis client, and shutting down must close the database and
// return instead of panicking on the missing client.
func TestShutdownHandlerWithoutRedis(t *testing.T) {
	// sql.Open does not connect, so no database is needed.
	db, err := sql.Open("pgx", "host=127.0.0.1 port=1 dbname=none sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	saved := kernel
	t.Cleanup(func() { kernel = saved })
	kernel = &Kernel{EntDB: dbent.New(db, false)}

	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("ShutdownHandler panicked: %v", r)
		}
	}()
	if err := ShutdownHandler(context.Background()); err != nil {
		t.Fatalf("ShutdownHandler: %v", err)
	}
	if err := db.PingContext(context.Background()); err == nil || err.Error() != "sql: database is closed" {
		t.Fatalf("database not closed: %v", err)
	}
}
