package gui

import (
	"encoding/json"
	"strconv"
)

// Command is the single action entry point for the GUI binding. The Wails
// service and tests drive a session through it; each action's guards and
// transitions stay in the App's session methods.
func (a *App) Command(name string, args []any) State {
	if handler, ok := appCommands[name]; ok {
		return handler(a, args)
	}
	return a.GetState()
}

func argString(args []any, index int) string {
	if index >= len(args) {
		return ""
	}
	value, _ := args[index].(string)
	return value
}

func argBool(args []any, index int) bool {
	if index >= len(args) {
		return false
	}
	switch value := args[index].(type) {
	case bool:
		return value
	case string:
		parsed, _ := strconv.ParseBool(value)
		return parsed
	}
	return false
}

func argInt(args []any, index int) int {
	if index >= len(args) {
		return 0
	}
	switch value := args[index].(type) {
	case int:
		return value
	case int64:
		return int(value)
	case float64:
		return int(value)
	case json.Number:
		parsed, _ := value.Int64()
		return int(parsed)
	case string:
		parsed, _ := strconv.Atoi(value)
		return parsed
	}
	return 0
}

var appCommands = map[string]func(*App, []any) State{
	"HomeChoose": func(a *App, args []any) State {
		return a.homeChoose(argString(args, 0))
	},
	"SetupSetLevel": func(a *App, args []any) State {
		return a.setupSetLevel(argInt(args, 0))
	},
	"SetupAdjustLevel": func(a *App, args []any) State {
		return a.setupAdjustLevel(argInt(args, 0))
	},
	"SetupSetColor": func(a *App, args []any) State {
		return a.setupSetColor(argString(args, 0))
	},
	"SetupSetMode": func(a *App, args []any) State {
		return a.setupSetMode(argString(args, 0))
	},
	"SetupStart": func(a *App, args []any) State {
		return a.setupStart()
	},
	"GoHome": func(a *App, args []any) State {
		return a.goHome()
	},
	"DismissNotice": func(a *App, args []any) State {
		return a.dismissNotice()
	},
	"GameSetBuffer": func(a *App, args []any) State {
		return a.gameSetBuffer(argString(args, 0))
	},
	"GameSubmit": func(a *App, args []any) State {
		return a.gameSubmit()
	},
	"GamePendingAnswer": func(a *App, args []any) State {
		return a.gamePendingAnswer(argBool(args, 0))
	},
	"GameHint": func(a *App, args []any) State {
		return a.gameHint()
	},
	"GameTakeBack": func(a *App, args []any) State {
		return a.gameTakeBack()
	},
	"GameRecall": func(a *App, args []any) State {
		return a.gameRecall()
	},
	"GamePause": func(a *App, args []any) State {
		return a.gamePause()
	},
	"GamePauseAction": func(a *App, args []any) State {
		return a.gamePauseAction(argString(args, 0))
	},
	"GameConfirm": func(a *App, args []any) State {
		return a.gameConfirm(argBool(args, 0))
	},
	"GameOverAction": func(a *App, args []any) State {
		return a.gameOverAction(argString(args, 0))
	},
	"SprintStart": func(a *App, args []any) State {
		return a.sprintStart()
	},
	"SprintInput": func(a *App, args []any) State {
		return a.sprintInput(argString(args, 0))
	},
	"SprintSubmit": func(a *App, args []any) State {
		return a.sprintSubmit()
	},
	"SprintEsc": func(a *App, args []any) State {
		return a.sprintEsc()
	},
	"SprintConfirmQuit": func(a *App, args []any) State {
		return a.sprintConfirmQuit(argBool(args, 0))
	},
	"SprintAgain": func(a *App, args []any) State {
		return a.sprintAgain()
	},
	"DailyStart": func(a *App, args []any) State {
		return a.dailyStart()
	},
	"DrillSetupSelectKind": func(a *App, args []any) State {
		return a.drillSetupSelectKind(argString(args, 0))
	},
	"DrillSetupSelectCount": func(a *App, args []any) State {
		return a.drillSetupSelectCount(argInt(args, 0))
	},
	"DrillSetupStart": func(a *App, args []any) State {
		return a.drillSetupStart()
	},
	"DrillInput": func(a *App, args []any) State {
		return a.drillInput(argString(args, 0))
	},
	"DrillSubmit": func(a *App, args []any) State {
		return a.drillSubmit()
	},
	"DrillPendingAnswer": func(a *App, args []any) State {
		return a.drillPendingAnswer(argBool(args, 0))
	},
	"DrillHint": func(a *App, args []any) State {
		return a.drillHint()
	},
	"DrillReviewNext": func(a *App, args []any) State {
		return a.drillReviewNext()
	},
	"DrillEnd": func(a *App, args []any) State {
		return a.drillEnd()
	},
	"DrillPickSquare": func(a *App, args []any) State {
		return a.drillPickSquare(argString(args, 0))
	},
	"DrillSelectCursor": func(a *App, args []any) State {
		return a.drillSelectCursor()
	},
	"DrillMoveCursor": func(a *App, args []any) State {
		return a.drillMoveCursor(argInt(args, 0), argInt(args, 1))
	},
	"DrillCancelSelection": func(a *App, args []any) State {
		return a.drillCancelSelection()
	},
	"ThemePreview": func(a *App, args []any) State {
		return a.themePreview(argString(args, 0))
	},
	"ThemeApply": func(a *App, args []any) State {
		return a.themeApply()
	},
	"ThemeCancel": func(a *App, args []any) State {
		return a.themeCancel()
	},
}
