# chess-scribe

**Type the moves. Learn the notation.**

[![CI](https://github.com/nebilra/chess-scribe/actions/workflows/ci.yml/badge.svg)](https://github.com/nebilra/chess-scribe/actions/workflows/ci.yml)

chess-scribe is a terminal chess trainer. You play Stockfish by writing every
move in standard algebraic notation; it grades the notation itself, not only the
move, and shows you which mistakes you keep making.

## Demo

<!-- Add the terminal recording here when the TUI stabilises:
![chess-scribe demo](docs/demo.gif)
-->

A GIF of a full game — a correction, a hint, a takeback, and the progress
screen — will go here once the TUI is stable.

## Overview

Most chess tools accept `Nd2` and move on. chess-scribe tells you it was
ambiguous, which knight you meant, and that the answer was `Nbd2`.

- **Notation first.** Every move is typed. The grade reflects the notation, not
  just whether the move was legal.
- **Specific corrections.** Missing disambiguators, wrong piece letters, missing
  check and mate suffixes, castling zeros, promotion syntax, and more — fifteen
  error classes in all.
- **Real games.** Twelve calibrated Stockfish levels, from beginner to a
  2000 Elo cap.
- **Modes with stakes.** Free Play coaches you through mistakes; Score Sheet
  gives you three strikes. Sprint is a 60-second notation run with a local top 5.
  Daily is a date-seeded sheet with a streak.
- **Targeted practice.** Drills for transcription, ambiguity, board coordinates,
  reading the SAN onto the board, and the mistakes from your own games.
- **Visible progress.** A 30-day report tracks exact rate, errors per 100 moves,
  drill median, per-mode activity, clean Score Sheet wins, and every error class.
- **Local and quiet.** One binary plus Stockfish, and a local SQLite file. No
  account, no telemetry.

## Install

You need:

- A terminal of at least 72×22 for the full-screen game and Sprint. The menu
  works at 60×22; `play`, `drill`, and `progress` have `--line` fallbacks.
- [Stockfish](https://stockfishchess.org/) on `PATH`, or pass `--engine PATH`.
  Sprint, Daily, Drill, and Progress work without it.

### Prebuilt binary

Download the archive for your platform from
[Releases](https://github.com/nebilra/chess-scribe/releases). Builds are
published for Linux, macOS, and Windows on amd64 and arm64.

On macOS or Linux:

```sh
tar -xzf scribe_*.tar.gz   # the archive you downloaded
sudo install -m 755 scribe /usr/local/bin/scribe
```

On Windows, extract `scribe.exe` and add its folder to `PATH`.

### From source

Go 1.25 or newer is required.

```sh
git clone https://github.com/nebilra/chess-scribe.git
cd chess-scribe
go build -trimpath -o scribe ./cmd/scribe
```

### Install Stockfish

```sh
# macOS
brew install stockfish

# Debian / Ubuntu
sudo apt install stockfish

# Arch
sudo pacman -S stockfish
```

On Windows, download Stockfish from
[stockfishchess.org](https://stockfishchess.org/download/) and add it to `PATH`.
If the engine lives somewhere else, `--engine PATH` works for every command that
uses it.

## Usage

```sh
scribe
```

opens the menu: Free Play, Score Sheet, Sprint, Daily, Drill, Progress, and Theme. The game
setup screen chooses the Stockfish level (1–12) and your colour. The modes are
also available as subcommands.

### Themes

The default **Slate** scheme uses quiet blue-grey surfaces and a steel-blue
accent. The menu's **Theme** entry (or `t` on the menu) opens a live preview
picker with Tokyo Night, Gruvbox, Catppuccin Mocha, Nord, Dracula, and One Dark.
Your choice is saved in the local database and applies to every screen. Any TUI
command also accepts `--theme NAME`, for example `scribe --theme gruvbox`; run
`scribe help` for the current list of IDs.

### Play a game

```sh
scribe play                            # jump straight to game setup
scribe play --level 6 --color black    # prefill setup as a stronger Black
scribe play --mode score-sheet         # open setup for Score Sheet
scribe play --pgn game.pgn             # write the finished game as PGN
scribe play --fen "<FEN>"              # start from a position
scribe play --line                     # plain-text loop, no full-screen UI
scribe play --no-pixel                 # text board instead of piece sprites
```

You play White against level 4 by default. Type a move; the full-screen view
submits it as soon as it is complete, and Enter submits immediately. Exact moves
are accepted, inexact moves are accepted with a one-line correction, and rejected
moves are explained instead of silently ignored. The board flips automatically
when you play Black.

**Free Play** is the coaching mode: the game continues after a mistake.

**Score Sheet** is the three-strike mode. Every non-exact entry — a rejected
move, a missing disambiguator, a fuzzy typo, or an accepted correction — costs
one strike. A legal but non-canonical move is still played, in its canonical
form, so the game keeps moving and exact rate stays strict. There are no hints
and no takebacks. The third strike ends the game, and the result screen lists the
moves that cost you.

```sh
scribe play --mode score-sheet --level 6
```

Use `--db PATH` to keep a separate history, for example when trying different
levels or opening positions.

### Sprint notation

```sh
scribe sprint
```

A 60-second run of sparse positions. Each position highlights one move; write its
SAN. Exact answers score **100 + 10 per point of streak** (the bonus caps at
+100); a miss costs 50 points and resets the streak. The clock starts on your
first key. Each run is recorded in a local top 5, and the result screen lists the
misses with their canonical forms.

Sprint needs no engine. The difficulty steps from single pieces, to captures, to
checks and special moves, to disambiguation, and back down after a miss. Daily
sheets are kept out of this top five; they have their own shelf.

### Daily sheet

```sh
scribe daily
```

One date-seeded Sprint per day, with one scored run. The problems are the same
for that date, the clock starts on your first key, and the score is added to the
daily streak. The intro shows today's sheet, the current streak, and the daily
best; the result screen shows the streak after the run. A day can only be scored
once, so Sprint remains the place for extra practice.

### Drill notation

```sh
scribe drill
scribe drill --type ambiguity --count 20
scribe drill --type coordinate --seed 42
scribe drill --type error-replay
```

The five drill types are `transcribe` (write the highlighted move),
`ambiguity` (choose the correct disambiguator), `coordinate` (name the
highlighted square), `reading` (read the SAN, then play the move on the board),
and `error-replay` (retry moves you previously got wrong).
Error replay draws from your local game history, so play a game first.

Each typed answer is submitted automatically in the full-screen view, and the
answer is shown after every attempt. Reading drills use the arrow keys to move a
cursor; Enter picks the piece, then the destination. Three levels of hints are
available.

### Review progress

```sh
scribe progress
```

The report covers the last 30 days and compares it with the previous 30:
exact rate, errors per 100 moves, drill median, completed games, and a trend for
each error class. A mode table splits Free Play from Score Sheet, including
clean Score Sheet wins. It reads the same SQLite database as `play` and `drill`.

### Check a single move

```sh
scribe --fen "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1" "Nf3"
```

This prints the outcome, error class, canonical notation, and explanation
without opening the game or the database. It is useful for checking a score
sheet or scripting a batch of moves.

### TUI keys

Menu: `↑`/`↓` or `j`/`k` select, `Enter` open, `t` themes, `?` help, `q` quit. Setup and
pause screens accept `j`/`k` as well as the arrow keys. On setup screens,
`←`/`→` or `h`/`l` adjust the selected value; the level stops at 1 and 12. Help
opens as a centered overlay over the current screen.

In a game:

| Key | Action |
| --- | --- |
| Enter | Submit the current input |
| Type | Complete moves submit automatically |
| `?` | Next hint (Free Play only) |
| `u` | Take back your last move (Free Play only) |
| Esc | Pause menu: hint, takeback, flip board, resign, help, quit |
| Up | Recall the previous input |
| Page Up / Page Down | Scroll the move history |
| Ctrl-U | Clear the input |
| Ctrl-C / Ctrl-D | Quit |

In Sprint, `Enter` submits and `Esc` ends the run (with confirmation); its
result screen offers another run (`Enter`) or home (`Esc`). After a game, the
result screen offers a rematch (`Enter`), a new setup (`n`), home (`h`), quit
(`q`), and — when this game logged a replayable mistake — error-replay drills
(`d`). A clean win can offer the next level with `l`.

Reading drills use `↑↓←→` to move the cursor, `Enter` to select, and
`Backspace` to cancel. In `--line` mode, use `?` for a hint, `u` or `takeback`
to undo, `help`, and `q` to quit. Ambiguous captures ask whether you meant the
b-pawn before playing.

### Levels and tuning

Levels run from 1 to 12, with level 4 as the default. Choose one with `←`/`→`
on the game setup screen; the level stays fixed for that game and can be changed
between games. A clean win with no notation errors can suggest the next level on
the result screen; `l` starts it directly. The ladder is calibrated against a
fixed reference; the measured results and the Stockfish settings for each rung
are in [TUNING.md](TUNING.md).

Maintainers can reproduce or recalibrate a rung:

```sh
scribe tune --level 8 --reference 4 --games 20
```

## Your data

Sessions and submissions are stored in a local SQLite database:

- Linux: `$XDG_CONFIG_HOME/chess-scribe/scribe.db` (usually
  `~/.config/chess-scribe/scribe.db`)
- macOS: `~/Library/Application Support/chess-scribe/scribe.db`
- Windows: `%AppData%\chess-scribe\scribe.db`

Sprint runs, daily sheets, and their scores are stored in the same database.
Pass `--db PATH` to `play`, `sprint`, `daily`, `drill`, or `progress` to use a
different file.
PGN export is opt-in with `--pgn PATH`; nothing leaves your machine.

## Development

```sh
go build ./...
go vet ./...
go test ./...
```

The engine integration tests use Stockfish when it is on `PATH` and skip
otherwise. `go test -short ./...` skips them explicitly.

The main packages:

| Path | Responsibility |
| --- | --- |
| `cmd/scribe/` | CLI commands and flag handling |
| `internal/tui/themes/` | TUI colour schemes, one module per palette |
| `internal/san/` | SAN resolver, error classes, and grading |
| `internal/game/` | Game state, move application, and PGN export |
| `internal/tui/` | Full-screen UI, layout, and board renderers |
| `internal/engine/` | Stockfish UCI adapter and level ladder |
| `internal/drill/` | Drill generation and grading |
| `internal/sprint/` | Sprint problem generation and scoring |
| `internal/store/` | SQLite session log and progress queries |
| `assets/` | Embedded piece artwork |

The product spec, including the resolver rules and the milestones, is in
[SPEC.md](SPEC.md).

Releases are built by GitHub Actions. Pushing a `v*` tag runs the tests,
cross-compiles all six targets, writes `checksums.txt`, and publishes a GitHub
release.

## Contributing

Bug reports, corrections to the notation rules, and focused pull requests are
welcome. See [CONTRIBUTING.md](CONTRIBUTING.md) for the setup and the checks to
run before opening a PR.

## License

MIT © 2026 Nebil. See [LICENSE](LICENSE).
