package portabledoc

import (
	"reflect"
	"testing"
)

func TestHrefVariableIDs(t *testing.T) {
	got := HrefVariableIDs("https://x.cl/{{rbd}}/{{ group:code }}?a={{rbd}}")
	want := []string{"rbd", "group:code"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	if got := HrefVariableIDs("https://x.cl/static"); got != nil {
		t.Fatalf("expected no ids, got %v", got)
	}
}

func TestResolveHref(t *testing.T) {
	values := map[string]string{
		"rbd":     "12345",
		"name":    "San José/1",
		"site":    "https://colegio.cl/admision",
		"badsite": "javascript:alert(1)",
	}
	valueOf := func(id string) string { return values[id] }

	tests := []struct {
		name   string
		href   string
		want   string
		wantOK bool
	}{
		{"static href unchanged", "https://example.com", "https://example.com", true},
		{"static non-http href unchanged", "/relative", "/relative", true},
		{"empty href", "", "", false},
		{"token in path", "https://admision.mineduc.cl/vitrina-vue/establecimiento/{{rbd}}",
			"https://admision.mineduc.cl/vitrina-vue/establecimiento/12345", true},
		{"value is percent-encoded", "https://x.cl/{{name}}", "https://x.cl/San%20Jos%C3%A9%2F1", true},
		{"whole href is raw value", "{{site}}", "https://colegio.cl/admision", true},
		{"whole href with spaces", " {{ site }} ", "https://colegio.cl/admision", true},
		{"missing value becomes empty", "https://x.cl/{{missing}}", "https://x.cl/", true},
		{"whole href missing", "{{missing}}", "", false},
		{"unsafe scheme from value", "{{badsite}}", "", false},
		{"no host after resolution", "https://{{missing}}", "", false},
		{"mailto", "mailto:{{rbd}}@x.cl", "mailto:12345@x.cl", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := ResolveHref(tt.href, valueOf)
			if got != tt.want || ok != tt.wantOK {
				t.Fatalf("ResolveHref(%q) = (%q, %v), want (%q, %v)", tt.href, got, ok, tt.want, tt.wantOK)
			}
		})
	}
}
