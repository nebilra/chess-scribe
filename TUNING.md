# Stockfish level ladder — calibration

Date: **2026-11-28**
Engine: **Stockfish 19** (`stockfish` from `PATH`)
Reference: **level 4** — Skill 2, depth 2, 5000 nodes
Games per level: **20** (240 total)
Adjudication: unfinished games drawn at **300 plies**
Command: `scribe tune --level N --reference 4 --games 20 --max-plies 300`

Win rate is wins / games. Score is (wins + 0.5 × draws) / games, included because
draws are otherwise invisible in the win rate.

## Final profiles

| Level | Skill | Depth | Nodes | Move time | Limit strength | UCI_Elo |
| ---: | ---: | ---: | ---: | ---: | :---: | ---: |
| 1 | 0 | 1 | 2000 | — | — | — |
| 2 | 0 | 1 | 2000 | — | — | — |
| 3 | 2 | 1 | 5000 | — | — | — |
| 4 | 2 | 2 | 5000 | — | — | — |
| 5 | 3 | 2 | 20000 | — | — | — |
| 6 | 4 | 3 | 20000 | — | — | — |
| 7 | 5 | 4 | — | — | — | — |
| 8 | 7 | 4 | — | — | — | — |
| 9 | 20 | — | — | 1s | yes | 1800 |
| 10 | 20 | — | — | 1s | yes | 1900 |
| 11 | 20 | — | — | 1s | yes | 1950 |
| 12 | 20 | — | — | 1s | yes | 2000 |

## Results against level 4

| Level | Games | Wins | Losses | Draws | Win rate | Score | Adjudicated |
| ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| 1 | 20 | 4 | 15 | 1 | 20% | 22.5% | 1 |
| 2 | 20 | 4 | 15 | 1 | 20% | 22.5% | 1 |
| 3 | 20 | 6 | 14 | 0 | 30% | 30.0% | 0 |
| 4 | 20 | 8 | 11 | 1 | 40% | 42.5% | 1 |
| 5 | 20 | 10 | 9 | 1 | 50% | 52.5% | 1 |
| 6 | 20 | 16 | 4 | 0 | 80% | 80.0% | 0 |
| 7 | 20 | 16 | 3 | 1 | 80% | 82.5% | 1 |
| 8 | 20 | 19 | 1 | 0 | 95% | 95.0% | 0 |
| 9 | 20 | 19 | 1 | 0 | 95% | 95.0% | 0 |
| 10 | 20 | 20 | 0 | 0 | 100% | 100.0% | 0 |
| 11 | 20 | 19 | 1 | 0 | 95% | 95.0% | 0 |
| 12 | 20 | 19 | 0 | 1 | 95% | 97.5% | 1 |

## Changes from the SPEC §12 starting table

- Level 3: Skill 1 → **2**.
- Level 7: depth 3 → **4** (Skill 5 unchanged).
- Levels 9–12: UCI_Elo 1320 / 1500 / 1750 / 2000 → **1800 / 1900 / 1950 / 2000**.
- Every other profile value is unchanged.

## Findings

- The starting table had a large non-monotonic valley: level 9 (Elo 1320)
  scored 3/20 (15%) against the reference, while level 8 scored 19/20 (95%).
  The UCI_Elo floor of 1320 is much weaker than the depth-capped level 8.
  Raising the Elo band removed the valley.
- The starting table's smaller inversions (level 3 at 15% vs levels 1–2 at 20%,
  level 7 at 75% vs level 6 at 80%) were removed by raising level 3's Skill and
  level 7's depth.
- One measured inversion remains: **level 10 100% → level 11 95%** (20/20 vs
  19/20). This is a one-game difference at saturation, not a profile ordering
  problem; the Elo order is still 1900 < 1950 and the 95% confidence intervals
  overlap.
- Levels 8–12 are saturated against level 4 (95–100%). The reference cannot
  resolve their relative strength; they are ordered by UCI_Elo. Level 12 is
  limited to Elo 2000, not full-strength Stockfish, so it remains theoretically
  beatable.
- Levels 1–3 scored 20–30% against the reference and produced legal games with no
  engine errors, so the bottom of the ladder is not broken.
- Level 4's 40% self-play result (8/20) is within sampling error of the expected
  50% for two identical profiles.
- This harness measures engine-vs-engine relative strength. It does not measure
  human beatability; "beatable but not free" still needs a human play pass.

## Conclusion

The final ladder is monotonic in intended strength. The only measured exception
is the level 10 → 11 one-game inversion documented above. All twelve levels were
played 20 times against the fixed reference on 2026-11-28.
