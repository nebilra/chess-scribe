<script lang="ts">
  import type { Catalog, SprintIntroView } from "../lib/types";
  import { fire } from "../lib/session.svelte";
  import ScoreTable from "../components/ScoreTable.svelte";

  let {
    intro,
    catalog,
    onhelp,
  }: {
    intro: SprintIntroView;
    catalog: Catalog;
    onhelp: () => void;
  } = $props();

  function onkeydown(event: KeyboardEvent) {
    if (event.metaKey || event.ctrlKey || event.altKey) return;
    switch (event.key) {
      case "Enter":
        event.preventDefault();
        void fire("SprintStart");
        break;
      case "Escape":
        event.preventDefault();
        void fire("GoHome");
        break;
      case "?":
        event.preventDefault();
        onhelp();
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
  <div class="screen-header">
    <div class="overline">Train · Sprint</div>
    <h1 class="display-title">Sixty seconds. One score.</h1>
    <p class="subtitle">A run of sparse positions. Read the highlighted move and write its SAN before the clock runs out.</p>
  </div>

  <div class="two-col">
    <div class="card card-pad">
      <div class="section-label">How it scores</div>
      <div class="score-rules">
        <div class="score-rule"><span class="rule-key">100</span><span>an exact move</span></div>
        <div class="score-rule"><span class="rule-key">+10</span><span>each point of streak, up to +100</span></div>
        <div class="score-rule"><span class="rule-key">−50</span><span>a miss; the streak resets</span></div>
      </div>
      <p class="muted" style="margin-top: 16px; font-size: 13px;">
        The clock starts on your first key. Difficulty steps from single pieces to captures, checks and special moves, disambiguation, and back down after a miss. No engine needed.
      </p>
      <div class="start-note">Press <span class="kbd">Enter</span> when you are ready.</div>
      <div class="intro-actions">
        <button class="btn btn-ghost" type="button" onclick={() => fire("GoHome")}>← Back <span class="kbd">Esc</span></button>
        <button class="btn btn-primary" type="button" onclick={() => fire("SprintStart")}>Start run <span class="kbd">Enter</span></button>
      </div>
    </div>

    <div class="card card-pad">
      <div class="section-label">Top runs</div>
      <div style="margin-top: 12px;">
        <ScoreTable top={intro.top} />
      </div>
      <div class="faint" style="font-size: 11.5px; margin-top: 14px;">
        Daily sheets are kept out of this top five; they have their own shelf. Duration {intro.durationSeconds} seconds.
      </div>
    </div>
  </div>

  <div class="intro-footer key-legend">
    <span><span class="kbd">Enter</span> start</span>
    <span><span class="kbd">Esc</span> back</span>
    <span><span class="kbd">?</span> help</span>
    <span><span class="kbd">q</span> quit</span>
  </div>
</div>

<style>
  .score-rules {
    display: flex;
    flex-direction: column;
    gap: 10px;
    margin-top: 14px;
  }
  .score-rule {
    display: flex;
    align-items: baseline;
    gap: 14px;
    font-size: 14px;
  }
  .rule-key {
    color: var(--accent);
    font-family: var(--font-mono);
    font-weight: 700;
    font-size: 16px;
    min-width: 46px;
  }
  .start-note {
    color: var(--accent);
    font-size: 13px;
    margin-top: 18px;
  }
  .intro-actions {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 12px;
    margin-top: 16px;
  }
  .intro-footer {
    margin-top: auto;
    padding-top: 22px;
  }
</style>
