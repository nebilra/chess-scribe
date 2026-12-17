<script lang="ts">
  import type { DrillSummaryView } from "../lib/types";
  import { fire } from "../lib/session.svelte";

  let { summary }: { summary: DrillSummaryView } = $props();

  const medianSeconds = $derived((summary.medianMs / 1000).toFixed(1));

  function onkeydown(event: KeyboardEvent) {
    if (event.metaKey || event.ctrlKey || event.altKey) return;
    if (event.key === "Enter" || event.key === "Escape" || event.key === " " || event.key === "q") {
      event.preventDefault();
      void fire("GoHome");
    }
  }
</script>

<svelte:window onkeydown={onkeydown} />

<div class="screen-inner summary-inner">
  <div class="screen-header">
    <div class="overline">Drill complete</div>
    <h1 class="display-title">Set summary</h1>
  </div>

  {#if summary.total === 0}
    <div class="card card-pad">
      <div class="empty-note" style="margin: 0;">No drills attempted.</div>
    </div>
  {:else}
    <div class="summary-hero card card-pad">
      <div>
        <div class="overline">{summary.total} {summary.total === 1 ? "drill" : "drills"}</div>
        <div class="summary-rate">{summary.exactRate}% <span class="hero-label muted">exact</span></div>
      </div>
      <div class="summary-median">
        <div class="stat-label">Median</div>
        <div class="median-value">{medianSeconds}s</div>
      </div>
    </div>

    <div class="card card-pad" style="margin-top: 14px;">
      <div class="section-label">Answers</div>
      <div class="summary-stats">
        <div class="stat-tile">
          <div class="stat-label">Exact</div>
          <div class="stat-value">{summary.exact}</div>
        </div>
        <div class="stat-tile">
          <div class="stat-label">Inexact</div>
          <div class="stat-value">{summary.inexact}</div>
        </div>
        <div class="stat-tile">
          <div class="stat-label">Corrected</div>
          <div class="stat-value">{summary.corrected}</div>
        </div>
        <div class="stat-tile">
          <div class="stat-label">Rejected</div>
          <div class="stat-value">{summary.rejected}</div>
        </div>
      </div>
    </div>

    <div class="card card-pad" style="margin-top: 14px;">
      <div class="section-label">Worst classes</div>
      {#if summary.classes.length === 0}
        <div class="clean-line">No mistakes in this set.</div>
      {:else}
        <table class="table" style="margin-top: 10px;">
          <thead>
            <tr><th>Class</th><th style="text-align: right;">Errors</th></tr>
          </thead>
          <tbody>
            {#each summary.classes as row}
              <tr>
                <td>{row.label}</td>
                <td class="num" style="text-align: right;">{row.count}</td>
              </tr>
            {/each}
          </tbody>
        </table>
      {/if}
    </div>
  {/if}

  <div class="summary-actions">
    <span class="key-legend"><span><span class="kbd">Enter</span> return to menu</span></span>
    <button class="btn btn-primary" type="button" onclick={() => fire("GoHome")}>Home <span class="kbd">Enter</span></button>
  </div>
</div>

<style>
  .summary-inner {
    max-width: 820px;
  }
  .summary-hero {
    display: flex;
    align-items: flex-end;
    justify-content: space-between;
    gap: 18px;
    background:
      linear-gradient(135deg, color-mix(in srgb, var(--accent) 8%, transparent), transparent 65%),
      color-mix(in srgb, var(--surface) 92%, transparent);
  }
  .summary-rate {
    font-family: var(--font-display);
    font-size: clamp(46px, 6vw, 68px);
    line-height: 1.05;
    margin-top: 4px;
  }
  .hero-label {
    font-size: 17px;
  }
  .summary-median {
    text-align: right;
  }
  .median-value {
    font-family: var(--font-display);
    font-size: 30px;
    line-height: 1.2;
  }
  .summary-stats {
    display: grid;
    grid-template-columns: repeat(4, minmax(0, 1fr));
    gap: 8px;
    margin-top: 12px;
  }
  .clean-line {
    color: var(--green);
    font-size: 13px;
    margin-top: 10px;
  }
  .summary-actions {
    margin-top: auto;
    padding-top: 20px;
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
  }
</style>
