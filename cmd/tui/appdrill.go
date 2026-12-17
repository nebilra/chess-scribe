package main

import (
	"math/rand"
	"time"

	"github.com/patrix/chess-scribe/internal/drill"
	"github.com/patrix/chess-scribe/internal/store"
	"github.com/patrix/chess-scribe/internal/ui/tui"
)

func runDrillApp(session *tui.Session, st *store.Store, opts appOptions, preselectErrorReplay bool) error {
	replays, err := st.RecentErrors(50)
	if err != nil {
		_ = tui.Notice(session, "DRILLS UNAVAILABLE", err.Error())
		return nil
	}
	kind, count, start, err := tui.DrillSetup(session, tui.DrillSetupOptions{
		ErrorReplayAvailable: len(replays) > 0,
		PreselectErrorReplay: preselectErrorReplay,
	})
	if err != nil {
		return err
	}
	if !start {
		return nil
	}

	var errorCases []drill.ErrorCase
	if kind == drill.ErrorReplay {
		for _, replay := range replays {
			errorCases = append(errorCases, drill.ErrorCase{
				FEN: replay.FEN,
				UCI: replay.UCI,
				SAN: replay.SAN,
			})
		}
	}
	drills, err := drill.Generate(kind, rand.New(rand.NewSource(time.Now().UnixNano())), count, errorCases)
	if err != nil {
		_ = tui.Notice(session, "DRILLS UNAVAILABLE", err.Error())
		return nil
	}
	if len(drills) == 0 {
		_ = tui.Notice(session, "NO DRILLS", "No drills were generated.")
		return nil
	}

	sessionID, err := st.StartSession(store.Session{
		Mode:      "drill",
		DrillType: string(kind),
		StartFEN:  drills[0].FEN,
	})
	if err != nil {
		return err
	}
	attempts, _, runErr := tui.DrillScreen(session, drills, opts.noPixel, func(a tui.DrillAttempt) error {
		return st.Record(sessionID, store.Submission{
			Ply:          a.Ply,
			FENBefore:    a.FEN,
			Typed:        a.Typed,
			Normalized:   a.Normalized,
			ResolvedUCI:  a.ResolvedUCI,
			CanonicalSAN: a.CanonicalSAN,
			Outcome:      a.Outcome,
			ErrorClass:   a.Class,
			MSTotal:      a.MS,
			HintLevel:    a.HintLevel,
		})
	})
	if err := st.EndSession(sessionID, ""); err != nil && runErr == nil {
		runErr = err
	}
	if runErr != nil {
		_ = tui.Notice(session, "DRILL STOPPED", runErr.Error())
		return nil
	}
	return tui.DrillSummary(session, attempts)
}
