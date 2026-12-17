<script lang="ts">
  import { onDestroy, onMount } from "svelte";
  import type { RunView } from "../lib/types";
  import { fire } from "../lib/session.svelte";
  import { formatClock, formatInt } from "../lib/theme";
  import Board from "../components/Board.svelte";

  let { run }: { run: RunView } = $props();

  let inputEl: HTMLInputElement | undefined = $state();
  let inputText = $state("");
  let lastBackend = "";
  let nowMs = $state(Date.now());
  let timer: ReturnType<typeof setInterval> | undefined;

  onMount(() => {
    timer = setInterval(() => {
      nowMs = Date.now();
    }, 100);
  });

  onDestroy(() => {
    if (timer) clearInterval(timer);
  });

  const remaining = $derived(run.running && run.deadlineUnixMs > 0 ? Math.max(0, run.deadlineUnixMs - nowMs) : run.remainingMs);
  const clockClass = $derived(remaining <= 10000 ? "red" : remaining <= 20000 ? "amber" : "info");
  const progressPct = $derived(Math.max(0, Math.min(100, (remaining / 60000) * 100)));

  $effect(() => {
    const backend = run.input ?? "";
    if (backend !== lastBackend) {
      lastBackend = backend;
      inputText = backend;
    }
  });

  $effect(() => {
    const shouldFocus = !run.confirmQuit && !run.inputLocked;
    if (shouldFocus && inputEl && document.activeElement !== inputEl) {
      inputEl.focus();
    } else if (!shouldFocus && inputEl && document.activeElement === inputEl) {
      inputEl.blur();
    }
  });

  function clean(value: string) {
    return value.replace(/[^\x20-\x7e]/g, "").slice(0, 16);
  }

  function sendInput(value: string) {
    const next = clean(value);
    if (inputEl && inputEl.value !== next) inputEl.value = next;
    inputText = next;
    lastBackend = next;
    void fire("SprintInput", next);
  }

  function onInput(event: Event) {
    sendInput((event.currentTarget as HTMLInputElement).value);
  }

  function onInputKeydown(event: KeyboardEvent) {
    if (event.ctrlKey || event.metaKey) {
      if (event.key.toLowerCase() === "u") {
        event.preventDefault();
        if (inputEl) inputEl.value = "";
        sendInput("");
      }
      return;
    }
    if (event.key === "Enter") {
      event.preventDefault();
      void fire("SprintSubmit");
    } else if (event.key === "Escape") {
      event.preventDefault();
      void fire("SprintEsc");
    }
  }

  function onkeydown(event: KeyboardEvent) {
    if (event.metaKey || event.ctrlKey || event.altKey) return;
    if (run.confirmQuit) {
      event.preventDefault();
      if (event.key === "y" || event.key === "Y") void fire("SprintConfirmQuit", true);
      else if (event.key === "n" || event.key === "N" || event.key === "Escape") void fire("SprintConfirmQuit", false);
      return;
    }
    if (event.target instanceof HTMLInputElement) return;
    if (event.key === "Enter") {
      event.preventDefault();
      void fire("SprintSubmit");
    } else if (event.key === "Escape") {
      event.preventDefault();
      void fire("SprintEsc");
    }
  }
</script>

<svelte:window onkeydown={onkeydown} />

<div class="screen-inner">
  <div class="game-layout">
    <div class="game-board-col">
      <Board board={run.board} />
    </div>

    <div class="sidebar">
      <div class="card side-card run-clock-card">
        <div class="status-row">
          <div>
            <div class="overline">{run.isDaily ? "Daily sheet" : "Sprint"} · {run.running ? run.stage : "ready"}</div>
            <div class="run-clock {clockClass}">{formatClock(remaining)}</div>
          </div>
          <div class="stage-chip">{run.stage}</div>
        </div>
        <div class="clock-bar">
          <div class="clock-fill {clockClass}" style={`width: ${progressPct}%`}></div>
        </div>
        <div class="run-score-row">
          <div>
            <div class="stat-label">Points</div>
            <div class="run-score">{formatInt(run.score)}</div>
          </div>
          <div class="run-mini-stats">
            <div class="mini-stat"><span class="stat-label">Streak</span><strong>{run.streak}</strong></div>
            <div class="mini-stat"><span class="stat-label">Best</span><strong>{run.bestStreak}</strong></div>
            <div class="mini-stat"><span class="stat-label">Exact</span><strong>{run.exact}</strong></div>
            <div class="mini-stat"><span class="stat-label">Misses</span><strong>{run.misses}</strong></div>
          </div>
        </div>
      </div>

      <div class="card side-card">
        <div class="input-label-row">
          <span class="overline">Your answer</span>
          <span class="faint" style="font-size: 11.5px;">write the highlighted move in SAN</span>
        </div>
        <div class="input-shell" class:disabled={run.inputLocked || run.confirmQuit} style="margin-top: 8px;">
          <span class="input-prefix">›</span>
          <input
            bind:this={inputEl}
            class="san-input"
            type="text"
            value={inputText}
            placeholder={run.running ? "Type the move…" : "Type the first move to start the clock."}
            autocomplete="off"
            autocapitalize="off"
            spellcheck="false"
            maxlength="16"
            disabled={run.inputLocked || run.confirmQuit}
            oninput={onInput}
            onkeydown={onInputKeydown}
            aria-label="Answer in standard algebraic notation"
          />
        </div>

        {#if run.feedback}
          <div class="msg {run.feedbackStyle} feedback-banner">{run.feedback}</div>
        {:else if !run.running}
          <div class="msg info feedback-banner">The clock starts on your first key.</div>
        {:else}
          <div class="feedback-placeholder faint">Exact answers submit automatically when complete. Enter submits now.</div>
        {/if}

        <div class="input-actions">
          <button class="btn btn-sm btn-ghost" type="button" onclick={() => fire("SprintEsc")}>
            End run <span class="kbd">Esc</span>
          </button>
        </div>
      </div>

      <div class="card side-card">
        <div class="section-label">Scoring</div>
        <div class="scoring-row">
          <span><strong style="color: var(--green);">100</strong> a move</span>
          <span><strong style="color: var(--accent);">+10</strong> per streak</span>
          <span><strong style="color: var(--red);">−50</strong> a miss</span>
        </div>
        <div class="key-legend" style="margin-top: 12px;">
          <span><span class="kbd">Enter</span> submit</span>
          <span><span class="kbd">Esc</span> end run</span>
          <span>no hints</span>
        </div>
      </div>
    </div>
  </div>
</div>

{#if run.confirmQuit}
  <div class="modal-backdrop" role="presentation">
    <div class="modal confirm-modal" role="dialog" aria-modal="true" aria-label="End run">
      <div class="overline">Confirm</div>
      <div class="modal-title" style="margin-top: 4px;">End this run?</div>
      <p class="muted" style="margin-top: 10px;">The score will not be saved.</p>
      <div class="modal-actions">
        <button class="btn" type="button" onclick={() => fire("SprintConfirmQuit", false)}>Keep running <span class="kbd">N</span></button>
        <button class="btn btn-danger" type="button" onclick={() => fire("SprintConfirmQuit", true)}>End run <span class="kbd">Y</span></button>
      </div>
    </div>
  </div>
{/if}

<style>
  .run-clock-card {
    background:
      linear-gradient(135deg, color-mix(in srgb, var(--accent) 7%, transparent), transparent 65%),
      color-mix(in srgb, var(--surface) 92%, transparent);
  }
  .run-clock {
    font-family: var(--font-display);
    font-size: 58px;
    line-height: 1.05;
    font-variant-numeric: tabular-nums;
    margin-top: 2px;
  }
  .run-clock.info {
    color: var(--info);
  }
  .run-clock.amber {
    color: var(--amber);
  }
  .run-clock.red {
    color: var(--red);
  }
  .stage-chip {
    font-size: 11px;
    letter-spacing: 0.06em;
    color: var(--dim);
    border: 1px solid var(--border);
    background: color-mix(in srgb, var(--bg) 35%, var(--surface));
    border-radius: 999px;
    padding: 4px 10px;
    white-space: nowrap;
    align-self: flex-start;
    margin-top: 4px;
  }
  .clock-bar {
    height: 6px;
    border-radius: 999px;
    background: color-mix(in srgb, var(--bg) 45%, var(--surface-alt));
    overflow: hidden;
    margin-top: 12px;
  }
  .clock-fill {
    height: 100%;
    border-radius: inherit;
    transition: width 0.16s linear, background-color 0.2s ease;
  }
  .clock-fill.info {
    background: var(--info);
  }
  .clock-fill.amber {
    background: var(--amber);
  }
  .clock-fill.red {
    background: var(--red);
  }
  .run-score-row {
    display: flex;
    align-items: flex-end;
    justify-content: space-between;
    gap: 14px;
    margin-top: 14px;
  }
  .run-score {
    font-family: var(--font-display);
    font-size: 34px;
    line-height: 1.1;
    color: var(--text);
  }
  .run-mini-stats {
    display: grid;
    grid-template-columns: repeat(4, auto);
    gap: 12px;
  }
  .mini-stat {
    display: flex;
    flex-direction: column;
    gap: 2px;
    text-align: right;
  }
  .mini-stat strong {
    font-family: var(--font-mono);
    font-size: 15px;
    font-weight: 600;
  }
  .input-label-row {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 10px;
  }
  .feedback-banner {
    margin-top: 10px;
    animation: slide-up 0.14s ease;
  }
  .feedback-placeholder {
    margin-top: 10px;
    font-size: 12.5px;
    min-height: 20px;
  }
  .input-actions {
    display: flex;
    justify-content: flex-end;
    margin-top: 10px;
  }
  .scoring-row {
    display: flex;
    gap: 16px;
    flex-wrap: wrap;
    font-size: 13px;
    color: var(--dim);
    margin-top: 12px;
  }
  .confirm-modal {
    width: min(100%, 440px);
  }
</style>
