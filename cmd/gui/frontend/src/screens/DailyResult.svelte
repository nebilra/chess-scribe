<script lang="ts">
  import type { DailyResultView } from "../lib/types";
  import { fire } from "../lib/session.svelte";
  import { formatInt } from "../lib/theme";
  import MissList from "../components/MissList.svelte";

  let { result }: { result: DailyResultView } = $props();

  function onkeydown(event: KeyboardEvent) {
    if (event.metaKey || event.ctrlKey || event.altKey) return;
    switch (event.key) {
      case "Enter":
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
      <div class="overline">Daily sheet · {result.dateLabel}</div>
      <div class="result-hero-line">
        <span class="hero-score">{formatInt(result.score)}</span>
        <span class="hero-label muted">points</span>
      </div>
    </div>
    {#if result.summary.newBest}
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
        </div>
      </div>
      <div class="card card-pad">
        <div class="section-label">Misses</div>
        <MissList misses={result.missesLog} />
      </div>
    </div>

    <div class="stack">
      <div class="card card-pad daily-summary-card">
        <div class="section-label">Daily sheet</div>
        <div class="daily-figures">
          <div class="stat-tile">
            <div class="stat-label">Streak</div>
            <div class="stat-value">{result.summary.streak} {result.summary.streak === 1 ? "day" : "days"}</div>
          </div>
          <div class="stat-tile">
            <div class="stat-label">Daily best</div>
            <div class="stat-value">{formatInt(result.summary.best)}</div>
          </div>
        </div>
        {#if result.saved}
          <div class="saved-line">Saved to today's sheet.</div>
        {/if}
        {#if result.note}
          <div class="msg red" style="margin-top: 12px;">{result.note}</div>
        {:else}
          <div class="faint" style="font-size: 12px; margin-top: 12px;">
            One scored daily run is enough. Sprint is always open for practice.
          </div>
        {/if}
      </div>
      <div class="result-actions card card-pad">
        <button class="btn btn-primary" type="button" onclick={() => fire("GoHome")}>Home <span class="kbd">Enter</span></button>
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
    grid-template-columns: repeat(3, minmax(0, 1fr));
    gap: 8px;
    margin-top: 12px;
  }
  .daily-figures {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 8px;
    margin-top: 12px;
  }
  .saved-line {
    color: var(--green);
    font-size: 13px;
    margin-top: 12px;
  }
  .result-actions {
    display: flex;
    flex-wrap: wrap;
    gap: 10px;
    align-items: center;
  }
</style>
