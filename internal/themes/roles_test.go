package themes

import (
	"flag"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

var updateDefaults = flag.Bool("update", false, "rewrite generated frontend theme defaults")

func TestRoleCatalogueCoversEveryThemeColorField(t *testing.T) {
	themeType := reflect.TypeOf(Theme{})
	rgbType := reflect.TypeOf(RGB{})
	fields := 0
	for i := 0; i < themeType.NumField(); i++ {
		if themeType.Field(i).Type == rgbType {
			fields++
		}
	}
	if fields != len(Roles) {
		t.Fatalf("Theme has %d RGB fields but Roles has %d entries", fields, len(Roles))
	}
	keys := make(map[string]bool, len(Roles))
	vars := make(map[string]bool, len(Roles))
	for _, role := range Roles {
		if role.Key == "" || role.CSSVar == "" || role.Value == nil {
			t.Fatalf("incomplete role: %+v", role)
		}
		if keys[role.Key] {
			t.Fatalf("duplicate role key %q", role.Key)
		}
		if vars[role.CSSVar] {
			t.Fatalf("duplicate role CSS var %q", role.CSSVar)
		}
		keys[role.Key] = true
		vars[role.CSSVar] = true
	}
}

func TestColorsCSSVarsAndDefaultsStayInSync(t *testing.T) {
	defaults := Colors(Default())
	if len(defaults) != len(Roles) {
		t.Fatalf("Colors returned %d entries, want %d", len(defaults), len(Roles))
	}
	vars := CSSVars()
	if len(vars) != len(Roles) {
		t.Fatalf("CSSVars returned %d entries, want %d", len(vars), len(Roles))
	}
	css := CSSDefaults()
	for _, role := range Roles {
		want := Hex(role.Value(Default()))
		if defaults[role.Key] != want {
			t.Errorf("Colors[%s] = %q, want %q", role.Key, defaults[role.Key], want)
		}
		if vars[role.Key] != role.CSSVar {
			t.Errorf("CSSVars[%s] = %q, want %q", role.Key, vars[role.Key], role.CSSVar)
		}
		line := "  " + role.CSSVar + ": " + want + ";"
		if !strings.Contains(css, line) {
			t.Errorf("CSSDefaults missing %q", line)
		}
	}
}

func TestFrontendThemeDefaultsMatchDefaultTheme(t *testing.T) {
	path := filepath.Join("..", "..", "cmd", "gui", "frontend", "src", "theme-defaults.css")
	want := CSSDefaults()
	if *updateDefaults {
		if err := os.WriteFile(path, []byte(want), 0o644); err != nil {
			t.Fatalf("write %s: %v", path, err)
		}
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v (run go test ./internal/themes -run TestFrontendThemeDefaults -update)", path, err)
	}
	if string(got) != want {
		t.Fatalf("%s is stale; run go test ./internal/themes -run TestFrontendThemeDefaults -update", path)
	}
}
