package sqlite

import (
	"context"
	"testing"
)

// 0009 suma apps.log_keep_deploys y log_keep_days (la retención de logs,
// contrato §2.9) sobre una base que ya tiene apps: las que había quedan con
// 0 y 0, sin límite, como antes de la migración.
func TestAppLogRetentionMigration(t *testing.T) {
	d := openAt(t, 8)
	app := seedApp(t, d)

	if err := d.Migrate(context.Background()); err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()
	var deploys, days int
	if err := d.Conn(ctx).QueryRowContext(ctx, `SELECT log_keep_deploys, log_keep_days FROM apps WHERE id = ?`, app).
		Scan(&deploys, &days); err != nil {
		t.Fatal(err)
	}
	if deploys != 0 || days != 0 {
		t.Fatalf("una app que ya estaba quedó con log_keep_deploys=%d log_keep_days=%d, esperaba 0 y 0", deploys, days)
	}
}

// Los límites de las dos columnas: deploys entre 0 y 100, días entre 0 y 365,
// nunca NULL.
func TestAppLogRetentionColumns(t *testing.T) {
	d := newTestDB(t)
	app := seedApp(t, d)
	mustExec(t, d, `UPDATE apps SET log_keep_deploys = 100, log_keep_days = 365 WHERE id = ?`, app)
	mustExec(t, d, `UPDATE apps SET log_keep_deploys = 0, log_keep_days = 0 WHERE id = ?`, app)
	mustFail(t, d, "log_keep_deploys 101", `UPDATE apps SET log_keep_deploys = 101 WHERE id = ?`, app)
	mustFail(t, d, "log_keep_deploys -1", `UPDATE apps SET log_keep_deploys = -1 WHERE id = ?`, app)
	mustFail(t, d, "log_keep_deploys NULL", `UPDATE apps SET log_keep_deploys = NULL WHERE id = ?`, app)
	mustFail(t, d, "log_keep_days 366", `UPDATE apps SET log_keep_days = 366 WHERE id = ?`, app)
	mustFail(t, d, "log_keep_days -1", `UPDATE apps SET log_keep_days = -1 WHERE id = ?`, app)
	mustFail(t, d, "log_keep_days NULL", `UPDATE apps SET log_keep_days = NULL WHERE id = ?`, app)
}
