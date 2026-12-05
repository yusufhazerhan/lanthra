package symbolicate

import "testing"

// Map from the source-map spec example ("hello world" compiled by a minifier):
// generated line 1 col 1 → source.js 1:1, col 10 → 1:10 name "foo".
const simple = `{"version":3,"sources":["src/a.ts","src/b.ts"],"names":["foo"],
"mappings":"AAAA,SAASA;ACCA"}`

func TestLookupSimple(t *testing.T) {
	m, err := Parse([]byte(simple))
	if err != nil {
		t.Fatal(err)
	}
	p, ok := m.Lookup(1, 1)
	if !ok || p.Source != "src/a.ts" || p.Line != 1 || p.Column != 1 {
		t.Fatalf("1:1 → %+v %v", p, ok)
	}
	p, ok = m.Lookup(1, 12) // inside the second segment (gen col 9, 0-based)
	if !ok || p.Source != "src/a.ts" || p.Column != 10 || p.Name != "foo" {
		t.Fatalf("1:12 → %+v %v", p, ok)
	}
	p, ok = m.Lookup(2, 1)
	if !ok || p.Source != "src/b.ts" || p.Line != 2 {
		t.Fatalf("2:1 → %+v %v", p, ok)
	}
	if _, ok := m.Lookup(9, 1); ok {
		t.Error("line out of range resolved")
	}
}

func TestLookupSections(t *testing.T) {
	idx := `{"version":3,"sections":[
	 {"offset":{"line":0,"column":0},"map":{"version":3,"sources":["first.ts"],"names":[],"mappings":"AAAA"}},
	 {"offset":{"line":90,"column":5},"map":{"version":3,"sources":["file:///C:/app/route.ts"],"names":[],"mappings":"AAAA,KAAK"}}]}`
	m, err := Parse([]byte(idx))
	if err != nil {
		t.Fatal(err)
	}
	p, ok := m.Lookup(91, 11) // line 91 (0-based 90), col 10 → section 2 col 5 → segment at 5
	if !ok || p.Source != "file:///C:/app/route.ts" || p.Column != 6 {
		t.Fatalf("sectioned → %+v %v", p, ok)
	}
	p, ok = m.Lookup(1, 1)
	if !ok || p.Source != "first.ts" {
		t.Fatalf("first section → %+v %v", p, ok)
	}
}

func TestBadMappings(t *testing.T) {
	if _, err := Parse([]byte(`{"version":3,"sources":["a"],"mappings":"A!"}`)); err == nil {
		t.Error("invalid base64 accepted")
	}
}
