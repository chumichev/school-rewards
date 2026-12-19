package app

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"github.com/chumichev/school-rewards/internal/analytics"
	"slices"
	"strings"

	"github.com/chumichev/school-rewards/internal/clock"
	"github.com/chumichev/school-rewards/internal/money"
)

// AlwaysDate is the effective date of the initial version of every catalog value:
// it covers grades dated any time in the past.
const AlwaysDate = "2000-01-01"

// --- base scale ---

type ScaleVersion struct {
	ID                int64    `json:"id"`
	EffectiveFrom     string   `json:"effective_from"`
	Amounts           [6]int64 `json:"-"`
	Amount5           int64    `json:"amount_5"`
	Amount4           int64    `json:"amount_4"`
	Amount3           int64    `json:"amount_3"`
	Amount2           int64    `json:"amount_2"`
	Amount1           int64    `json:"amount_1"`
	AmountPass        int64    `json:"amount_pass"` // «зачёт»
	AmountFail        int64    `json:"amount_fail"` // «не зачёт»
	PenaltyMultiplier float64  `json:"penalty_multiplier"`
	CreatedAt         string   `json:"created_at"`
}

func (s *ScaleVersion) amount(v int) int64 {
	switch v {
	case 5:
		return s.Amount5
	case 4:
		return s.Amount4
	case 3:
		return s.Amount3
	case 2:
		return s.Amount2
	case analytics.Pass:
		return s.AmountPass
	case analytics.Fail:
		return s.AmountFail
	default:
		return s.Amount1
	}
}

const scaleCols = `id, effective_from, amount_5, amount_4, amount_3, amount_2, amount_1, amount_pass, amount_fail, penalty_multiplier, created_at`

func scanScale(sc interface{ Scan(...any) error }) (*ScaleVersion, error) {
	s := &ScaleVersion{}
	return s, sc.Scan(&s.ID, &s.EffectiveFrom, &s.Amount5, &s.Amount4, &s.Amount3, &s.Amount2, &s.Amount1, &s.AmountPass, &s.AmountFail, &s.PenaltyMultiplier, &s.CreatedAt)
}

type Versioned[T any] struct {
	ID            int64  `json:"id"`
	EffectiveFrom string `json:"effective_from"`
	Value         T      `json:"value"`
	CreatedAt     string `json:"created_at"`
}

type Subject struct {
	ID        int64                `json:"id"`
	Name      string               `json:"name"`
	Archived  bool                 `json:"archived"`
	SortOrder int                  `json:"sort_order"`
	Color     string               `json:"color"`  // design-system colour id, "" = default
	Icon      string               `json:"icon"`   // design-system icon id, "" = letters
	Weight    float64              `json:"weight"` // in force today
	Versions  []Versioned[float64] `json:"versions"`
	HasGrades bool                 `json:"has_grades"`
}

type WorkType struct {
	ID        int64                `json:"id"`
	Name      string               `json:"name"`
	IsFinal   bool                 `json:"is_final"`
	IsDefault bool                 `json:"is_default"`
	Archived  bool                 `json:"archived"`
	SortOrder int                  `json:"sort_order"`
	Coef      float64              `json:"coef"` // in force today
	Versions  []Versioned[float64] `json:"versions"`
	HasGrades bool                 `json:"has_grades"`
}

type Catalog struct {
	Today         string          `json:"today"`
	Scale         *ScaleVersion   `json:"scale"` // in force today
	ScaleVersions []*ScaleVersion `json:"scale_versions"`
	Subjects      []*Subject      `json:"subjects"`
	WorkTypes     []*WorkType     `json:"work_types"`
	Years         []*Year         `json:"years"` // with their periods
}

// seedCatalogs creates the default scale and work types (ТЗ §3.2) during setup.
func (a *App) seedCatalogs(ctx context.Context, tx *sql.Tx, actor *User) error {
	now := a.now()
	if _, err := tx.ExecContext(ctx, `INSERT INTO scale_versions(effective_from, amount_5, amount_4, amount_3, amount_2, amount_1, amount_pass, amount_fail, penalty_multiplier, created_by, created_at)
		VALUES (?, 100, 50, -50, -100, -200, 50, -50, 1.5, ?, ?)`, AlwaysDate, actor.ID, now); err != nil {
		return err
	}
	defaults := []struct {
		name      string
		coef      float64
		final     bool
		isDefault bool
	}{
		{"Текущая", 1, false, true},
		{"Домашняя", 1, false, false},
		{"Контрольная", 2, false, false},
		{"Четвертная", 3, true, false},
		{"Годовая", 4, true, false},
	}
	y := DefaultYearFor(a.Clock.Today())
	if err := a.createYearTx(ctx, tx, actor, &y); err != nil {
		return err
	}
	for i, d := range defaults {
		if _, err := a.createWorkTypeTx(ctx, tx, actor, NewWorkType{Name: d.name, Coef: d.coef, IsFinal: d.final, IsDefault: d.isDefault, SortOrder: i}); err != nil {
			return err
		}
	}
	return nil
}

// Catalog returns every catalog with its versions. Everyone signed in may read it.
func (a *App) Catalog(ctx context.Context) (*Catalog, error) {
	today := a.Clock.Today()
	c := &Catalog{Today: today, ScaleVersions: []*ScaleVersion{}, Subjects: []*Subject{}, WorkTypes: []*WorkType{}}
	rows, err := a.DB.QueryContext(ctx, `SELECT `+scaleCols+` FROM scale_versions ORDER BY effective_from`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		s, err := scanScale(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		c.ScaleVersions = append(c.ScaleVersions, s)
		if s.EffectiveFrom <= today {
			c.Scale = s
		}
	}
	rows.Close()

	weights, err := a.versionsByOwner(ctx, `SELECT subject_id, id, effective_from, weight, created_at FROM subject_weight_versions ORDER BY effective_from`)
	if err != nil {
		return nil, err
	}
	rows, err = a.DB.QueryContext(ctx, `SELECT id, name, archived, sort_order, color, icon, EXISTS(SELECT 1 FROM grades g WHERE g.subject_id = s.id) FROM subjects s ORDER BY archived, sort_order, name`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		s := &Subject{}
		if err := rows.Scan(&s.ID, &s.Name, &s.Archived, &s.SortOrder, &s.Color, &s.Icon, &s.HasGrades); err != nil {
			rows.Close()
			return nil, err
		}
		s.Versions = nonNil(weights[s.ID])
		s.Weight = currentOf(s.Versions, today)
		c.Subjects = append(c.Subjects, s)
	}
	rows.Close()

	coefs, err := a.versionsByOwner(ctx, `SELECT work_type_id, id, effective_from, coef, created_at FROM work_type_coef_versions ORDER BY effective_from`)
	if err != nil {
		return nil, err
	}
	rows, err = a.DB.QueryContext(ctx, `SELECT id, name, is_final, is_default, archived, sort_order, EXISTS(SELECT 1 FROM grades g WHERE g.work_type_id = w.id) FROM work_types w ORDER BY archived, sort_order, name`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		w := &WorkType{}
		if err := rows.Scan(&w.ID, &w.Name, &w.IsFinal, &w.IsDefault, &w.Archived, &w.SortOrder, &w.HasGrades); err != nil {
			rows.Close()
			return nil, err
		}
		w.Versions = nonNil(coefs[w.ID])
		w.Coef = currentOf(w.Versions, today)
		c.WorkTypes = append(c.WorkTypes, w)
	}
	rows.Close()

	c.Years, err = a.listYears(ctx)
	return c, err
}

func nonNil(v []Versioned[float64]) []Versioned[float64] {
	if v == nil {
		return []Versioned[float64]{}
	}
	return v
}

func currentOf(vs []Versioned[float64], date string) float64 {
	var cur float64
	for _, v := range vs {
		if v.EffectiveFrom <= date {
			cur = v.Value
		}
	}
	return cur
}

func (a *App) versionsByOwner(ctx context.Context, q string) (map[int64][]Versioned[float64], error) {
	rows, err := a.DB.QueryContext(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64][]Versioned[float64]{}
	for rows.Next() {
		var owner int64
		var v Versioned[float64]
		if err := rows.Scan(&owner, &v.ID, &v.EffectiveFrom, &v.Value, &v.CreatedAt); err != nil {
			return nil, err
		}
		out[owner] = append(out[owner], v)
	}
	return out, rows.Err()
}

func validDate(d string) error {
	if _, err := clock.ParseDate(d); err != nil {
		return Invalid("bad_date", "Дата в формате ГГГГ-ММ-ДД")
	}
	return nil
}

func validCoef(f float64, what string) error {
	if !money.ValidCoef(f) {
		return Invalid("bad_coef", what+": положительное число, не больше 1000, до трёх знаков после запятой")
	}
	return nil
}

// --- scale versions ---

type NewScaleVersion struct {
	EffectiveFrom     string  `json:"effective_from"`
	Amount5           int64   `json:"amount_5"`
	Amount4           int64   `json:"amount_4"`
	Amount3           int64   `json:"amount_3"`
	Amount2           int64   `json:"amount_2"`
	Amount1           int64   `json:"amount_1"`
	AmountPass        *int64  `json:"amount_pass"` // nil = keep the amount in force on that date
	AmountFail        *int64  `json:"amount_fail"`
	PenaltyMultiplier float64 `json:"penalty_multiplier"`
}

// AddScaleVersion adds a scale version. It never touches existing accruals (ТЗ §3.2).
func (a *App) AddScaleVersion(ctx context.Context, actor *User, in NewScaleVersion) (*ScaleVersion, error) {
	if !actor.IsParent() {
		return nil, ErrForbidden
	}
	if err := validDate(in.EffectiveFrom); err != nil {
		return nil, err
	}
	if err := validCoef(in.PenaltyMultiplier, "Штрафной множитель"); err != nil {
		return nil, err
	}
	var id int64
	err := a.tx(ctx, func(tx *sql.Tx) error {
		if in.AmountPass == nil || in.AmountFail == nil {
			pass, fail := int64(50), int64(-50)
			if prev, err := scanScale(tx.QueryRowContext(ctx, `SELECT `+scaleCols+` FROM scale_versions WHERE effective_from<=? ORDER BY effective_from DESC LIMIT 1`, in.EffectiveFrom)); err == nil {
				pass, fail = prev.AmountPass, prev.AmountFail
			}
			if in.AmountPass == nil {
				in.AmountPass = &pass
			}
			if in.AmountFail == nil {
				in.AmountFail = &fail
			}
		}
		for _, v := range []int64{in.Amount5, in.Amount4, in.Amount3, in.Amount2, in.Amount1, *in.AmountPass, *in.AmountFail} {
			if v < -1_000_000 || v > 1_000_000 {
				return Invalid("bad_amount", "Сумма за оценку — не больше миллиона по модулю")
			}
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO scale_versions(effective_from, amount_5, amount_4, amount_3, amount_2, amount_1, amount_pass, amount_fail, penalty_multiplier, created_by, created_at) VALUES (?,?,?,?,?,?,?,?,?,?,?)`,
			in.EffectiveFrom, in.Amount5, in.Amount4, in.Amount3, in.Amount2, in.Amount1, *in.AmountPass, *in.AmountFail, in.PenaltyMultiplier, actor.ID, a.now())
		if isUnique(err) {
			return Conflict("version_exists", "Версия с этой датой уже есть")
		}
		if err != nil {
			return err
		}
		id, _ = res.LastInsertId()
		return a.audit(ctx, tx, actor, "scale_version", id, "create", 0, nil, in)
	})
	if err != nil {
		return nil, err
	}
	return scanScale(a.DB.QueryRowContext(ctx, `SELECT `+scaleCols+` FROM scale_versions WHERE id=?`, id))
}

// DeleteScaleVersion removes a version other than the initial one.
func (a *App) DeleteScaleVersion(ctx context.Context, actor *User, id int64) error {
	if !actor.IsParent() {
		return ErrForbidden
	}
	return a.tx(ctx, func(tx *sql.Tx) error {
		s, err := scanScale(tx.QueryRowContext(ctx, `SELECT `+scaleCols+` FROM scale_versions WHERE id=?`, id))
		if errors.Is(err, sql.ErrNoRows) {
			return NotFound("version_not_found", "Версия не найдена")
		}
		if err != nil {
			return err
		}
		if s.EffectiveFrom == AlwaysDate {
			return Conflict("initial_version", "Начальную версию удалить нельзя, добавьте новую")
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM scale_versions WHERE id=?`, id); err != nil {
			return err
		}
		return a.audit(ctx, tx, actor, "scale_version", id, "delete", 0, s, nil)
	})
}

// --- subjects ---

type NewSubject struct {
	Name      string  `json:"name"`
	Weight    float64 `json:"weight"`
	SortOrder int     `json:"sort_order"`
	Color     string  `json:"color"`
	Icon      string  `json:"icon"`
}

// Subject colours and icons of the design system (design/subject-icons-spec.md).
var (
	SubjectColors = []string{"blue", "indigo", "violet", "pink", "red", "orange", "amber", "lime", "green", "teal", "cyan", "slate"}
	SubjectIcons  = []string{"letters", "calculator", "sigma", "triangle-right", "pen-line", "book-open", "languages", "landmark", "scale",
		"earth", "leaf", "atom", "flask-conical", "laptop", "music", "palette", "dumbbell", "hammer", "shield-plus", "sprout",
		"telescope", "coins", "drafting-compass", "puzzle", "lightbulb"}
)

// validLook fills defaults (slate letters) and rejects ids outside the sets.
func validLook(color, icon *string) error {
	if *color == "" {
		*color = "slate"
	}
	if *icon == "" {
		*icon = "letters"
	}
	if !slices.Contains(SubjectColors, *color) {
		return Invalid("bad_color", "Неизвестный цвет")
	}
	if !slices.Contains(SubjectIcons, *icon) {
		return Invalid("bad_icon", "Неизвестная иконка")
	}
	return nil
}

func (a *App) CreateSubject(ctx context.Context, actor *User, in NewSubject) (int64, error) {
	if !actor.IsParent() {
		return 0, ErrForbidden
	}
	var id int64
	err := a.tx(ctx, func(tx *sql.Tx) error {
		var err error
		id, err = a.createSubjectTx(ctx, tx, actor, in)
		return err
	})
	return id, err
}

func (a *App) createSubjectTx(ctx context.Context, tx *sql.Tx, actor *User, in NewSubject) (int64, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" || len([]rune(name)) > 60 {
		return 0, Invalid("bad_name", "Название: от 1 до 60 символов")
	}
	if in.Weight == 0 {
		in.Weight = 1
	}
	if err := validCoef(in.Weight, "Вес предмета"); err != nil {
		return 0, err
	}
	if err := validLook(&in.Color, &in.Icon); err != nil {
		return 0, err
	}
	now := a.now()
	res, err := tx.ExecContext(ctx, `INSERT INTO subjects(name, sort_order, color, icon, created_at) VALUES (?,?,?,?,?)`, name, in.SortOrder, in.Color, in.Icon, now)
	if isUnique(err) {
		return 0, Conflict("name_taken", "Такой предмет уже есть")
	}
	if err != nil {
		return 0, err
	}
	id, _ := res.LastInsertId()
	if _, err := tx.ExecContext(ctx, `INSERT INTO subject_weight_versions(subject_id, effective_from, weight, created_by, created_at) VALUES (?,?,?,?,?)`,
		id, AlwaysDate, in.Weight, actor.ID, now); err != nil {
		return 0, err
	}
	return id, a.audit(ctx, tx, actor, "subject", id, "create", 0, nil, map[string]any{"name": name, "weight": in.Weight, "color": in.Color, "icon": in.Icon})
}

type CatalogItemPatch struct {
	Name      *string `json:"name"`
	Archived  *bool   `json:"archived"`
	SortOrder *int    `json:"sort_order"`
	IsFinal   *bool   `json:"is_final"`   // work types only
	IsDefault *bool   `json:"is_default"` // work types only
	Color     *string `json:"color"`      // subjects only
	Icon      *string `json:"icon"`       // subjects only
}

func (a *App) UpdateSubject(ctx context.Context, actor *User, id int64, p CatalogItemPatch) error {
	if !actor.IsParent() {
		return ErrForbidden
	}
	return a.tx(ctx, func(tx *sql.Tx) error {
		var name, color, icon string
		var archived bool
		var sort int
		err := tx.QueryRowContext(ctx, `SELECT name, archived, sort_order, color, icon FROM subjects WHERE id=?`, id).Scan(&name, &archived, &sort, &color, &icon)
		if errors.Is(err, sql.ErrNoRows) {
			return NotFound("subject_not_found", "Предмет не найден")
		}
		if err != nil {
			return err
		}
		before := map[string]any{"name": name, "archived": archived, "sort_order": sort, "color": color, "icon": icon}
		if p.Name != nil {
			name = strings.TrimSpace(*p.Name)
			if name == "" || len([]rune(name)) > 60 {
				return Invalid("bad_name", "Название: от 1 до 60 символов")
			}
		}
		if p.Archived != nil {
			archived = *p.Archived
		}
		if p.SortOrder != nil {
			sort = *p.SortOrder
		}
		if p.Color != nil {
			color = *p.Color
		}
		if p.Icon != nil {
			icon = *p.Icon
		}
		if err := validLook(&color, &icon); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `UPDATE subjects SET name=?, archived=?, sort_order=?, color=?, icon=? WHERE id=?`, name, boolInt(archived), sort, color, icon, id)
		if isUnique(err) {
			return Conflict("name_taken", "Такой предмет уже есть")
		}
		if err != nil {
			return err
		}
		return a.audit(ctx, tx, actor, "subject", id, "update", 0, before, map[string]any{"name": name, "archived": archived, "sort_order": sort, "color": color, "icon": icon})
	})
}

// DeleteSubject deletes a subject without grades; with grades it can only be archived (ТЗ §3.2).
func (a *App) DeleteSubject(ctx context.Context, actor *User, id int64) error {
	return a.deleteCatalogItem(ctx, actor, "subject", "subjects", "subject_id", id)
}

func (a *App) deleteCatalogItem(ctx context.Context, actor *User, entity, table, gradeCol string, id int64) error {
	if !actor.IsParent() {
		return ErrForbidden
	}
	return a.tx(ctx, func(tx *sql.Tx) error {
		var name string
		err := tx.QueryRowContext(ctx, `SELECT name FROM `+table+` WHERE id=?`, id).Scan(&name)
		if errors.Is(err, sql.ErrNoRows) {
			return NotFound("not_found", "Запись справочника не найдена")
		}
		if err != nil {
			return err
		}
		var used bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM grades WHERE `+gradeCol+`=?)`, id).Scan(&used); err != nil {
			return err
		}
		if used {
			return Conflict("in_use", "По нему уже есть оценки: его можно только отправить в архив")
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM `+table+` WHERE id=?`, id); err != nil {
			return err
		}
		return a.audit(ctx, tx, actor, entity, id, "delete", 0, map[string]any{"name": name}, nil)
	})
}

type NewVersion struct {
	EffectiveFrom string  `json:"effective_from"`
	Value         float64 `json:"value"`
}

func (a *App) AddSubjectWeight(ctx context.Context, actor *User, subjectID int64, in NewVersion) (int64, error) {
	return a.addVersion(ctx, actor, "subject_weight", "subjects", "subject_weight_versions", "subject_id", "weight", "Вес предмета", subjectID, in)
}

func (a *App) DeleteSubjectWeight(ctx context.Context, actor *User, subjectID, versionID int64) error {
	return a.deleteVersion(ctx, actor, "subject_weight", "subject_weight_versions", "subject_id", "weight", subjectID, versionID)
}

func (a *App) addVersion(ctx context.Context, actor *User, entity, ownerTable, table, ownerCol, valueCol, what string, ownerID int64, in NewVersion) (int64, error) {
	if !actor.IsParent() {
		return 0, ErrForbidden
	}
	if err := validDate(in.EffectiveFrom); err != nil {
		return 0, err
	}
	if err := validCoef(in.Value, what); err != nil {
		return 0, err
	}
	var id int64
	err := a.tx(ctx, func(tx *sql.Tx) error {
		var exists bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM `+ownerTable+` WHERE id=?)`, ownerID).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return NotFound("not_found", "Запись справочника не найдена")
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO `+table+`(`+ownerCol+`, effective_from, `+valueCol+`, created_by, created_at) VALUES (?,?,?,?,?)`,
			ownerID, in.EffectiveFrom, in.Value, actor.ID, a.now())
		if isUnique(err) {
			return Conflict("version_exists", "Версия с этой датой уже есть")
		}
		if err != nil {
			return err
		}
		id, _ = res.LastInsertId()
		return a.audit(ctx, tx, actor, entity, id, "create", 0, nil, map[string]any{ownerCol: ownerID, "effective_from": in.EffectiveFrom, valueCol: in.Value})
	})
	return id, err
}

func (a *App) deleteVersion(ctx context.Context, actor *User, entity, table, ownerCol, valueCol string, ownerID, versionID int64) error {
	if !actor.IsParent() {
		return ErrForbidden
	}
	return a.tx(ctx, func(tx *sql.Tx) error {
		var eff string
		var val float64
		err := tx.QueryRowContext(ctx, `SELECT effective_from, `+valueCol+` FROM `+table+` WHERE id=? AND `+ownerCol+`=?`, versionID, ownerID).Scan(&eff, &val)
		if errors.Is(err, sql.ErrNoRows) {
			return NotFound("version_not_found", "Версия не найдена")
		}
		if err != nil {
			return err
		}
		if eff == AlwaysDate {
			return Conflict("initial_version", "Начальную версию удалить нельзя, добавьте новую")
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM `+table+` WHERE id=?`, versionID); err != nil {
			return err
		}
		return a.audit(ctx, tx, actor, entity, versionID, "delete", 0, map[string]any{ownerCol: ownerID, "effective_from": eff, valueCol: val}, nil)
	})
}

// --- work types ---

type NewWorkType struct {
	Name      string  `json:"name"`
	Coef      float64 `json:"coef"`
	IsFinal   bool    `json:"is_final"`
	IsDefault bool    `json:"is_default"`
	SortOrder int     `json:"sort_order"`
}

func (a *App) CreateWorkType(ctx context.Context, actor *User, in NewWorkType) (int64, error) {
	if !actor.IsParent() {
		return 0, ErrForbidden
	}
	var id int64
	err := a.tx(ctx, func(tx *sql.Tx) error {
		var err error
		id, err = a.createWorkTypeTx(ctx, tx, actor, in)
		return err
	})
	return id, err
}

func (a *App) createWorkTypeTx(ctx context.Context, tx *sql.Tx, actor *User, in NewWorkType) (int64, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" || len([]rune(name)) > 60 {
		return 0, Invalid("bad_name", "Название: от 1 до 60 символов")
	}
	if in.Coef == 0 {
		in.Coef = 1
	}
	if err := validCoef(in.Coef, "Коэффициент вида работы"); err != nil {
		return 0, err
	}
	now := a.now()
	if in.IsDefault {
		if _, err := tx.ExecContext(ctx, `UPDATE work_types SET is_default=0`); err != nil {
			return 0, err
		}
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO work_types(name, is_final, is_default, sort_order, created_at) VALUES (?,?,?,?,?)`,
		name, boolInt(in.IsFinal), boolInt(in.IsDefault), in.SortOrder, now)
	if isUnique(err) {
		return 0, Conflict("name_taken", "Такой вид работы уже есть")
	}
	if err != nil {
		return 0, err
	}
	id, _ := res.LastInsertId()
	if _, err := tx.ExecContext(ctx, `INSERT INTO work_type_coef_versions(work_type_id, effective_from, coef, created_by, created_at) VALUES (?,?,?,?,?)`,
		id, AlwaysDate, in.Coef, actor.ID, now); err != nil {
		return 0, err
	}
	return id, a.audit(ctx, tx, actor, "work_type", id, "create", 0, nil, in)
}

func (a *App) UpdateWorkType(ctx context.Context, actor *User, id int64, p CatalogItemPatch) error {
	if !actor.IsParent() {
		return ErrForbidden
	}
	return a.tx(ctx, func(tx *sql.Tx) error {
		var name string
		var final, def, archived bool
		var sort int
		err := tx.QueryRowContext(ctx, `SELECT name, is_final, is_default, archived, sort_order FROM work_types WHERE id=?`, id).Scan(&name, &final, &def, &archived, &sort)
		if errors.Is(err, sql.ErrNoRows) {
			return NotFound("work_type_not_found", "Вид работы не найден")
		}
		if err != nil {
			return err
		}
		before := map[string]any{"name": name, "is_final": final, "is_default": def, "archived": archived, "sort_order": sort}
		if p.Name != nil {
			name = strings.TrimSpace(*p.Name)
			if name == "" || len([]rune(name)) > 60 {
				return Invalid("bad_name", "Название: от 1 до 60 символов")
			}
		}
		if p.IsFinal != nil {
			final = *p.IsFinal
		}
		if p.Archived != nil {
			archived = *p.Archived
		}
		if p.SortOrder != nil {
			sort = *p.SortOrder
		}
		if p.IsDefault != nil {
			def = *p.IsDefault
			if def {
				if _, err := tx.ExecContext(ctx, `UPDATE work_types SET is_default=0`); err != nil {
					return err
				}
			}
		}
		if archived && def {
			return Invalid("default_archived", "Вид работы по умолчанию нельзя отправить в архив")
		}
		_, err = tx.ExecContext(ctx, `UPDATE work_types SET name=?, is_final=?, is_default=?, archived=?, sort_order=? WHERE id=?`,
			name, boolInt(final), boolInt(def), boolInt(archived), sort, id)
		if isUnique(err) {
			return Conflict("name_taken", "Такой вид работы уже есть")
		}
		if err != nil {
			return err
		}
		return a.audit(ctx, tx, actor, "work_type", id, "update", 0, before, map[string]any{"name": name, "is_final": final, "is_default": def, "archived": archived, "sort_order": sort})
	})
}

func (a *App) DeleteWorkType(ctx context.Context, actor *User, id int64) error {
	return a.deleteCatalogItem(ctx, actor, "work_type", "work_types", "work_type_id", id)
}

func (a *App) AddWorkTypeCoef(ctx context.Context, actor *User, workTypeID int64, in NewVersion) (int64, error) {
	return a.addVersion(ctx, actor, "work_type_coef", "work_types", "work_type_coef_versions", "work_type_id", "coef", "Коэффициент вида работы", workTypeID, in)
}

func (a *App) DeleteWorkTypeCoef(ctx context.Context, actor *User, workTypeID, versionID int64) error {
	return a.deleteVersion(ctx, actor, "work_type_coef", "work_type_coef_versions", "work_type_id", "coef", workTypeID, versionID)
}

// --- school years and periods ---

type Year struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	StartDate string    `json:"start_date"`
	EndDate   string    `json:"end_date"`
	Periods   []*Period `json:"periods"`
}

type Period struct {
	ID        int64  `json:"id"`
	YearID    int64  `json:"year_id"`
	Name      string `json:"name"`
	StartDate string `json:"start_date"`
	EndDate   string `json:"end_date"`
}

// DefaultYearFor returns the school year (1 Sep – 31 May) that contains or follows date.
func DefaultYearFor(date string) Year {
	t, _ := clock.ParseDate(date)
	y := t.Year()
	if t.Month() < 6 {
		y--
	}
	return Year{
		Name:      fmt.Sprintf("%d–%d", y, y+1),
		StartDate: fmt.Sprintf("%d-09-01", y),
		EndDate:   fmt.Sprintf("%d-05-31", y+1),
	}
}

func (a *App) listYears(ctx context.Context) ([]*Year, error) {
	rows, err := a.DB.QueryContext(ctx, `SELECT id, name, start_date, end_date FROM academic_years ORDER BY start_date`)
	if err != nil {
		return nil, err
	}
	out := []*Year{}
	byID := map[int64]*Year{}
	for rows.Next() {
		y := &Year{Periods: []*Period{}}
		if err := rows.Scan(&y.ID, &y.Name, &y.StartDate, &y.EndDate); err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, y)
		byID[y.ID] = y
	}
	rows.Close()
	rows, err = a.DB.QueryContext(ctx, `SELECT id, year_id, name, start_date, end_date FROM academic_periods ORDER BY start_date`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		p := &Period{}
		if err := rows.Scan(&p.ID, &p.YearID, &p.Name, &p.StartDate, &p.EndDate); err != nil {
			return nil, err
		}
		if y := byID[p.YearID]; y != nil {
			y.Periods = append(y.Periods, p)
		}
	}
	return out, rows.Err()
}

func validName(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" || len([]rune(s)) > 60 {
		return "", Invalid("bad_name", "Название: от 1 до 60 символов")
	}
	return s, nil
}

func validRange(start, end string) error {
	if err := validDate(start); err != nil {
		return err
	}
	if err := validDate(end); err != nil {
		return err
	}
	if end <= start {
		return Invalid("bad_range", "Конец должен быть позже начала")
	}
	return nil
}

func (a *App) createYearTx(ctx context.Context, tx *sql.Tx, actor *User, y *Year) error {
	var err error
	if y.Name, err = validName(y.Name); err != nil {
		return err
	}
	if err := validRange(y.StartDate, y.EndDate); err != nil {
		return err
	}
	if err := yearOverlaps(ctx, tx, y); err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO academic_years(name, start_date, end_date, created_at) VALUES (?,?,?,?)`, y.Name, y.StartDate, y.EndDate, a.now())
	if isUnique(err) {
		return Conflict("name_taken", "Учебный год с таким названием уже есть")
	}
	if err != nil {
		return err
	}
	y.ID, _ = res.LastInsertId()
	y.Periods = []*Period{}
	return a.audit(ctx, tx, actor, "year", y.ID, "create", 0, nil, y)
}

func yearOverlaps(ctx context.Context, tx *sql.Tx, y *Year) error {
	var n int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM academic_years WHERE id<>? AND start_date<=? AND end_date>=?`, y.ID, y.EndDate, y.StartDate).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return Conflict("year_overlap", "Учебный год пересекается с другим")
	}
	return nil
}

func (a *App) CreateYear(ctx context.Context, actor *User, y Year) (*Year, error) {
	if !actor.IsParent() {
		return nil, ErrForbidden
	}
	err := a.tx(ctx, func(tx *sql.Tx) error { return a.createYearTx(ctx, tx, actor, &y) })
	return &y, err
}

// UpdateYear changes a year's name or dates. Grades must stay inside it, and
// grades already in the new range must not belong to another year.
func (a *App) UpdateYear(ctx context.Context, actor *User, y Year) (*Year, error) {
	if !actor.IsParent() {
		return nil, ErrForbidden
	}
	var err error
	if y.Name, err = validName(y.Name); err != nil {
		return nil, err
	}
	if err := validRange(y.StartDate, y.EndDate); err != nil {
		return nil, err
	}
	err = a.tx(ctx, func(tx *sql.Tx) error {
		var before Year
		err := tx.QueryRowContext(ctx, `SELECT id, name, start_date, end_date FROM academic_years WHERE id=?`, y.ID).Scan(&before.ID, &before.Name, &before.StartDate, &before.EndDate)
		if errors.Is(err, sql.ErrNoRows) {
			return NotFound("year_not_found", "Учебный год не найден")
		}
		if err != nil {
			return err
		}
		if err := yearOverlaps(ctx, tx, &y); err != nil {
			return err
		}
		var outside int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM grades WHERE academic_year_id=? AND deleted_at IS NULL AND (grade_date<? OR grade_date>?)`, y.ID, y.StartDate, y.EndDate).Scan(&outside); err != nil {
			return err
		}
		if outside > 0 {
			return Conflict("grades_outside", "Есть оценки вне новых дат учебного года")
		}
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM academic_periods WHERE year_id=? AND (start_date<? OR end_date>?)`, y.ID, y.StartDate, y.EndDate).Scan(&outside); err != nil {
			return err
		}
		if outside > 0 {
			return Conflict("periods_outside", "Есть четверти вне новых дат учебного года")
		}
		if _, err := tx.ExecContext(ctx, `UPDATE academic_years SET name=?, start_date=?, end_date=? WHERE id=?`, y.Name, y.StartDate, y.EndDate, y.ID); err != nil {
			if isUnique(err) {
				return Conflict("name_taken", "Учебный год с таким названием уже есть")
			}
			return err
		}
		return a.audit(ctx, tx, actor, "year", y.ID, "update", 0, before, y)
	})
	return &y, err
}

func (a *App) DeleteYear(ctx context.Context, actor *User, id int64) error {
	if !actor.IsParent() {
		return ErrForbidden
	}
	return a.tx(ctx, func(tx *sql.Tx) error {
		var before Year
		err := tx.QueryRowContext(ctx, `SELECT id, name, start_date, end_date FROM academic_years WHERE id=?`, id).Scan(&before.ID, &before.Name, &before.StartDate, &before.EndDate)
		if errors.Is(err, sql.ErrNoRows) {
			return NotFound("year_not_found", "Учебный год не найден")
		}
		if err != nil {
			return err
		}
		var used bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM grades WHERE academic_year_id=?)`, id).Scan(&used); err != nil {
			return err
		}
		if used {
			return Conflict("in_use", "В этом учебном году уже есть оценки")
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM academic_years WHERE id=?`, id); err != nil {
			return err
		}
		return a.audit(ctx, tx, actor, "year", id, "delete", 0, before, nil)
	})
}

// YearAt returns the school year containing date, or nil.
func (a *App) YearAt(ctx context.Context, ex execer, date string) (*Year, error) {
	y := &Year{}
	err := ex.QueryRowContext(ctx, `SELECT id, name, start_date, end_date FROM academic_years WHERE start_date<=?1 AND end_date>=?1`, date).Scan(&y.ID, &y.Name, &y.StartDate, &y.EndDate)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return y, err
}

func (a *App) GetYear(ctx context.Context, id int64) (*Year, error) {
	y := &Year{}
	err := a.DB.QueryRowContext(ctx, `SELECT id, name, start_date, end_date FROM academic_years WHERE id=?`, id).Scan(&y.ID, &y.Name, &y.StartDate, &y.EndDate)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, NotFound("year_not_found", "Учебный год не найден")
	}
	return y, err
}

func (p *Period) validate() error {
	var err error
	if p.Name, err = validName(p.Name); err != nil {
		return err
	}
	if err := validDate(p.StartDate); err != nil {
		return err
	}
	if err := validDate(p.EndDate); err != nil {
		return err
	}
	if p.EndDate < p.StartDate {
		return Invalid("bad_period", "Конец периода раньше начала")
	}
	return nil
}

// checkPeriod: inside its year and not overlapping other periods.
func checkPeriod(ctx context.Context, tx *sql.Tx, p *Period) error {
	var ys, ye string
	err := tx.QueryRowContext(ctx, `SELECT start_date, end_date FROM academic_years WHERE id=?`, p.YearID).Scan(&ys, &ye)
	if errors.Is(err, sql.ErrNoRows) {
		return NotFound("year_not_found", "Учебный год не найден")
	}
	if err != nil {
		return err
	}
	if p.StartDate < ys || p.EndDate > ye {
		return Invalid("period_outside_year", "Четверть должна быть внутри учебного года")
	}
	var n int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM academic_periods WHERE id<>? AND start_date<=? AND end_date>=?`, p.ID, p.EndDate, p.StartDate).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return Conflict("period_overlap", "Период пересекается с другим")
	}
	return nil
}

func (a *App) CreatePeriod(ctx context.Context, actor *User, p Period) (*Period, error) {
	if !actor.IsParent() {
		return nil, ErrForbidden
	}
	if err := p.validate(); err != nil {
		return nil, err
	}
	err := a.tx(ctx, func(tx *sql.Tx) error {
		if err := checkPeriod(ctx, tx, &p); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO academic_periods(year_id, name, start_date, end_date, created_at) VALUES (?,?,?,?,?)`, p.YearID, p.Name, p.StartDate, p.EndDate, a.now())
		if err != nil {
			return err
		}
		p.ID, _ = res.LastInsertId()
		return a.audit(ctx, tx, actor, "period", p.ID, "create", 0, nil, p)
	})
	return &p, err
}

func (a *App) getPeriodTx(ctx context.Context, ex execer, id int64) (*Period, error) {
	p := &Period{}
	err := ex.QueryRowContext(ctx, `SELECT id, year_id, name, start_date, end_date FROM academic_periods WHERE id=?`, id).Scan(&p.ID, &p.YearID, &p.Name, &p.StartDate, &p.EndDate)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, NotFound("period_not_found", "Период не найден")
	}
	return p, err
}

func (a *App) GetPeriod(ctx context.Context, id int64) (*Period, error) {
	return a.getPeriodTx(ctx, a.DB, id)
}

func (a *App) UpdatePeriod(ctx context.Context, actor *User, p Period) (*Period, error) {
	if !actor.IsParent() {
		return nil, ErrForbidden
	}
	if err := p.validate(); err != nil {
		return nil, err
	}
	err := a.tx(ctx, func(tx *sql.Tx) error {
		before, err := a.getPeriodTx(ctx, tx, p.ID)
		if err != nil {
			return err
		}
		p.YearID = before.YearID
		if err := checkPeriod(ctx, tx, &p); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE academic_periods SET name=?, start_date=?, end_date=? WHERE id=?`, p.Name, p.StartDate, p.EndDate, p.ID); err != nil {
			return err
		}
		return a.audit(ctx, tx, actor, "period", p.ID, "update", 0, before, p)
	})
	return &p, err
}

func (a *App) DeletePeriod(ctx context.Context, actor *User, id int64) error {
	if !actor.IsParent() {
		return ErrForbidden
	}
	return a.tx(ctx, func(tx *sql.Tx) error {
		before, err := a.getPeriodTx(ctx, tx, id)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM academic_periods WHERE id=?`, id); err != nil {
			return err
		}
		return a.audit(ctx, tx, actor, "period", id, "delete", 0, before, nil)
	})
}

// PeriodAt returns the academic period containing date, or nil.
func (a *App) PeriodAt(ctx context.Context, date string) (*Period, error) {
	p := &Period{}
	err := a.DB.QueryRowContext(ctx, `SELECT id, year_id, name, start_date, end_date FROM academic_periods WHERE start_date<=?1 AND end_date>=?1`, date).Scan(&p.ID, &p.YearID, &p.Name, &p.StartDate, &p.EndDate)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return p, err
}
