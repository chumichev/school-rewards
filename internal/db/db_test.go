package db

import (
	"path/filepath"
	"testing"
)

func TestOpenMigratesAndAuditIsAppendOnly(t *testing.T) {
	d, err := Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if _, err := d.Exec(`INSERT INTO audit_log(at, entity, action) VALUES ('2026-01-01T00:00:00Z','grade','create')`); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec(`UPDATE audit_log SET entity='x'`); err == nil {
		t.Fatal("expected update to be refused")
	}
	if _, err := d.Exec(`DELETE FROM audit_log`); err == nil {
		t.Fatal("expected delete to be refused")
	}
	// Running migrations twice is a no-op.
	if err := Migrate(t.Context(), d); err != nil {
		t.Fatal(err)
	}
}
