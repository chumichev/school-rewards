package db

import (
	"database/sql"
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

// 0004 rebuilds grades to allow pass/fail values: rows, ids and the photo links that
// point at them must survive, and the old scale gets the default pass/fail amounts.
func TestPassFailMigrationKeepsData(t *testing.T) {
	ctx := t.Context()
	d, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "t.db")+"?_pragma=foreign_keys(1)&_txlock=immediate")
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if err := migrateUntil(ctx, d, "0003_payout_method.sql"); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO users(id, role, name, created_at, updated_at) VALUES (1,'admin','A','x','x'), (2,'child','K','x','x')`,
		`INSERT INTO subjects(id, name, created_at) VALUES (1,'Математика','x')`,
		`INSERT INTO work_types(id, name, created_at) VALUES (1,'Текущая','x')`,
		`INSERT INTO academic_years(id, name, start_date, end_date, created_at) VALUES (1,'2026–2027','2026-09-01','2027-05-31','x')`,
		`INSERT INTO scale_versions(effective_from, amount_5, amount_4, amount_3, amount_2, amount_1, penalty_multiplier, created_at) VALUES ('2000-01-01',100,50,-50,-100,-200,1.5,'x')`,
		`INSERT INTO grades(id, child_id, subject_id, work_type_id, value, school_coef, grade_date, academic_year_id, amount, breakdown, entered_on, created_by, created_at, updated_at)
			VALUES (7,2,1,1,5,1,'2026-12-01',1,100,'{}','2026-12-01',1,'x','x')`,
		`INSERT INTO files(id, owner_id, child_id, kind, grade_id, mime, size, width, height, path, thumb_path, created_at)
			VALUES (1,1,2,'photo',7,'image/jpeg',1,1,1,'p','t','x')`,
	} {
		if _, err := d.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	if _, err := d.Exec(`UPDATE grades SET value=6 WHERE id=7`); err == nil {
		t.Fatal("old schema should refuse value 6")
	}
	if err := Migrate(ctx, d); err != nil {
		t.Fatal(err)
	}
	var link sql.NullInt64
	if err := d.QueryRow(`SELECT grade_id FROM files WHERE id=1`).Scan(&link); err != nil || link.Int64 != 7 {
		t.Fatalf("photo link lost: %v %v", link, err)
	}
	var pass, fail int
	if err := d.QueryRow(`SELECT amount_pass, amount_fail FROM scale_versions`).Scan(&pass, &fail); err != nil || pass != 50 || fail != -50 {
		t.Fatalf("scale: %d %d %v", pass, fail, err)
	}
	for v, ok := range map[int]bool{6: true, -1: true, 0: false, 7: false} {
		_, err := d.Exec(`UPDATE grades SET value=? WHERE id=7`, v)
		if (err == nil) != ok {
			t.Errorf("value %d: err=%v", v, err)
		}
	}
	var fk int
	if err := d.QueryRow(`PRAGMA foreign_keys`).Scan(&fk); err != nil || fk != 1 {
		t.Fatalf("foreign keys left off: %d %v", fk, err)
	}
	// Deleting the grade still applies files' ON DELETE SET NULL to the new table.
	if _, err := d.Exec(`DELETE FROM grades WHERE id=7`); err != nil {
		t.Fatal(err)
	}
	if err := d.QueryRow(`SELECT grade_id FROM files WHERE id=1`).Scan(&link); err != nil || link.Valid {
		t.Fatalf("fk not enforced after rebuild: %v %v", link, err)
	}
}
