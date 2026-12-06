# Contributing to chess-scribe

Thanks for taking the time to improve the trainer. Bug reports, resolver
corrections, and focused pull requests are all useful.

## Before you start

- Open an issue for a reproducible bug or a sizeable feature so the approach can
  be agreed before you write code.
- Small fixes, test additions, and documentation changes can go straight to a
  pull request.
- Look at the existing code and its conventions before introducing a new
  pattern. Keep changes focused; unrelated refactors make review harder.

## Setup

You need Go 1.25 or newer. Stockfish is optional for development but required to
run the engine integration tests and to try `play`, `tune`, or hints.

```sh
git clone https://github.com/nebilra/chess-scribe.git
cd chess-scribe

go build -o scribe ./cmd/scribe

# macOS: brew install stockfish
# Debian / Ubuntu: sudo apt install stockfish
```

## Checks

Run these before opening a pull request:

```sh
gofmt -l .        # should print nothing
go vet ./...
go test ./...
go build ./...
```

`go test -short ./...` skips the Stockfish integration tests when the engine is
not available or when you want a faster loop. Tests that exercise a behaviour
change should be added alongside it.

## Code style

- Follow the structure and naming of the surrounding code.
- Keep functions and packages focused; prefer the simplest implementation that
  solves the problem.
- Comments should explain why, not restate what the code does.
- Preserve existing behaviour unless the change explicitly requires otherwise.
- Do not add dependencies for problems the standard library already solves.

## Commits and pull requests

Use conventional commit messages:

```
feat: add a new user-facing capability
fix: correct a bug
docs: change documentation only
test: add or adjust tests
ci: change the build or release workflow
chore: maintenance with no behaviour change
```

Describe what changed and why. If a change affects notation grading, include the
input move, position, expected result, and actual result so the behaviour can be
reproduced.

## License

By contributing, you agree that your contributions are licensed under the MIT
License in [LICENSE](LICENSE).
