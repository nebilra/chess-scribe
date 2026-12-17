package main

import (
	"bufio"
	"flag"
	"fmt"
	"io"
	"math/rand"
	"os"
	"strings"
	"time"

	"github.com/corentings/chess/v2"

	"github.com/patrix/chess-scribe/internal/board"
	"github.com/patrix/chess-scribe/internal/drill"
	"github.com/patrix/chess-scribe/internal/progress"
	"github.com/patrix/chess-scribe/internal/san"
	"github.com/patrix/chess-scribe/internal/session"
	"github.com/patrix/chess-scribe/internal/store"
	"github.com/patrix/chess-scribe/internal/ui/tui"
)

func runDrill(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("scribe drill", flag.ContinueOnError)
	flags.SetOutput(stderr)
	dbFlag := flags.String("db", "", "SQLite database path")
	typeFlag := flags.String("type", "transcribe", "transcribe, ambiguity, coordinate, or error-replay")
	countFlag := flags.Int("count", 10, "number of drills")
	seedFlag := flags.Int64("seed", 0, "random seed (0 = time)")
	lineFlag := flags.Bool("line", false, "force the line-based loop")
	noPixel := flags.Bool("no-pixel", false, "use the text board instead of pixel sprites")
	themeFlag := flags.String("theme", "", "TUI colour theme")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if flags.NArg() != 0 {
		fmt.Fprintln(stderr, `usage: scribe drill [--db PATH] [--type KIND] [--count N] [--seed N] [--line] [--no-pixel] [--theme NAME]`)
		return 2
	}
	kind, ok := drill.ParseKind(*typeFlag)
	if !ok {
		fmt.Fprintf(stderr, "invalid drill type %q\n", *typeFlag)
		return 2
	}
	if *countFlag <= 0 {
		fmt.Fprintln(stderr, "count must be positive")
		return 2
	}
	themeID, ok := parseTheme(*themeFlag)
	if !ok {
		fmt.Fprintf(stderr, "invalid theme %q: choose %s\n", *themeFlag, themeCatalog())
		return 2
	}

	dbPath := *dbFlag
	if dbPath == "" {
		var err error
		dbPath, err = store.DefaultPath()
		if err != nil {
			fmt.Fprintf(stderr, "database: %v\n", err)
			return 1
		}
	}
	st, err := store.Open(dbPath)
	if err != nil {
		fmt.Fprintf(stderr, "database: %v\n", err)
		return 1
	}
	defer func() { _ = st.Close() }()
	if err := applyTheme(st, themeID); err != nil {
		fmt.Fprintf(stderr, "theme: %v\n", err)
		return 1
	}

	var errorCases []drill.ErrorCase
	if kind == drill.ErrorReplay {
		replays, err := st.RecentErrors(*countFlag)
		if err != nil {
			fmt.Fprintf(stderr, "errors: %v\n", err)
			return 1
		}
		for _, replay := range replays {
			errorCases = append(errorCases, drill.ErrorCase{
				FEN: replay.FEN,
				UCI: replay.UCI,
				SAN: replay.SAN,
			})
		}
		if len(errorCases) == 0 {
			fmt.Fprintln(stdout, "No replayable errors yet. Play a game first.")
			return 0
		}
	}

	r := rand.New(rand.NewSource(time.Now().UnixNano()))
	if *seedFlag != 0 {
		r = rand.New(rand.NewSource(*seedFlag))
	}
	drills, err := drill.Generate(kind, r, *countFlag, errorCases)
	if err != nil {
		fmt.Fprintf(stderr, "drill: %v\n", err)
		return 1
	}
	if len(drills) == 0 {
		fmt.Fprintln(stdout, "No drills generated.")
		return 0
	}

	sessionID, err := st.StartSession(store.Session{
		Mode:      "drill",
		DrillType: string(kind),
		StartFEN:  drills[0].FEN,
	})
	if err != nil {
		fmt.Fprintf(stderr, "session: %v\n", err)
		return 1
	}

	exitCode := 0
	if !*lineFlag && tui.Available(stdin, stdout) {
		in, _ := stdin.(*os.File)
		_, code, err := tui.Drill(drills, in, stdout, *noPixel, func(sub store.Submission) error {
			return st.Record(sessionID, sub)
		})
		if err != nil {
			fmt.Fprintf(stderr, "tui: %v\n", err)
			exitCode = 1
		}
		if code != 0 {
			exitCode = code
		}
	} else {
		exitCode = runDrillLine(drills, sessionID, st, bufio.NewScanner(stdin), stdout, stderr)
	}

	summary, err := st.FinishDrill(sessionID)
	if err != nil {
		fmt.Fprintf(stderr, "session: %v\n", err)
		exitCode = 1
		return exitCode
	}
	printDrillSummary(stdout, summary)
	return exitCode
}

func runDrillLine(drills []drill.Drill, sessionID int64, st *store.Store, scanner *bufio.Scanner, stdout, stderr io.Writer) int {
	exitCode := 0
	shared, err := session.NewDrill(session.DrillConfig{
		Drills: drills,
		Record: func(sub store.Submission) error {
			err := st.Record(sessionID, sub)
			if err != nil {
				fmt.Fprintf(stderr, "log: %v\n", err)
			}
			return err
		},
	})
	if err != nil {
		fmt.Fprintf(stderr, "drill: %v\n", err)
		return 1
	}
	for {
		state := shared.State()
		if err := printDrill(stdout, state.Current, state.Index+1, state.Total); err != nil {
			fmt.Fprintf(stderr, "drill: %v\n", err)
			exitCode = 1
			break
		}
		var raw string
		quit := false
		for {
			fmt.Fprint(stdout, "> ")
			if !scanner.Scan() {
				fmt.Fprintln(stdout)
				quit = true
				break
			}
			raw = strings.TrimSuffix(scanner.Text(), "\r")
			typed := strings.TrimSpace(raw)
			switch typed {
			case "":
				fmt.Fprintln(stdout, "Type an answer.")
				continue
			case "q", "quit":
				quit = true
			case "?":
				shared.Hint()
				if text := shared.State().HintText; text != "" {
					fmt.Fprintln(stdout, text)
				}
				continue
			case "help":
				if state.Current.Kind == drill.Reading {
					fmt.Fprintln(stdout, "Type the from and to squares (for example g1f3). q quits, ? hints, help shows this.")
				} else {
					fmt.Fprintln(stdout, "Type the move or square. q quits, ? hints, help shows this.")
				}
				continue
			}
			break
		}
		if quit {
			break
		}

		shared.Input(raw)
		shared.Submit()
		state = shared.State()
		if state.Pending {
			prompt := strings.Replace(state.Message, "[y/n]", "[y/N]", 1) + " "
			fmt.Fprint(stdout, prompt)
			if !scanner.Scan() {
				fmt.Fprintln(stdout)
				break
			}
			answer := strings.ToLower(strings.TrimSpace(scanner.Text()))
			shared.PendingAnswer(answer == "y" || answer == "yes")
			state = shared.State()
		}
		if msg := state.Message; msg != "" {
			fmt.Fprintln(stdout, msg)
		}
		finished, nextErr := shared.ReviewNext()
		if nextErr != nil {
			fmt.Fprintf(stderr, "drill: %v\n", nextErr)
			exitCode = 1
			break
		}
		if finished {
			break
		}
	}
	if shared.RecordError() != nil {
		exitCode = 1
	}
	return exitCode
}

func printDrill(w io.Writer, d drill.Drill, index, total int) error {
	pos, err := d.Position()
	if err != nil {
		return err
	}
	fmt.Fprintf(w, "\nDrill %d/%d · %s\n", index, total, strings.ReplaceAll(string(d.Kind), "_", " "))
	if d.Kind == drill.Coordinate {
		fmt.Fprint(w, board.ASCIIMarked(pos, map[chess.Square]byte{d.Square: '?'}))
	} else {
		fmt.Fprint(w, board.ASCII(pos))
		if d.Kind != drill.Reading {
			fmt.Fprintf(w, "Highlighted: %s -> %s\n", d.Move.S1(), d.Move.S2())
		}
	}
	if d.Kind == drill.Reading {
		fmt.Fprintf(w, "Enter the from and to squares for %s (for example g1f3).\n", d.SAN)
	} else {
		fmt.Fprintln(w, d.Prompt())
	}
	return nil
}

func printDrillVerdict(w io.Writer, d drill.Drill, result san.Result, outcome san.Outcome) {
	switch outcome {
	case san.Exact:
		fmt.Fprintf(w, "✓ %s\n", d.Target())
	case san.Inexact:
		fmt.Fprintf(w, "✓ %s — %s\n", d.Target(), result.Explanation)
	case san.Corrected:
		fmt.Fprintf(w, "✓ %s (corrected)\n", d.Target())
	default:
		fmt.Fprintf(w, "✗ %s\n", result.Explanation)
	}
}

func printDrillSummary(w io.Writer, summary drill.Summary) {
	if summary.Total == 0 {
		fmt.Fprintln(w, "\nNo drills attempted.")
		return
	}
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Drill summary")
	fmt.Fprintf(w, "  drills           %d\n", summary.Total)
	fmt.Fprintf(w, "  exact            %d\n", summary.Exact)
	fmt.Fprintf(w, "  inexact          %d\n", summary.Inexact)
	fmt.Fprintf(w, "  corrected        %d\n", summary.Corrected)
	fmt.Fprintf(w, "  rejected         %d\n", summary.Rejected)
	fmt.Fprintf(w, "  median           %.1fs\n", float64(summary.MedianMS)/1000)
	if len(summary.Classes) == 0 {
		return
	}
	fmt.Fprintf(w, "  worst class      %s (%d)\n", progress.ClassLabel(summary.Classes[0].Class), summary.Classes[0].Count)
	fmt.Fprintln(w)
	fmt.Fprintln(w, "  class                    errors")
	for _, item := range summary.Classes {
		fmt.Fprintf(w, "  %-24s %d\n", progress.ClassLabel(item.Class), item.Count)
	}
}
