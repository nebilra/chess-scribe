package gui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

func TestCommandDispatchAndArgumentCoercion(t *testing.T) {
	app := newFakeApp(t, Options{})
	state := app.Command("HomeChoose", []any{"sprint"})
	if state.Screen != ScreenSprintIntro {
		t.Fatalf("HomeChoose screen = %q", state.Screen)
	}
	state = app.Command("SprintStart", nil)
	if state.Screen != ScreenRun || state.Run == nil {
		t.Fatalf("SprintStart screen = %q", state.Screen)
	}
	state = app.Command("SprintInput", []any{"zz"})
	if !state.Run.Running || state.Run.Input != "zz" {
		t.Fatalf("SprintInput run = %+v", state.Run)
	}
	state = app.Command("SprintSubmit", []any{})
	if state.Run.Misses != 1 {
		t.Fatalf("SprintSubmit run = %+v", state.Run)
	}
	state = app.Command("SprintEsc", nil)
	if !state.Run.ConfirmQuit {
		t.Fatal("SprintEsc did not open confirmation")
	}
	state = app.Command("SprintConfirmQuit", []any{"true"})
	if state.Screen != ScreenHome {
		t.Fatalf("SprintConfirmQuit screen = %q", state.Screen)
	}

	state = app.Command("GoHome", nil)
	state = app.Command("HomeChoose", []any{"free"})
	state = app.Command("SetupAdjustLevel", []any{float64(2)})
	if state.Setup == nil || state.Setup.Level != 6 {
		t.Fatalf("SetupAdjustLevel setup = %+v", state.Setup)
	}
	state = app.Command("SetupSetLevel", []any{json.Number("3")})
	if state.Setup.Level != 3 {
		t.Fatalf("SetupSetLevel = %+v", state.Setup)
	}
	state = app.Command("SetupSetColor", []any{"black"})
	if state.Setup.PlayerColor != "black" {
		t.Fatalf("SetupSetColor = %+v", state.Setup)
	}

	state = app.Command("HomeChoose", []any{"drill"})
	state = app.Command("DrillSetupSelectKind", []any{"reading"})
	state = app.Command("DrillSetupSelectCount", []any{float64(5)})
	state = app.Command("DrillSetupStart", nil)
	if state.Screen != ScreenDrill || state.Drill == nil {
		t.Fatalf("DrillSetupStart = %+v", state)
	}
	before := state.Drill.Cursor
	state = app.Command("DrillMoveCursor", []any{float64(1), "0"})
	if state.Drill.Cursor == before {
		t.Fatalf("DrillMoveCursor cursor unchanged at %q", before)
	}
	state = app.Command("DrillCancelSelection", nil)
	if state.Drill.HasSelected {
		t.Fatal("DrillCancelSelection left a selected square")
	}

	unknown := app.Command("NotACommand", []any{"ignored"})
	if unknown.Screen != state.Screen {
		t.Fatalf("unknown command changed screen to %q", unknown.Screen)
	}
}

func TestCommandArgHelpers(t *testing.T) {
	if got := argString([]any{42}, 0); got != "" {
		t.Fatalf("argString(non-string) = %q", got)
	}
	if got := argString([]any{"x"}, 1); got != "" {
		t.Fatalf("argString(missing) = %q", got)
	}
	if !argBool([]any{true}, 0) || !argBool([]any{"true"}, 0) || argBool([]any{"nope"}, 0) || argBool(nil, 0) {
		t.Fatal("argBool coercion failed")
	}
	cases := []struct {
		args []any
		want int
	}{
		{[]any{3}, 3},
		{[]any{int64(4)}, 4},
		{[]any{float64(5)}, 5},
		{[]any{json.Number("6")}, 6},
		{[]any{"7"}, 7},
		{[]any{"bad"}, 0},
		{nil, 0},
	}
	for _, tc := range cases {
		if got := argInt(tc.args, 0); got != tc.want {
			t.Errorf("argInt(%v) = %d, want %d", tc.args, got, tc.want)
		}
	}
}

func TestFrontendCommandNamesAreRegistered(t *testing.T) {
	root := filepath.Join("..", "..", "..", "cmd", "gui", "frontend", "src")
	pattern := regexp.MustCompile(`(?:fire|callState)\("([A-Za-z0-9_]+)"`)
	seen := map[string]bool{}
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		ext := filepath.Ext(path)
		if ext != ".svelte" && ext != ".ts" {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for _, match := range pattern.FindAllStringSubmatch(string(data), -1) {
			name := match[1]
			seen[name] = true
			if _, ok := appCommands[name]; !ok {
				t.Errorf("%s calls unregistered command %q", path, name)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk frontend: %v", err)
	}
	if len(seen) == 0 {
		t.Fatal("found no frontend command calls; check the frontend path")
	}
}

func TestServiceSurfaceStaysNarrow(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "cmd", "gui", "service.go"))
	if err != nil {
		t.Fatalf("read service.go: %v", err)
	}
	pattern := regexp.MustCompile(`func \(s \*ScribeService\) ([A-Za-z0-9_]+)\(`)
	allowed := map[string]bool{"GetState": true, "Bootstrap": true, "Command": true, "Quit": true}
	for _, match := range pattern.FindAllStringSubmatch(string(data), -1) {
		if !allowed[match[1]] {
			t.Errorf("ScribeService gained binding method %q; route it through Command", match[1])
		}
	}
}
