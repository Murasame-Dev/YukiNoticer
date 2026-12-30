package renderer

import (
	"bytes"
	"testing"
	"time"

	"yukinoticer/internal/db"
)

func TestTextAndCardRenderers(t *testing.T) {
	bws := []db.BlackWord{
		{Word: "secret", Mapped: "[HIDDEN]", MatchType: "模糊"},
		{Word: "ping", Mapped: "pong", MatchType: "严格"},
	}

	raw := []byte(`{"event":"deploy","detail":"contains secret key","flag":"ping"}`)
	pairs, m, err := ParseOrderedJSONObject(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(pairs) != 3 || pairs[0].Key != "event" || pairs[2].Key != "flag" {
		t.Fatalf("order not preserved: %+v", pairs)
	}

	dt := time.Date(2026, 5, 1, 14, 30, 0, 0, time.UTC)
	rendered := RenderTemplate("[{_code}] #{_index} {_time} {_ip}: {event} | {detail} | {flag} | {missing}", m, "ci", 7, dt, "1.2.3.4", bws)
	expected := "[ci] #7 2026/05/01-14:30:00 1.2.3.4: deploy | contains [HIDDEN] key | pong | "
	if rendered != expected {
		t.Fatalf("unexpected template render:\n got: %q\nwant: %q", rendered, expected)
	}

	def := FormatDefaultMessage("ci", pairs, 7, dt, map[string]string{"event": "事件"}, bws)
	if len(def) == 0 || !bytes.Contains([]byte(def), []byte("事件: deploy")) {
		t.Fatalf("unexpected default message: %q", def)
	}

	cr := NewCardRenderer("")
	pngHeader := []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A}
	for _, style := range []string{"mac-light", "material-design", "shadcn-ui", "terminal-dark"} {
		data, err := cr.RenderPNG(def, style, "", "")
		if err != nil {
			t.Fatalf("RenderPNG(%s) failed: %v", style, err)
		}
		if len(data) < 8 || !bytes.Equal(data[:8], pngHeader) {
			t.Fatalf("RenderPNG(%s) did not return valid PNG", style)
		}
	}

	// Nested dot-path lookup & array index
	nestedRaw := []byte(`{"repository":{"full_name":"org/repo"},"commits":[{"message":"fix bug"}]}`)
	_, nestedMap, err := ParseOrderedJSONObject(nestedRaw)
	if err != nil {
		t.Fatal(err)
	}
	nestedOut := RenderTemplate("{repository.full_name}: {commits.0.message}", nestedMap, "gh", 1, dt, "127.0.0.1", nil)
	if nestedOut != "org/repo: fix bug" {
		t.Fatalf("unexpected nested render: %q", nestedOut)
	}

	// Go text/template mode with funcs
	goTplOut, err := RenderTemplateStrict("[{{upper ._code}}] {{.repository.full_name}} ({{default \"n/a\" .missing}})", nestedMap, "gh", 1, dt, "127.0.0.1", nil)
	if err != nil {
		t.Fatalf("RenderTemplateStrict failed: %v", err)
	}
	if goTplOut != "[GH] org/repo (n/a)" {
		t.Fatalf("unexpected Go template render: %q", goTplOut)
	}
}
