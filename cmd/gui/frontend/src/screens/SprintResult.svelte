<script lang="ts">
  import type { SprintResultView } from "../lib/types";
  import { fire } from "../lib/session.svelte";
  import { formatInt } from "../lib/theme";
  import ScoreTable from "../components/ScoreTable.svelte";
  import MissList from "../components/MissList.svelte";

  let { result }: { result: SprintResultView } = $props();

  function onkeydown(event: KeyboardEvent) {
    if (event.metaKey || event.ctrlKey || event.altKey) return;
    switch (event.key) {
      case "Enter":
      case "r":
      case "R":
        event.preventDefault();
        void fire("SprintAgain");
        break;
      case "Escape":
        event.preventDefault();
        void fire("GoHome");
        break;
      case "q":
        event.preventDefault();
        void fire("Quit");
        break;
      default:
        break;
    }
  }
</script>

<svelte:window onkeydown={onkeydown} />

<div class="screen-inner">
  <div class="screen-header result-head">
    <div>
      <div class="overline">Sprint · Run complete</div>
      <div class="result-hero-line">
        <span class="hero-score">{formatInt(result.score)}</span>
        <span class="hero-label muted">points</span>
      </div>
    </div>
    {#if result.newBest}
      <div class="new-best">★ New best</div>
    {/if}
  </div>

  <div class="two-col">
    <div class="stack">
      <div class="card card-pad">
        <div class="section-label">Run</div>
        <div class="result-stats">
          <div class="stat-tile">
            <div class="stat-label">Exact</div>
            <div class="stat-value">{result.exact}</div>
          </div>
          <div class="stat-tile">
            <div class="stat-label">Misses</div>
            <div class="stat-value">{result.misses}</div>
          </div>
          <div class="stat-tile">
            <div class="stat-label">Best streak</div>
            <div class="stat-value">{result.bestStreak}</div>
          </div>
          <div class="stat-tile">
            <div class="stat-label">Duration</div>
            <div class="stat-value">{result.durationSeconds}s</div>
          </div>
        </div>
        <div class="result-status" class:error={Boolean(result.note)}>
          {result.note ? result.note : result.saved ? "Run saved." : "Run not saved."}
        </div>
      </div>

      <div class="card card-pad">
        <div class="section-label">Misses</div>
        <MissList misses={result.missesLog} />
      </div>
    </div>

    <div class="stack">
      <div class="card card-pad">
        <div class="section-label">Top runs</div>
        <div style="margin-top: 12px;">
          <ScoreTable top={result.top} />
        </div>
      </div>
      <div class="result-actions card card-pad">
        <button class="btn btn-primary" type="button" onclick={() => fire("SprintAgain")}>Run again <span class="kbd">Enter</span></button>
        <button class="btn" type="button" onclick={() => fire("GoHome")}>Home <span class="kbd">Esc</span></button>
        <button class="btn btn-ghost" type="button" onclick={() => fire("Quit")}>Quit <span class="kbd">q</span></button>
      </div>
    </div>
  </div>
</div>

<style>
  .result-head {
    display: flex;
    align-items: flex-end;
    justify-content: space-between;
    gap: 16px;
  }
  .result-hero-line {
    display: flex;
    align-items: baseline;
    gap: 10px;
    margin-top: 2px;
  }
  .hero-score {
    font-family: var(--font-display);
    font-size: clamp(54px, 7vw, 82px);
    line-height: 1;
    letter-spacing: -0.02em;
    color: var(--text);
  }
  .hero-label {
    font-size: 16px;
  }
  .new-best {
    color: var(--green);
    border: 1px solid color-mix(in srgb, var(--green) 45%, var(--border));
    background: color-mix(in srgb, var(--green) 10%, var(--surface));
    border-radius: 999px;
    padding: 7px 14px;
    font-weight: 600;
    font-size: 13px;
    letter-spacing: 0.02em;
    white-space: nowrap;
  }
  .stack {
    display: flex;
    flex-direction: column;
    gap: 14px;
    min-width: 0;
  }
  .result-stats {
    display: grid;
    grid-template-columns: repeat(4, minmax(0, 1fr));
    gap: 8px;
    margin-top: 12px;
  }
  .result-status {
    margin-top: 12px;
    font-size: 12.5px;
    color: var(--faint);
  }
  .result-status.error {
    color: var(--red);
  }
  .result-actions {
    display: flex;
    flex-wrap: wrap;
    gap: 10px;
    align-items: center;
  }
</style>
