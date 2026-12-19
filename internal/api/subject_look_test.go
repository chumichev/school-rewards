package api

import "testing"

func TestSubjectLook(t *testing.T) {
	e := newEnv(t)
	f := e.family(t)
	type subj struct {
		ID    int64  `json:"id"`
		Color string `json:"color"`
		Icon  string `json:"icon"`
	}
	look := func(id int64) subj {
		var cat struct{ Subjects []subj }
		f.admin.must(200, "GET", "/api/catalog", nil).decode(t, &cat)
		for _, s := range cat.Subjects {
			if s.ID == id {
				return s
			}
		}
		t.Fatalf("subject %d not in catalog", id)
		return subj{}
	}

	// Existing subjects keep the default look.
	if s := look(f.math); s.Color != "slate" || s.Icon != "letters" {
		t.Fatalf("default look = %+v", s)
	}

	var created struct{ ID int64 }
	f.admin.must(201, "POST", "/api/subjects", map[string]any{"name": "Химия", "color": "green", "icon": "flask-conical"}).decode(t, &created)
	if s := look(created.ID); s.Color != "green" || s.Icon != "flask-conical" {
		t.Fatalf("created look = %+v", s)
	}

	// Patch only the colour: icon stays; then reset both.
	f.admin.must(204, "PATCH", "/api/subjects/"+itoa(f.math), map[string]any{"color": "blue"})
	f.admin.must(204, "PATCH", "/api/subjects/"+itoa(f.math), map[string]any{"icon": "calculator"})
	if s := look(f.math); s.Color != "blue" || s.Icon != "calculator" {
		t.Fatalf("patched look = %+v", s)
	}
	f.admin.must(204, "PATCH", "/api/subjects/"+itoa(f.math), map[string]any{"color": "", "icon": ""})
	if s := look(f.math); s.Color != "slate" || s.Icon != "letters" {
		t.Fatalf("reset look = %+v", s)
	}

	if r := f.admin.do("PATCH", "/api/subjects/"+itoa(f.math), map[string]any{"icon": "rocket"}); r.code() != "bad_icon" {
		t.Fatalf("bad icon accepted: %s", r.code())
	}
	if r := f.admin.do("POST", "/api/subjects", map[string]any{"name": "Музыка", "color": "gold"}); r.code() != "bad_color" {
		t.Fatalf("bad colour accepted: %s", r.code())
	}
}
