package main

import (
	"bufio"
	"flag"
	"fmt"
	"io"
	"math/rand"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/corentings/chess/v2"

	"github.com/patrix/chess-scribe/internal/board"
	"github.com/patrix/chess-scribe/internal/drill"
	"github.com/patrix/chess-scribe/internal/hint"
	"github.com/patrix/chess-scribe/internal/progress"
	"github.com/patrix/chess-scribe/internal/san"
	"github.com/patrix/chess-scribe/internal/store"
	"github.com/patrix/chess-scribe/internal/ui/tui"
)

type attempt struct {
	outcome san.Outcome
	class   san.ErrorClass
	ms      int
}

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

	var attempts []attempt
	exitCode := 0
	if !*lineFlag && tui.Available(stdin, stdout) {
		in, _ := stdin.(*os.File)
		recorded, code, err := tui.Drill(drills, in, stdout, *noPixel, func(a tui.DrillAttempt) error {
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
		if err != nil {
			fmt.Fprintf(stderr, "tui: %v\n", err)
			exitCode = 1
		}
		for _, a := range recorded {
			attempts = append(attempts, attempt{outcome: a.Outcome, class: a.Class, ms: a.MS})
		}
		if code != 0 {
			exitCode = code
		}
	} else {
		attempts, exitCode = runDrillLine(drills, sessionID, st, bufio.NewScanner(stdin), stdout, stderr)
	}

	if err := st.EndSession(sessionID, ""); err != nil {
		fmt.Fprintf(stderr, "session: %v\n", err)
		exitCode = 1
	}
	printDrillSummary(stdout, attempts)
	return exitCode
}

func runDrillLine(drills []drill.Drill, sessionID int64, st *store.Store, scanner *bufio.Scanner, stdout, stderr io.Writer) ([]attempt, int) {
	attempts := make([]attempt, 0, len(drills))
	exitCode := 0
	for index, d := range drills {
		if err := printDrill(stdout, d, index+1, len(drills)); err != nil {
			fmt.Fprintf(stderr, "drill: %v\n", err)
			exitCode = 1
			break
		}

		var raw string
		var ms int
		hintLevel := 0
		quit := false
		for {
			fmt.Fprint(stdout, "> ")
			start := time.Now()
			if !scanner.Scan() {
				fmt.Fprintln(stdout)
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
				break
			case "?":
				if hintLevel >= hint.Levels {
					fmt.Fprintln(stdout, "No more hints.")
					continue
				}
				hintLevel++
				if text, ok := d.Hint(hintLevel); ok {
					fmt.Fprintln(stdout, text)
				}
				continue
			case "help":
				if d.Kind == drill.Reading {
					fmt.Fprintln(stdout, "Type the from and to squares (for example g1f3). q quits, ? hints, help shows this.")
				} else {
					fmt.Fprintln(stdout, "Type the move or square. q quits, ? hints, help shows this.")
				}
				continue
			}
			ms = int(time.Since(start).Milliseconds())
			break
		}
		if quit || raw == "" {
			break
		}

		result := d.Grade(raw)
		outcome := result.Outcome
		class := result.Class
		if outcome == san.Rejected && class == "" {
			class = san.Unknown
		}

		if outcome == san.Corrected {
			fmt.Fprintf(stdout, "Did you mean %s? [y/N] ", d.SAN)
			if !scanner.Scan() {
				fmt.Fprintln(stdout)
				break
			}
			answer := strings.ToLower(strings.TrimSpace(scanner.Text()))
			if answer != "y" && answer != "yes" {
				outcome = san.Rejected
				class = san.FuzzyTypo
				result = san.Result{
					Outcome:     san.Rejected,
					Class:       san.FuzzyTypo,
					Suggestion:  d.SAN,
					Explanation: "You declined the correction; the move is " + d.SAN + ".",
				}
			}
		}

		resolved, canonical := "", ""
		if outcome != san.Rejected || d.Kind == drill.Reading {
			resolved = d.UCI
			canonical = d.SAN
		}
		if err := st.Record(sessionID, store.Submission{
			Ply:          index + 1,
			FENBefore:    d.FEN,
			Typed:        raw,
			Normalized:   d.NormalizeAnswer(raw),
			ResolvedUCI:  resolved,
			CanonicalSAN: canonical,
			Outcome:      outcome,
			ErrorClass:   class,
			MSTotal:      ms,
			HintLevel:    hintLevel,
		}); err != nil {
			fmt.Fprintf(stderr, "log: %v\n", err)
			exitCode = 1
		}
		attempts = append(attempts, attempt{outcome: outcome, class: class, ms: ms})
		printDrillVerdict(stdout, d, result, outcome)
	}
	return attempts, exitCode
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

func printDrillSummary(w io.Writer, attempts []attempt) {
	if len(attempts) == 0 {
		fmt.Fprintln(w, "\nNo drills attempted.")
		return
	}
	counts := make(map[san.Outcome]int)
	classes := make(map[san.ErrorClass]int)
	times := make([]int, 0, len(attempts))
	for _, a := range attempts {
		counts[a.outcome]++
		times = append(times, a.ms)
		if a.class != "" {
			classes[a.class]++
		}
	}
	sort.Ints(times)
	median := times[len(times)/2]
	if len(times)%2 == 0 {
		median = (times[len(times)/2-1] + times[len(times)/2]) / 2
	}

	fmt.Fprintln(w)
	fmt.Fprintln(w, "Drill summary")
	fmt.Fprintf(w, "  drills           %d\n", len(attempts))
	fmt.Fprintf(w, "  exact            %d\n", counts[san.Exact])
	fmt.Fprintf(w, "  inexact          %d\n", counts[san.Inexact])
	fmt.Fprintf(w, "  corrected        %d\n", counts[san.Corrected])
	fmt.Fprintf(w, "  rejected         %d\n", counts[san.Rejected])
	fmt.Fprintf(w, "  median           %.1fs\n", float64(median)/1000)
	if len(classes) == 0 {
		return
	}
	type classCount struct {
		class san.ErrorClass
		count int
	}
	var sorted []classCount
	for class, count := range classes {
		sorted = append(sorted, classCount{class: class, count: count})
	}
	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i].count != sorted[j].count {
			return sorted[i].count > sorted[j].count
		}
		return sorted[i].class < sorted[j].class
	})
	fmt.Fprintf(w, "  worst class      %s (%d)\n", progress.ClassLabel(sorted[0].class), sorted[0].count)
	fmt.Fprintln(w)
	fmt.Fprintln(w, "  class                    errors")
	for _, c := range sorted {
		fmt.Fprintf(w, "  %-24s %d\n", progress.ClassLabel(c.class), c.count)
	}
}
