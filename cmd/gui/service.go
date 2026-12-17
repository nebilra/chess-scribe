//go:build gui

package main

import "github.com/patrix/chess-scribe/internal/ui/gui"

// ScribeService is the Wails binding surface. Session actions go through one
// command entry point so adding a UI command does not add a binding method.
type ScribeService struct {
	core *gui.App
	quit func()
}

func (s *ScribeService) GetState() gui.State {
	return s.core.GetState()
}

func (s *ScribeService) Bootstrap() gui.Catalog {
	return gui.Bootstrap()
}

func (s *ScribeService) Command(name string, args []any) gui.State {
	return s.core.Command(name, args)
}

func (s *ScribeService) Quit() {
	if s.quit != nil {
		s.quit()
	}
}
