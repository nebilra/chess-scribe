<script lang="ts">
  import type { ProgressView } from "../lib/types";
  import { fire } from "../lib/session.svelte";

  let { progress }: { progress: ProgressView } = $props();

  function trendClass(trend: string, upGood: boolean): string {
    if (trend.startsWith("↑")) return upGood ? "trend-up" : "trend-bad";
    if (trend.startsWith("↓")) return upGood ? "trend-bad" : "trend-down";
    return "trend-flat";
  }

  function onkeydown(event: KeyboardEvent) {
    if (event.metaKey || event.ctrlKey || event.altKey) return;
    if (event.key === "Escape" || event.key === "q" || event.key === "Enter") {
      event.preventDefault();
      void fire("GoHome");
    }
  }
</script>

<svelte:window onkeydown={onkeydown} />

<div class="screen-inner">
  <div class="screen-header">
    <div class="overline">Progress · Last 30 days</div>
    <h1 class="display-title">The last 30 days, against the 30 before.</h1>
    <p class="subtitle">Every number comes from your local submission log — nothing smoothed, nothing estimated.</p>
  </div>

  <div class="metric-grid">
    <div class="card card-pad metric-card">
      <div class="overline">Exact rate</div>
      <div class="metric-line">
        <span class="metric-value">{progress.exact.value}</span>
        <span class={`metric-trend ${trendClass(progress.exact.trend, true)}`}>{progress.exact.trend}</span>
      </div>
      <div class="faint" style="font-size: 12px;">{progress.exact.sample || "—"}</div>
    </div>
    <div class="card card-pad metric-card">
      <div class="overline">Errors / 100</div>
      <div class="metric-line">
        <span class="metric-value">{progress.errors.value}</span>
        <span class={`metric-trend ${trendClass(progress.errors.trend, false)}`}>{progress.errors.trend}</span>
      </div>
      <div class="faint" style="font-size: 12px;">{progress.errors.sample || "fewer is better"}</div>
    </div>
    <div class="card card-pad metric-card">
      <div class="overline">Drill median</div>
      <div class="metric-line">
        <span class="metric-value">{progress.drill.value}</span>
        <span class={`metric-trend ${trendClass(progress.drill.trend, false)}`}>{progress.drill.trend}</span>
      </div>
      <div class="faint" style="font-size: 12px;">{progress.drill.sample || "—"}</div>
    </div>
    <div class="card card-pad metric-card">
      <div class="overline">Games completed</div>
      <div class="metric-line">
        <span class="metric-value">{progress.gamesCompleted}</span>
      </div>
      <div class="faint" style="font-size: 12px;">{progress.cleanSheets} clean {progress.cleanSheets === 1 ? "sheet" : "sheets"}</div>
    </div>
  </div>

  <div class="two-col" style="margin-top: 16px;">
    <div class="card card-pad">
      <div class="section-label">By mode</div>
      <table class="table" style="margin-top: 10px;">
        <thead>
          <tr>
            <th>Mode</th>
            <th>Exact</th>
            <th>Games</th>
            <th>Err/100</th>
            <th>Clean</th>
          </tr>
        </thead>
        <tbody>
          {#each progress.modes as row}
            <tr>
              <td>{row.label}</td>
              <td class="num" style="font-weight: 600;">{row.exact}</td>
              <td class="num">{row.games}</td>
              <td class="num">{row.errors}</td>
              <td class="num faint">{row.cleanSheets > 0 ? row.cleanSheets : "—"}</td>
            </tr>
          {/each}
        </tbody>
      </table>
      <div class="faint" style="font-size: 12px; margin-top: 12px;">
        Clean sheets are Score Sheet wins with zero strikes.
      </div>
    </div>

    <div class="card card-pad">
      <div class="section-label">Error classes</div>
      {#if progress.classes.length === 0}
        <div class="clean-line">No errors recorded in the last 30 days.</div>
      {:else}
        <div class="class-scroll">
          <table class="table" style="margin-top: 10px;">
            <thead>
              <tr>
                <th>Class</th>
                <th>Errors</th>
                <th>Trend</th>
                <th>Note</th>
              </tr>
            </thead>
            <tbody>
              {#each progress.classes as row}
                <tr>
                  <td>{row.label}</td>
                  <td class="num">{row.count}</td>
                  <td class={`num ${trendClass(row.trend, false)}`}>{row.trend}</td>
                  <td class="faint" style="font-size: 12px;">{row.note}</td>
                </tr>
              {/each}
            </tbody>
          </table>
        </div>
      {/if}
    </div>
  </div>

  <div class="progress-footer">
    <div class="key-legend">
      <span>Trends compare the last 30 days with the 30 before.</span>
    </div>
    <button class="btn" type="button" onclick={() => fire("GoHome")}>Home <span class="kbd">Esc</span></button>
  </div>
</div>

<style>
  .metric-grid {
    display: grid;
    grid-template-columns: repeat(4, minmax(0, 1fr));
    gap: 12px;
  }
  .metric-card {
    display: flex;
    flex-direction: column;
    gap: 8px;
  }
  .metric-line {
    display: flex;
    align-items: baseline;
    gap: 10px;
  }
  .metric-value {
    font-family: var(--font-display);
    font-size: 36px;
    line-height: 1.05;
  }
  .metric-trend {
    font-family: var(--font-mono);
    font-size: 13px;
    font-weight: 600;
  }
  .clean-line {
    color: var(--green);
    font-size: 13px;
    margin-top: 10px;
  }
  .class-scroll {
    max-height: 300px;
    overflow: auto;
    padding-right: 4px;
  }
  .progress-footer {
    margin-top: auto;
    padding-top: 20px;
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
  }
  @media (max-width: 900px) {
    .metric-grid {
      grid-template-columns: repeat(2, minmax(0, 1fr));
    }
  }
</style>
