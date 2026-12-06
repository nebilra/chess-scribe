package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/corentings/chess/v2"

	"github.com/patrix/chess-scribe/internal/san"
)

func main() {
	os.Exit(dispatch(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func dispatch(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) > 0 {
		switch args[0] {
		case "play":
			return runPlay(args[1:], stdin, stdout, stderr)
		case "drill":
			return runDrill(args[1:], stdin, stdout, stderr)
		case "progress":
			return runProgress(args[1:], stdin, stdout, stderr)
		case "tune":
			return runTune(args[1:], stdout, stderr)
		}
	}
	return run(args, stdout, stderr)
}

func run(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("scribe", flag.ContinueOnError)
	flags.SetOutput(stderr)
	fen := flags.String("fen", "", "position in FEN")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if *fen == "" || flags.NArg() != 1 {
		fmt.Fprintln(stderr, `usage: scribe --fen "<fen>" "<input>"`)
		return 2
	}

	var pos chess.Position
	if err := pos.UnmarshalText([]byte(strings.Join(strings.Fields(*fen), " "))); err != nil {
		fmt.Fprintf(stderr, "invalid FEN: %v\n", err)
		return 2
	}

	result := san.Resolve(&pos, flags.Arg(0))
	fmt.Fprintf(stdout, "outcome: %s\n", result.Outcome)
	fmt.Fprintf(stdout, "class: %s\n", display(string(result.Class)))
	fmt.Fprintf(stdout, "canonical: %s\n", display(result.CanonicalSAN))
	fmt.Fprintf(stdout, "explanation: %s\n", result.Explanation)

	if result.Outcome == san.Rejected || result.Outcome == san.Ambiguous {
		return 1
	}
	return 0
}

func display(value string) string {
	if value == "" {
		return "-"
	}
	return value
}
