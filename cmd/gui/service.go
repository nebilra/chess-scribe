//go:build gui

package main

import "github.com/patrix/chess-scribe/internal/ui/gui"

// ScribeService is the Wails binding surface. Every method delegates to the
// GUI core and returns the new view snapshot.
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

func (s *ScribeService) Quit() {
	if s.quit != nil {
		s.quit()
	}
}

func (s *ScribeService) HomeChoose(choice string) gui.State {
	return s.core.HomeChoose(choice)
}

func (s *ScribeService) SetupSetLevel(level int) gui.State {
	return s.core.SetupSetLevel(level)
}

func (s *ScribeService) SetupAdjustLevel(delta int) gui.State {
	return s.core.SetupAdjustLevel(delta)
}

func (s *ScribeService) SetupSetColor(color string) gui.State {
	return s.core.SetupSetColor(color)
}

func (s *ScribeService) SetupSetMode(mode string) gui.State {
	return s.core.SetupSetMode(mode)
}

func (s *ScribeService) SetupStart() gui.State {
	return s.core.SetupStart()
}

func (s *ScribeService) GoHome() gui.State {
	return s.core.GoHome()
}

func (s *ScribeService) DismissNotice() gui.State {
	return s.core.DismissNotice()
}

func (s *ScribeService) GameSetBuffer(text string) gui.State {
	return s.core.GameSetBuffer(text)
}

func (s *ScribeService) GameSubmit() gui.State {
	return s.core.GameSubmit()
}

func (s *ScribeService) GamePendingAnswer(yes bool) gui.State {
	return s.core.GamePendingAnswer(yes)
}

func (s *ScribeService) GameHint() gui.State {
	return s.core.GameHint()
}

func (s *ScribeService) GameTakeBack() gui.State {
	return s.core.GameTakeBack()
}

func (s *ScribeService) GameRecall() gui.State {
	return s.core.GameRecall()
}

func (s *ScribeService) GamePause() gui.State {
	return s.core.GamePause()
}

func (s *ScribeService) GamePauseAction(action string) gui.State {
	return s.core.GamePauseAction(action)
}

func (s *ScribeService) GameConfirm(yes bool) gui.State {
	return s.core.GameConfirm(yes)
}

func (s *ScribeService) GameOverAction(action string) gui.State {
	return s.core.GameOverAction(action)
}

func (s *ScribeService) SprintStart() gui.State {
	return s.core.SprintStart()
}

func (s *ScribeService) SprintInput(text string) gui.State {
	return s.core.SprintInput(text)
}

func (s *ScribeService) SprintSubmit() gui.State {
	return s.core.SprintSubmit()
}

func (s *ScribeService) SprintEsc() gui.State {
	return s.core.SprintEsc()
}

func (s *ScribeService) SprintConfirmQuit(yes bool) gui.State {
	return s.core.SprintConfirmQuit(yes)
}

func (s *ScribeService) SprintAgain() gui.State {
	return s.core.SprintAgain()
}

func (s *ScribeService) DailyStart() gui.State {
	return s.core.DailyStart()
}

func (s *ScribeService) DrillSetupSelectKind(kind string) gui.State {
	return s.core.DrillSetupSelectKind(kind)
}

func (s *ScribeService) DrillSetupSelectCount(count int) gui.State {
	return s.core.DrillSetupSelectCount(count)
}

func (s *ScribeService) DrillSetupStart() gui.State {
	return s.core.DrillSetupStart()
}

func (s *ScribeService) DrillInput(text string) gui.State {
	return s.core.DrillInput(text)
}

func (s *ScribeService) DrillSubmit() gui.State {
	return s.core.DrillSubmit()
}

func (s *ScribeService) DrillPendingAnswer(yes bool) gui.State {
	return s.core.DrillPendingAnswer(yes)
}

func (s *ScribeService) DrillHint() gui.State {
	return s.core.DrillHint()
}

func (s *ScribeService) DrillReviewNext() gui.State {
	return s.core.DrillReviewNext()
}

func (s *ScribeService) DrillEnd() gui.State {
	return s.core.DrillEnd()
}

func (s *ScribeService) DrillPickSquare(square string) gui.State {
	return s.core.DrillPickSquare(square)
}

func (s *ScribeService) DrillSelectCursor() gui.State {
	return s.core.DrillSelectCursor()
}

func (s *ScribeService) DrillMoveCursor(dx, dy int) gui.State {
	return s.core.DrillMoveCursor(dx, dy)
}

func (s *ScribeService) DrillCancelSelection() gui.State {
	return s.core.DrillCancelSelection()
}

func (s *ScribeService) ThemePreview(id string) gui.State {
	return s.core.ThemePreview(id)
}

func (s *ScribeService) ThemeApply() gui.State {
	return s.core.ThemeApply()
}

func (s *ScribeService) ThemeCancel() gui.State {
	return s.core.ThemeCancel()
}
