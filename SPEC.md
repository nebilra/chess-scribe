# Notate — Product Spec v0.1

Status: draft · Nov 2026 · TUI modes updated Dec 2026
Working name: **Notate** (undecided)

---

## 1. One-liner

A terminal chess trainer where you play real games against Stockfish by *typing* every move in
algebraic notation, and it grades the notation itself — correcting you at the level of one missing
disambiguator and showing you, over weeks, that you have stopped making that mistake.

## 2. The problem

Chess notation is the literacy of the game and almost nobody teaches it deliberately. Players learn
just enough to read a score sheet and no more. The failure is specific: a player can follow a game
in a book, then be unable to write down their own game, or to say *why* `Nbd2` and not `Nd2`.

Every existing tool treats notation as an input method, not a skill:

| Tool | What it is | Why it doesn't teach |
| --- | --- | --- |
| thomas-mauran/chess-tui | Rust TUI, Stockfish, Lichess, 1.2k★ | Arrow keys + space. Notation is never produced by the player. |
| Mgrdich/TermChess | Go TUI, SAN input, easy/med/hard bots | Closest match. But bots are random/minimax, "difficulty" is a depth number, and the parser just says "invalid move". No grading, no history, no progress. |
| chess.com / Lichess | Full apps | Accept sloppy input silently. Never tell you what you should have written. |
| ChessNotate, notation trainer apps | Drill apps | Isolated drills, no game. Nothing is at stake, so nothing transfers. |
| Books, score sheets | The real thing | No feedback loop. You can write `Nd2` wrong for years. |

The gap: **nobody grades the notation while you play, and nobody tracks whether the errors are
going away.** That is a learning product, and it costs almost nothing to build once the chess is
handled by a library.

## 3. User

Primary: the author. A player who can play, wants to read chess books and record games properly, and
is willing to be slower for a month to get there.

Secondary: club players preparing for tournaments with score-sheet requirements, and anyone teaching
notation to a beginner.

What they need:

- To *produce* notation under real conditions, not just recognise it.
- To be corrected precisely, in one line, without leaving the game.
- To see the error class shrink over weeks — the only evidence that the practice worked.
- Zero setup. A terminal, a keyboard, one binary.

## 4. Principles

**P1 — Notation is the skill; chess is the context.** Every feature must make the player better at
reading or writing SAN. If a feature only makes the game nicer, it is out of scope.

**P2 — Accept generously, grade strictly.** Lenient parsing keeps the game moving. But every
accepted-but-noncanonical move is scored *inexact* and shown its canonical form. The headline
number is exact-rate, never accepted-rate.

**P3 — Diagnose, don't reject.** "Invalid move" is a failure of the tool. Every rejection names the
mistake class and the correct form: `Nd2` → *ambiguous, both knights reach d2; you'd write `Nbd2`*.

**P4 — The game generates the curriculum.** Drill positions come from the player's own rejected
submissions, not a fixed lesson list authored in advance.

**P5 — Thinking time and typing time are different things.** A hard position takes 60 seconds of
chess thought and 3 seconds of typing. Never report a single "time per move" from play. Transcription
speed is measured in drill mode only, where the move is given to you.

**P6 — No fabricated progress.** Every number derives from the submission log. Takebacks, hints and
typo-corrections are recorded, not quietly forgiven. Nothing is smoothed, estimated, or extrapolated.

**P7 — Local-first, single file.** No accounts, no sync, no network. The database is a SQLite file
in the user's data directory. Delete it and you are a beginner again.

**P8 — Never block the game.** Feedback is one line under the input. The session summary appears at
the end. A trainer that interrupts play to teach is a trainer you stop opening.

**P9 — The terminal is the honest medium.** The keyboard is the skill. A TUI has no mouse to fall back
on, the input line *is* the interface, and the whole thing starts in 50 ms.

## 5. The signature interaction

This is the product. Everything else is in service of it.

```
  a b c d e f g h
8 r . b q k b . r
7 p p p . . p p p
6 . . n . . n . .
5 . . . p . . . .
4 . . . . P . . .
3 . . N . . N . .
2 P P P P . P P P
1 R . B Q K B . R
  White to move · move 5 · 12s

  > Nd2

  ✗ Ambiguous — both knights can reach d2.
    Write: Nbd2   (the b1 knight)

  1. e4 e5  2. Nf3 Nc6  3. Bc4 Bc5  4. d3 Nf6  5. Nbd2
```

Three verdicts, three grades:

| Input | Verdict | Outcome |
| --- | --- | --- |
| `Nbd2` | `✓ Nbd2` | exact |
| `e2e4` | `✓ e4 — that's long algebraic; books use e4` | inexact (`long_algebraic`) |
| `0-0` | `✓ O-O — castling is written with letter O` | inexact (`castling_zeros`) |
| `Nd2` | `✗ Ambiguous — both knights reach d2. Write: Nbd2` | rejected (`disambiguation_missing`) |
| `Nfd2` | `✗ No knight on f can reach d2. Legal here: Nbd2, Nxd2` | rejected (`disambiguation_wrong`) |
| `e8Q` | `✓ e8=Q — promotion takes an equals sign` | inexact (`promotion_syntax`) |
| `Nf3` when the f3 square is occupied by your own pawn | `✗ Illegal — f3 is occupied. Did you mean Nf3? no.` → `Legal knight moves: Ne2, Nb1` | rejected (`chess_error`) |

The verdict line persists until the next move, is colour-coded (green / amber / red), and is the
only interruption. Errors accumulate in a session tally shown in the status bar:

```
exact 41/47 · errors 6 · disambiguation 4 · 18:32 elapsed
```

## 6. Two modes

The app is a gym and a match, sharing one instrument.

**Play mode — the match.** Full game against Stockfish at a chosen level. Measures commitment,
accuracy, and whether errors survive under pressure. Time is recorded but *not* trended, because
chess difficulty confounds it.

**Drill mode — the gym.** A position, a highlighted from-square and to-square, and an empty input
line. You already know the move; you are being tested on writing it. This is the only place where
"seconds per move" is a meaningful, trendable number — the SAN equivalent of words per minute.

Drill types:

| Drill | Setup | Trains |
| --- | --- | --- |
| `transcribe` | Legal position from a baked-in corpus of short games; one move highlighted | writing SAN for a known move |
| `ambiguity` | Position where two same-type pieces reach one square; that move highlighted | disambiguation, the #1 error class |
| `coordinate` | Square name → locate it (or square → name it) | board vision, the prerequisite |
| `error_replay` | The exact `fen_before` of your own recent rejected submissions | the player's actual mistakes, spaced |

`error_replay` is free and is principle P4 made real: the curriculum is a query over the log.

## 7. Architecture

```
┌──────────────────────────────────────────────────┐
│ Textual app                                      │
│  BoardWidget   MoveListPanel   VerdictBar        │
│  InputLine     StatusBar       SummaryScreen     │
└───────────────────────┬──────────────────────────┘
                        │ messages / events
┌───────────────────────▼──────────────────────────┐
│ GameService                                      │
│  chess.Board            rules, legal moves, SAN  │
│  SanResolver            normalization + diagnosis│
│  EngineWorker (thread)  Stockfish, cancellable   │
│  DrillGenerator         corpus + error replay    │
│  Recorder ─────────────► SQLite                  │
└──────────────────────────────────────────────────┘
```

**Why Python.** `python-chess` supplies legal move generation, `parse_san`, `san()`, PGN, and a
battle-tested UCI subprocess wrapper (`chess.engine.SimpleEngine`) with `setoption`. That removes
every part of this project that is not the product. Writing a move generator is the single most
likely way this project dies at 60%.

**Why Textual.** A real single-line input widget with cursor, editing, and history is the one piece
of TUI plumbing that is genuinely annoying to hand-roll, and the input line is the interface.

**Engine isolation.** Stockfish runs as a child process owned by a worker thread. The UI never
blocks. A search is cancellable (`engine.stop()`) so starting a new game or taking back does not
leave a stale move arriving three seconds later.

**Dependency budget:** `python-chess`, `textual`, `sqlite3` (stdlib), `tomllib` (stdlib). Nothing else.

## 8. Diagnosis ladder

The technical core, and the only part that must be exhaustively tested. Deterministic, no model.

Canonicality is defined by **round-trip against `board.san(move)`**, not by what `parse_san`
happens to tolerate — `python-chess` is deliberately lenient, so relying on its acceptance would
silently inflate the exact rate.

1. **Normalize.** Trim, collapse whitespace, `×`/`x` unify, `0-0`→`O-O`, strip `!?` annotations and
   `e.p.` suffixes, uppercase piece letters.
2. **Parse and round-trip.** `board.parse_san(s)` → `Move`; compare to `board.san(move)`.
   Equal → `exact`. Not equal → `inexact` with the canonical form shown.
3. **Long algebraic.** `/^[a-h][1-8][a-h][1-8][qrbn]?$/` matching a legal move → accept as
   `inexact` (`long_algebraic`), teach the SAN form. This is a legitimate crutch, not an error.
4. **Ambiguity.** `AmbiguousMoveError` → collect legal moves to that destination square whose SAN
   with the disambiguator removed equals the input. Found → reject as `disambiguation_missing`,
   suggest the canonical SAN and name the disambiguating file/rank in words.
5. **Suffix.** Input matches a legal SAN except for `+` / `#` presence → accept as `inexact`
   (`check_suffix` or `mate_suffix`). Do not require beginners to spot mate.
6. **Pawn-capture shorthand.** `ed5` for `exd5` → accept when the source file makes it unambiguous,
   grade `inexact` (`pawn_capture_shorthand`).
7. **Typo.** Damerau distance 1 against exactly one legal SAN → confirm: `Did you mean Nbd2? [y/N]`.
   Confirmed → `corrected` (counted separately from both exact and inexact).
8. **Piece-letter confusion.** `Kd2` when a knight could go there, `Pd4` → reject as
   `piece_letter`, name the correct letter.
9. **Otherwise.** Reject as `chess_error` or `unknown`; print the legal moves for the piece named, if
   any. The player was wrong about the chess, which is a different failure and is counted separately.

Classification splits into **notation errors** (1–8) and **chess errors** (9). These are never
summed into one "mistakes" number: they need different remediation, and conflating them is how
learning dashboards become worthless.

## 9. Data model

One table for both modes. An *attempt* is a submission; a *move* is a ply. Errors are submissions
that were not exact, which is exactly the number the player wants to see.

```sql
CREATE TABLE session (
  id           INTEGER PRIMARY KEY,
  mode         TEXT NOT NULL CHECK (mode IN ('play','drill')),
  started_at   TEXT NOT NULL,
  ended_at     TEXT,
  player_color TEXT,          -- 'white' | 'black' | NULL for drill
  level        INTEGER,
  start_fen    TEXT NOT NULL,
  result       TEXT           -- 'win' | 'loss' | 'draw' | 'abandoned' | NULL
);

CREATE TABLE submission (
  id           INTEGER PRIMARY KEY,
  session_id   INTEGER NOT NULL REFERENCES session(id),
  ply          INTEGER NOT NULL,
  fen_before   TEXT NOT NULL,
  typed        TEXT NOT NULL,        -- exactly what was entered
  normalized   TEXT,
  resolved_uci TEXT,                 -- NULL when rejected
  canonical_san TEXT,                -- board.san() of the resolved move
  outcome      TEXT NOT NULL,        -- exact | inexact | corrected | rejected
  error_class  TEXT,                 -- NULL iff outcome = 'exact'
  keystrokes   INTEGER NOT NULL DEFAULT 0,
  backspaces   INTEGER NOT NULL DEFAULT 0,
  ms_first_key INTEGER,              -- turn start → first keystroke
  ms_total     INTEGER,              -- turn start → accepted
  hint_level   INTEGER NOT NULL DEFAULT 0,
  created_at   TEXT NOT NULL
);

CREATE INDEX submission_session ON submission(session_id, ply);
```

Error classes:

```
notation:  disambiguation_missing  disambiguation_wrong  piece_letter
           capture_marker  check_suffix  mate_suffix  castling_zeros
           castling_order  promotion_syntax  pawn_capture_shorthand
           rank_file_confusion  long_algebraic  fuzzy_typo
chess:     chess_error
other:     unknown
```

Everything on the progress screen is a query over `submission`. There are no stored counters to
drift out of sync, and no separate stats table to maintain.

## 10. Metrics

Headline, in order of importance:

| Metric | Definition | Why |
| --- | --- | --- |
| **Exact rate** | `outcome='exact'` / accepted moves | The score. Lenient acceptance must never raise it. |
| **Errors per 100 moves** | non-exact submissions / accepted moves × 100 | Volume-normalized, so it survives long games. |
| **Worst error class** | class with most submissions in the window | What to drill next. Drives P4. |
| **Drill median** | median `ms_total` in `transcribe` drills | The only honest speed metric (P5). |
| **Games completed** | sessions with a terminal result | Consistency, not skill. |

Secondary and deliberately *not* trended: median `ms_total` in play mode (it measures chess, not
notation); hints used (a signal, not a score); takebacks (recorded, never hidden, never scored).

**What we deliberately do not measure:** Elo, puzzle rating, streaks, daily goals, XP. They reward
opening the app rather than getting better at notation, and they are the standard way learning apps
rot into engagement toys.

## 11. Progress screen

```
Notation — last 30 days

  exact rate        92%      ↑ 14 pts        n = 1,240 moves
  errors / 100      8.6      ↓ 5.1
  drill median      4.2s     ↓ 2.8s          n = 380 drills
  games completed   11

  class                errors   trend
  disambiguation           34   ↓
  check suffix             12   →
  piece letter              9   ↓
  castling zeros            3   ↓
  chess errors             21   —    (not a notation problem)
```

One screen, one scroll. Trend arrows compare the current 30-day window to the previous one; no
fitted curves, no projections.

## 12. Stockfish levels

`Skill Level` alone is a bad difficulty knob: it does not map to Elo, and even skill 0 finds the
occasional 2800-level tactic, which makes level 1 feel broken. Each level is a tuple, and the table
below is a *starting point to be tuned by playing*, not a specification.

| Level | Skill | Depth | Nodes | Strategy |
| --- | --- | --- | --- | --- |
| 1–2 | 0 | 1 | 2k | depth-limited, no book |
| 3–4 | 1–2 | 1–2 | 5k | |
| 5–6 | 3–4 | 2–3 | 20k | |
| 7–8 | 5–7 | 3–4 | — | |
| 9–12 | 20 | — | — | `UCI_LimitStrength=true`, `UCI_Elo` 1320–2000 |

The calibrated ladder and its measured results are recorded in `TUNING.md`.

Modern Stockfish floors `UCI_Elo` at ~1320, which is why the bottom half needs node and depth caps
instead. Tuning is a script: N games at each level against a fixed reference level, win rate reported,
adjust until monotonic and each level is beatable-but-not-free.

If tuned Stockfish still feels inhuman, the correct upgrade is **Maia** — LC0 with human-trained
weights per rating band. It is a different binary and ~100 MB of weights, so it is out of v1 and
noted in §16.

## 13. v1 scope

**In**

- Play vs Stockfish, 12 levels, player chooses colour, local only.
- Strict SAN input with lenient acceptance and the full diagnosis ladder (§8).
- One-line verdict per move, colour-coded; session error tally in the status bar.
- SQLite submission log; session summary on exit.
- Drill mode: `transcribe`, `ambiguity`, `coordinate`, `error_replay`.
- Progress screen (§11).
- PGN export of played games.
- ASCII and Unicode board toggle, coordinate labels, last-move highlight, check indicator.
- `q` quits, `?` help, `u` takeback (logged), `h` hint (logged), `↑` recalls the previous input.

**Out**

- Online play, Lichess, accounts, sync, any network call.
- Mouse support, ever (P9).
- Eval bar, engine analysis of your game, opening explorer, puzzles.
- Time controls in play mode (v2).
- PGN import and replay-drills (v2).
- Blindfold mode (v2).
- Streaks, notifications, gamification (P6, §10).
- Maia / human-like engines (v2).

## 14. Milestones

| # | Deliverable | Exit criterion |
| --- | --- | --- |
| M0 | Headless resolver | A CLI that reads a FEN and a typed move and prints outcome + error class. Golden corpus of ~100 real typos classifies correctly. No TUI. |
| M1 | Playable | Textual board, input line, Stockfish at one fixed level, legal move enforcement. A full game can be finished. |
| M2 | Instrumented | Every submission logged; session summary on exit; exact rate and errors/100 correct against hand-counted games. |
| M3 | Trainer | Drill generator, `error_replay`, progress screen. |
| M4 | Tuned | 20 games per level played; level ladder monotonic; Unicode/ASCII verified in foot, alacritty, kitty, and tmux. |

M0 before M1, always. The resolver is the only part that can be *wrong* in a way the player cannot
see, and it is a day of work with no UI.

## 15. Validation — a 30-day single-subject experiment

No users to test with, so test honestly on n=1.

- **Day 0 pre-test:** 40 items, two parallel forms (20 `transcribe`, 20 `ambiguity`), taken cold.
- **Days 1–30:** play. Minimum 20 games and 300 drills.
- **Day 30 post-test:** the other form, same conditions.

Go/no-go: exact rate and pre/post drill score both improve, and at least one error class goes to
near-zero. If the numbers do not move, the app is a chess TUI with extra steps and should be said
so out loud rather than iterated on.

The second criterion is behavioural and matters more: **is it still being opened in week 3?** A
trainer that is accurate and abandoned has failed.

## 16. Phase 2

- **Blindfold toggle** — play with the board hidden, type the move. The purest form of the skill and
  nearly free once M1 exists; it needs a "peek" affordance and a separate score.
- **PGN import + replay drills** — open a master game, hide the board, type its moves from the SAN
  text. Reading notation, the other half of literacy.
- **Time controls** — and a "blitz drill" mode: 30 moves in 3 minutes.
- **Maia engines** — human-like levels for 1100–1900.
- **Rust port** — `shakmaty` + `ratatui` + `ruci` if single-binary distribution and 5 ms startup start
  to matter. `chess-tui` is a readable reference for exactly this plumbing. Not before M4.

## 17. Risks

| Risk | Severity | Mitigation |
| --- | --- | --- |
| Time metrics are meaningless in play mode | **High** | Already designed around: speed is measured only in drill mode (P5). Do not add a play-mode clock. |
| The app is built, used for a week, abandoned | **High** | Error-replay drills make the log immediately useful; keep v1 to M3 and no further. Judge at day 30. |
| Diagnosis ladder misclassifies, teaching the wrong lesson | High | M0 golden corpus of real typos; every class has a test. A wrong diagnosis is worse than "invalid move". |
| Levels feel broken at the bottom | Medium | Tune by playing 20 games per level; fall back to Maia in v2. |
| `python-chess` leniency inflates the exact rate | Medium | Canonicality is round-trip against `board.san()`, never parser acceptance (§8). Test explicitly. |
| Unicode board breaks width in some terminals | Medium | ASCII fallback is a first-class toggle, tested in tmux, not an afterthought. |
| Terminal input handling eats keys (`q` typed into a move) | Low | Input widget captures all printable keys while focused; single-key commands only when the line is empty. |
| Scope creep toward a chess app | Medium | P1 is the gate: any feature that does not improve SAN reading/writing is cut at review. |

## 18. Open decisions

1. **Name.** "Notate" is a placeholder.
2. **Hint ladder.** What does `h` reveal — the piece to move, the destination, or the full SAN? Suggest
   three levels, but decide after playing.
3. **Whether lenient moves should be accepted at all in the last 10 moves of a game**, when the
   player is under pressure and the point is to perform. Possibly a "strict mode" toggle.
4. **Drill corpus.** Baked-in short games (~200) vs generated from random legal openings. Baked-in is
   more natural-looking; generated is smaller on disk. Start baked-in.
5. **`corrected` weighting.** Does a typo fixed via `y` count as a half-error? Leaning yes, shown as
   its own column rather than folded into either rate.
