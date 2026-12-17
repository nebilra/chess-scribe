<script lang="ts">
  import type { DailyIntroView } from "../lib/types";
  import { fire } from "../lib/session.svelte";

  let { intro, onhelp }: { intro: DailyIntroView; onhelp: () => void } = $props();

  const completed = $derived(Boolean(intro.completed));

  function onkeydown(event: KeyboardEvent) {
    if (event.metaKey || event.ctrlKey || event.altKey) return;
    switch (event.key) {
      case "Enter":
        event.preventDefault();
        if (!completed) void fire("DailyStart");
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
    <div class="overline">Train · Daily sheet · {intro.dateLabel}</div>
    <h1 class="display-title">One sheet a day.</h1>
    <p class="subtitle">A date-seeded Sprint. The problems are the same for everyone today, and one scored run keeps the streak alive.</p>
  </div>

  <div class="two-col">
    <div class="card card-pad">
      <div class="section-label">Today's sheet</div>
      {#if completed && intro.completed}
        <div class="completed-score">
          <div class="overline">Today is done</div>
          <div class="done-number">{intro.completed.score}</div>
          <div class="muted">{intro.completed.exact} exact · best streak {intro.completed.bestStreak}</div>
        </div>
        <p class="muted" style="margin-top: 14px; font-size: 13px;">
          Today is done. Come back tomorrow, or use Sprint for practice — a day can only be scored once.
        </p>
      {:else}
        <div class="score-rules">
          <div class="score-rule"><span class="rule-key">100</span><span>an exact move</span></div>
          <div class="score-rule"><span class="rule-key">+10</span><span>each point of streak, up to +100</span></div>
          <div class="score-rule"><span class="rule-key">−50</span><span>a miss; the streak resets</span></div>
        </div>
        <p class="muted" style="margin-top: 14px; font-size: 13px;">
          The clock starts on your first key and runs for {intro.durationSeconds} seconds. Aim for at least one exact answer to record the day.
        </p>
        <div class="start-note">Press <span class="kbd">Enter</span> when you are ready.</div>
      {/if}
      <div class="intro-actions">
        <button class="btn btn-ghost" type="button" onclick={() => fire("GoHome")}>← Back <span class="kbd">Esc</span></button>
        <button class="btn btn-primary" type="button" disabled={completed} onclick={() => fire("DailyStart")}>
          {completed ? "Scored for today" : "Start today's sheet"} <span class="kbd">Enter</span>
        </button>
      </div>
    </div>

    <div class="card card-pad">
      <div class="section-label">Daily record</div>
      <div class="daily-stats">
        <div class="stat-tile">
          <div class="stat-label">Streak</div>
          <div class="stat-value">{intro.streak} {intro.streak === 1 ? "day" : "days"}</div>
        </div>
        <div class="stat-tile">
          <div class="stat-label">Daily best</div>
          <div class="stat-value">{intro.best}</div>
        </div>
        <div class="stat-tile">
          <div class="stat-label">Today</div>
          <div class="stat-value">{completed ? "Done" : "Open"}</div>
        </div>
      </div>
      <p class="muted" style="margin-top: 16px; font-size: 13px;">
        A missed day resets the streak. Daily runs live on their own shelf, separate from the Sprint top five.
      </p>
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
  .completed-score {
    margin-top: 16px;
  }
  .done-number {
    font-family: var(--font-display);
    font-size: 46px;
    line-height: 1.1;
    color: var(--accent);
    margin: 4px 0;
  }
  .daily-stats {
    display: grid;
    grid-template-columns: repeat(3, minmax(0, 1fr));
    gap: 8px;
    margin-top: 14px;
  }
  .intro-footer {
    margin-top: auto;
    padding-top: 22px;
  }
</style>
