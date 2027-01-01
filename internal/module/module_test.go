// SPDX-License-Identifier: MIT

package module

import (
	"testing"
)

func TestPolicy(t *testing.T) {
	all, err := ParsePolicy("")
	if err != nil || !all.Allows(Documents) || !all.On(Tenant{}, Documents) {
		t.Fatalf("empty allows everything with its defaults: %v", err)
	}
	off, err := ParsePolicy(" documents:off ")
	if err != nil || !off.Allows(Documents) || off.On(Tenant{}, Documents) {
		t.Errorf("allowed, off by default: %v", err)
	}
	if !off.On(Tenant{On: []string{Documents}}, Documents) {
		t.Error("a tenant switches on what is allowed")
	}
	none, err := ParsePolicy(",")
	if err != nil || none.Allows(Documents) || none.On(Tenant{On: []string{Documents}}, Documents) {
		t.Errorf("not named, not allowed, not even when a tenant switches it on: %v", err)
	}
	for _, bad := range []string{"mail", "documents:maybe"} {
		if _, err := ParsePolicy(bad); err == nil {
			t.Errorf("%q", bad)
		}
	}
}

func TestStates(t *testing.T) {
	p, _ := ParsePolicy("documents")
	for _, c := range []struct {
		name                string
		tenant              Tenant
		allowed, on, hidden bool
	}{
		{"defaults", Tenant{}, true, true, false},
		{"switched off", Tenant{On: []string{}}, true, false, false},
		{"not allowed for the tenant", Tenant{Allowed: []string{}, On: []string{Documents}}, false, false, false},
		{"hidden by the user", Tenant{Hidden: []string{Documents}}, true, true, true},
		{"hidden but off", Tenant{On: []string{}, Hidden: []string{Documents}}, true, false, false},
	} {
		s := p.States(c.tenant)[0]
		if s.ID != Documents || s.Allowed != c.allowed || s.On != c.on || s.Hidden != c.hidden {
			t.Errorf("%s: %+v", c.name, s)
		}
	}
	if _, ok := Find("nothing"); ok {
		t.Error("an unknown module")
	}
	if m, ok := Find(Documents); !ok || m.Name != "Documents" {
		t.Errorf("%+v", m)
	}
}

// TestModulesOfTheBinary: the binary adds modules with their kinds (ADR-38); the policy carries them, and nothing global
// changes.
func TestModulesOfTheBinary(t *testing.T) {
	sample := Module{ID: "sample", Name: "Sample", Kinds: []Kind{{ID: "card", Name: "Card", Icon: "page"}}, Views: []View{{ID: "cards", Name: "Cards"}}}
	p, err := ParsePolicy("", sample)
	if err != nil {
		t.Fatal(err)
	}
	if !p.Allows("sample") || p.On(Tenant{}, "sample") != sample.On {
		t.Errorf("allowed with its default: %v", p.On(Tenant{}, "sample"))
	}
	if m, ok := p.KindOf("card"); !ok || m.ID != "sample" {
		t.Errorf("the kind belongs to its module: %+v", m)
	}
	if _, ok := p.KindOf("page"); ok {
		t.Error("a kind of the core belongs to no module")
	}
	builtIn := 0
	for _, m := range All {
		builtIn += len(m.Kinds)
	}
	if len(p.States(Tenant{})) != len(All)+1 || len(p.Kinds()) != builtIn+1 {
		t.Errorf("states %d, kinds %v", len(p.States(Tenant{})), p.Kinds())
	}
	if _, ok := Find("sample"); ok {
		t.Error("the built-in list does not change")
	}
	if _, err := ParsePolicy("documents,sample:off", sample); err != nil {
		t.Errorf("named in UNDERDOC_MODULES: %v", err)
	}
	if _, err := ParsePolicy("sample"); err == nil {
		t.Error("unknown without the binary adding it")
	}
	for name, bad := range map[string]Module{
		"an ID taken":         {ID: Documents},
		"a kind of the core":  {ID: "other", Kinds: []Kind{{ID: "page"}}},
		"a kind of a form":    {ID: "other", Kinds: []Kind{{ID: "Card!"}}},
		"a group of a form":   {ID: "other", Groups: []Group{{ID: "Shelf!"}}},
		"a group of the core": {ID: "other", Groups: []Group{{ID: "values"}}},
		"a group twice":       {ID: "other", Groups: []Group{{ID: "shelf"}, {ID: "shelf"}}},
		"a bad ID":            {ID: "X"},
	} {
		if _, err := ParsePolicy("", bad); err == nil {
			t.Errorf("%s is refused", name)
		}
	}
	if _, err := ParsePolicy("", sample, Module{ID: "other", Kinds: []Kind{{ID: "card"}}}); err == nil {
		t.Error("a kind taken twice")
	}
	shelf := []Group{{ID: "shelf"}}
	if _, err := ParsePolicy("", Module{ID: "one", Groups: shelf}, Module{ID: "two", Groups: shelf}); err == nil {
		t.Error("a group taken twice")
	}
}
