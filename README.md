# chess-scribe

**Type the moves. Learn the notation.**

[![CI](https://github.com/nebilra/chess-scribe/actions/workflows/ci.yml/badge.svg)](https://github.com/nebilra/chess-scribe/actions/workflows/ci.yml)

chess-scribe is a chess notation trainer with both a terminal UI and a native
desktop GUI. You play Stockfish by writing every move in standard algebraic
notation; it grades the notation itself, not only the move, and shows you which
mistakes you keep making. Both front ends share the same engine, notation
resolver, drills, sprint, and local SQLite history.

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
- **Two front ends, one core.** Use the fast raw-terminal TUI or the Wails v3
  desktop app with a Svelte 5 interface — same modes, same progress, same
  database.
- **Local and quiet.** One binary plus Stockfish, and a local SQLite file. No
  account, no telemetry.

## Install

You need:

- A terminal of at least 72×22 for the TUI's full-screen game and Sprint. The
  menu works at 60×22; `play`, `drill`, and `progress` have `--line` fallbacks.
- [Stockfish](https://stockfishchess.org/) on `PATH`, or pass `--engine PATH`.
  Sprint, Daily, Drill, and Progress work without it.
- For the desktop GUI: Linux needs GTK4 + WebKitGTK 6.0 (for example
  `libgtk-4-1` and `libwebkitgtk-6.0-4` on Debian/Ubuntu, or `gtk4` and
  `webkitgtk6.0` on Fedora), or build the legacy GTK3 variant with `--gtk3`;
  macOS 12 or newer; Windows 10/11 with the WebView2 runtime (already present
  on current Windows). The GUI uses Wails v3's CGO-free `purego` backend, so it
  ships as a single binary with no extra shared libraries of its own.

### Prebuilt binary

Download the archives for your platform from
[Releases](https://github.com/nebilra/chess-scribe/releases). Builds are
published for the TUI (`scribe`) and the desktop GUI (`scribe-gui`) on Linux,
macOS, and Windows for amd64 and arm64.

TUI on macOS or Linux:

```sh
tar -xzf scribe_*.tar.gz   # the TUI archive you downloaded
sudo install -m 755 scribe /usr/local/bin/scribe
```

TUI on Windows: extract `scribe.exe` and add its folder to `PATH`.

GUI on Linux or Windows:

```sh
tar -xzf scribe-gui_*_linux_*.tar.gz   # or unzip scribe-gui_*_windows_*.zip
chmod +x scribe-gui
./scribe-gui                           # scribe-gui.exe on Windows
```

On macOS, extract the GUI archive and move `scribe-gui.app` to Applications
(or run `open scribe-gui.app`). The app bundle is ad-hoc built and unsigned;
if Gatekeeper blocks a downloaded build, right-click → Open or allow it in
System Settings → Privacy & Security.

### From source

Go 1.26 or newer is required (Wails v3 selects Go 1.26). Node.js 20+ with npm
is required only for the GUI frontend.

```sh
git clone https://github.com/nebilra/chess-scribe.git
cd chess-scribe
go build -trimpath -o scribe ./cmd/tui
```

Build the desktop GUI (and any release archive) with the build script:

```sh
./scripts/build.sh                         # host platform, TUI + GUI
./scripts/build.sh --os windows --arch amd64
./scripts/build.sh --os all --arch all --version 0.2.0
```

The script cross-compiles both the TUI and the Wails GUI for Linux, macOS, and
Windows on amd64 and arm64 into `dist/` archives named
`scribe_<version>_<os>_<arch>.tar.gz|.zip` and
`scribe-gui_<version>_<os>_<arch>.tar.gz|.zip`. Use
`--component tui` or `--component gui` to build one front end, and `--gtk3` to
link the Linux GUI against GTK3 + WebKit2GTK 4.1 instead of GTK4 + WebKitGTK
6.0. No C toolchain is needed thanks to the `purego` Wails backend.

To build the GUI manually:

```sh
cd cmd/gui/frontend
npm ci
npm run build
cd ../../..
CGO_ENABLED=0 go build -tags "gui,purego,production" -o scribe-gui ./cmd/gui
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

### Desktop GUI

```sh
scribe-gui
```

opens the desktop app: the same menu (Free Play, Score Sheet, Sprint, Daily,
Drill, Progress, and Theme), the same setup screen (Stockfish level 1–12 and
colour), and the same local SQLite history as the TUI. The GUI is built with
Wails v3 and Svelte 5 and reuses the core packages; only the view and input
layer differ.

Everything works end to end in the GUI:

- **Play** — type moves in SAN, auto-submit on complete moves, Enter to submit,
  corrections and ambiguity prompts with y/n, hints and takebacks in Free Play,
  three-strike Score Sheet, pause menu (hint, takeback, flip, resign, help,
  quit), result screen with mistakes/classes/PGN and rematch/next level/drill
  actions.
- **Sprint and Daily** — intro with top five, live clock and streaks, stage
  progression, miss list, daily streak and one-scored-run rule.
- **Drill** — all five types, including reading drills with clickable squares
  as well as arrow-key cursor/Enter selection, hints, corrections, and the
  end-of-set summary.
- **Progress and Themes** — the 30-day report, and live theme preview saved to
  the same `theme` setting as the TUI.
- **Same flags and data** — `--engine`, `--db`, `--pgn`, `--fen`, `--level`,
  `--color`, `--mode`, `--theme`, plus subcommands `play`, `sprint`, `daily`,
  `drill`, `progress`, `theme` (or `--start SCREEN`) to open a screen directly.
  For example:

```sh
scribe-gui play --level 6 --color black --pgn game.pgn
scribe-gui --db ~/study.db progress
scribe-gui drill --theme gruvbox
```

The GUI keeps the same keyboard model as the TUI: typing submits complete
moves automatically, Enter submits, `?` hints, `u` takes back, `↑` recalls
input, `Esc` opens the pause menu, and `Ctrl-U` clears input. In reading
drills you can click the piece and destination or use the arrow keys and
Enter. When the app is built with the `server` build tag it can also be
previewed in a browser:

```sh
CGO_ENABLED=0 go build -tags "gui,server,production" -o scribe-gui-server ./cmd/gui
WAILS_SERVER_PORT=8080 ./scribe-gui-server
```

### Terminal UI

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
Your choice is saved in the local database and applies to every screen in both
the TUI and the GUI. Any TUI or GUI command also accepts `--theme NAME`, for
example `scribe --theme gruvbox` or `scribe-gui --theme gruvbox`; run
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

`cmd/gui` is behind the `gui` build tag so the default Go commands stay
fast and work without GUI system libraries; the GUI core in `internal/ui/gui` is
tested by the same `go test ./...` run. The engine integration tests use
Stockfish when it is on `PATH` and skip otherwise. `go test -short ./...` skips
them explicitly.

Frontend checks and the GUI build:

```sh
cd cmd/gui/frontend
npm ci
npm run check
npm run build
cd ../../..
CGO_ENABLED=0 go build -tags "gui,purego,production" ./cmd/gui
go vet -tags "gui,purego,production" ./cmd/gui
```

The main packages:

| Path | Responsibility |
| --- | --- |
| `cmd/tui/` | CLI commands and flag handling |
| `cmd/gui/` | Wails v3 desktop entry point and binding service |
| `cmd/gui/frontend/` | Svelte 5 + Vite GUI view |
| `internal/ui/gui/` | GUI view-model state machine reusing the core packages |
| `internal/ui/tui/` | Full-screen TUI, layout, and board renderers |
| `internal/themes/` | Colour schemes and the shared role catalogue |
| `internal/config/` | CLI options, validation, theme resolution, engine lookup |
| `internal/session/` | Shared play, sprint/daily, and drill session state |
| `internal/board/` | Board presentation shared by both front ends |
| `internal/san/` | SAN resolver, error classes, and grading |
| `internal/game/` | Game state, move application, and PGN export |
| `internal/engine/` | Stockfish UCI adapter and level ladder |
| `internal/drill/` | Drill generation, grading, and summaries |
| `internal/sprint/` | Sprint problem generation and scoring |
| `internal/store/` | SQLite session log, finish workflows, and progress queries |
| `assets/` | Embedded piece artwork |

The product spec, including the resolver rules and the milestones, is in
[SPEC.md](SPEC.md).

Releases are built by GitHub Actions (`.github/workflows/ci.yml`). Pull
requests and pushes run the Go tests, frontend type check/build, and a GUI
build. Pushing a `v*` tag builds both the TUI and the GUI for all six targets
(Linux, macOS, Windows × amd64, arm64) with `scripts/build.sh`, writes
`checksums.txt`, and publishes a GitHub release containing:

- `scribe_<version>_<os>_<arch>.tar.gz|.zip` — TUI binary
- `scribe-gui_<version>_<os>_<arch>.tar.gz|.zip` — GUI app (`.app` on macOS)
- `checksums.txt` — SHA-256 checksums for all archives

The same build script can be run locally for any target:

```sh
./scripts/build.sh --os all --arch all --component all
```

## Contributing

Bug reports, corrections to the notation rules, and focused pull requests are
welcome. See [CONTRIBUTING.md](CONTRIBUTING.md) for the setup and the checks to
run before opening a PR.

## License

MIT © 2026 Nebil. See [LICENSE](LICENSE).
