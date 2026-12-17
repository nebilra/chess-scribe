<script lang="ts">
  import type { SetupView } from "../lib/types";
  import { callState, fire } from "../lib/session.svelte";

  let { setup }: { setup: SetupView } = $props();

  let row = $state(0); // 0 level, 1 colour

  const isScoreSheet = $derived(setup.mode === "score-sheet");

  function adjust(delta: number) {
    if (row === 0) {
      void callState("SetupAdjustLevel", delta);
    } else if (delta !== 0) {
      void callState("SetupSetColor", setup.playerColor === "white" ? "black" : "white");
    }
  }

  function onkeydown(event: KeyboardEvent) {
    if (event.metaKey || event.ctrlKey || event.altKey) return;
    switch (event.key) {
      case "ArrowUp":
      case "k":
        event.preventDefault();
        row = (row + 1) % 2;
        break;
      case "ArrowDown":
      case "j":
        event.preventDefault();
        row = (row + 1) % 2;
        break;
      case "ArrowLeft":
      case "h":
        event.preventDefault();
        adjust(-1);
        break;
      case "ArrowRight":
      case "l":
        event.preventDefault();
        adjust(1);
        break;
      case "Enter":
        event.preventDefault();
        if (setup.engineReady) void fire("SetupStart");
        break;
      case "Escape":
        event.preventDefault();
        void fire("GoHome");
        break;
      default:
        break;
    }
  }
</script>

<svelte:window onkeydown={onkeydown} />

<div class="screen-inner setup-inner">
  <div class="screen-header">
    <div class="overline">Game setup</div>
    <h1 class="display-title">{setup.modeLabel}</h1>
    <p class="subtitle">
      {isScoreSheet
        ? "Three strikes. No hints, no takebacks. Every non-exact entry costs one."
        : "A game against Stockfish. Mistakes are coaching, and the game goes on."}
    </p>
  </div>

  <div class="card setup-card">
    <div class="mode-tabs" role="tablist" aria-label="Game mode">
      <button type="button" class="mode-tab" class:active={!isScoreSheet} onclick={() => fire("SetupSetMode", "free")}>
        <span class="mode-tab-title">Free Play</span>
        <span class="mode-tab-desc">coaching · hints · takebacks</span>
      </button>
      <button type="button" class="mode-tab" class:active={isScoreSheet} onclick={() => fire("SetupSetMode", "score-sheet")}>
        <span class="mode-tab-title">Score Sheet</span>
        <span class="mode-tab-desc">three strikes · strict</span>
      </button>
    </div>

    <button
      type="button"
      class="setting-row"
      class:active={row === 0}
      onclick={() => (row = 0)}
    >
      <div class="setting-label">
        <span class="faint micro">Opponent</span>
        <span class="setting-title">Level {setup.level}</span>
      </div>
      <div class="setting-control">
        <span class="btn btn-sm step-btn" role="button" tabindex="-1" aria-hidden="true" onclick={(e) => { e.stopPropagation(); void callState("SetupAdjustLevel", -1); }}>−</span>
        <input
          class="level-range"
          type="range"
          min="1"
          max="12"
          step="1"
          value={setup.level}
          aria-label="Stockfish level"
          oninput={(e) => callState("SetupSetLevel", Number(e.currentTarget.value))}
          onclick={(e) => e.stopPropagation()}
        />
        <span class="btn btn-sm step-btn" role="button" tabindex="-1" aria-hidden="true" onclick={(e) => { e.stopPropagation(); void callState("SetupAdjustLevel", 1); }}>+</span>
      </div>
      <div class="setting-note">{setup.levelBlurb} <span class="faint">· level {setup.level} of 12</span></div>
    </button>

    <button
      type="button"
      class="setting-row"
      class:active={row === 1}
      onclick={() => (row = 1)}
    >
      <div class="setting-label">
        <span class="faint micro">Colour</span>
        <span class="setting-title">{setup.playerColor === "black" ? "Black" : "White"}</span>
      </div>
      <div class="setting-control colour-control">
        <span class="btn btn-sm colour-btn" class:chosen={setup.playerColor === "white"} role="button" tabindex="-1" aria-hidden="true" onclick={(e) => { e.stopPropagation(); void callState("SetupSetColor", "white"); }}>
          <span class="player-dot white"></span> White
        </span>
        <span class="btn btn-sm colour-btn" class:chosen={setup.playerColor === "black"} role="button" tabindex="-1" aria-hidden="true" onclick={(e) => { e.stopPropagation(); void callState("SetupSetColor", "black"); }}>
          <span class="player-dot black"></span> Black
        </span>
      </div>
      <div class="setting-note">
        {setup.playerColor === "black" ? "Stockfish opens · the board flips" : "You move first · the board sits at the bottom"}
      </div>
    </button>

    <div class="setup-note">
      {#if isScoreSheet}
        Three non-exact entries end the game. No hints, no takebacks. A legal but non-canonical move is still played, in its canonical form.
      {:else}
        Any legal move is accepted; inexact notation gets a correction and still plays. Hints and takebacks live in the pause menu.
      {/if}
    </div>
    <div class="setup-faint faint">Level is fixed per game and can be changed between games.</div>
  </div>

  {#if !setup.engineReady}
    <div class="msg red setup-engine">
      Stockfish not found at <span class="mono">{setup.enginePath || "stockfish"}</span>. Install it or start with <span class="mono">--engine PATH</span>.
    </div>
  {/if}
  {#if setup.message}
    <div class="msg amber setup-engine">{setup.message}</div>
  {/if}

  <div class="setup-actions">
    <button class="btn btn-ghost" type="button" onclick={() => fire("GoHome")}>← Back <span class="kbd">Esc</span></button>
    <div class="setup-actions-right">
      <span class="key-legend">
        <span><span class="kbd">↑</span><span class="kbd">↓</span> row</span>
        <span><span class="kbd">←</span><span class="kbd">→</span> change</span>
      </span>
      <button class="btn btn-primary" type="button" disabled={!setup.engineReady} onclick={() => fire("SetupStart")}>
        Start game <span class="kbd">Enter</span>
      </button>
    </div>
  </div>
</div>

<style>
  .setup-inner {
    max-width: 900px;
  }
  .setup-card {
    padding: 18px;
    display: flex;
    flex-direction: column;
    gap: 10px;
  }
  .mode-tabs {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 8px;
    padding: 5px;
    border-radius: 12px;
    background: color-mix(in srgb, var(--bg) 50%, var(--surface));
    border: 1px solid color-mix(in srgb, var(--border) 70%, transparent);
    margin-bottom: 8px;
  }
  .mode-tab {
    border: 1px solid transparent;
    background: transparent;
    border-radius: 9px;
    padding: 10px 12px;
    text-align: left;
    display: flex;
    flex-direction: column;
    gap: 2px;
    transition: background-color 0.15s ease, border-color 0.15s ease;
  }
  .mode-tab.active {
    background: var(--surface-alt);
    border-color: color-mix(in srgb, var(--border-strong) 65%, transparent);
  }
  .mode-tab-title {
    font-weight: 600;
    font-size: 14px;
  }
  .mode-tab.active .mode-tab-title {
    color: var(--accent);
  }
  .mode-tab-desc {
    font-size: 11.5px;
    color: var(--faint);
  }
  .setting-row {
    width: 100%;
    text-align: left;
    border: 1px solid color-mix(in srgb, var(--border) 55%, transparent);
    background: color-mix(in srgb, var(--bg) 22%, transparent);
    border-radius: 12px;
    padding: 14px 16px;
    display: grid;
    grid-template-columns: 108px minmax(0, 1fr) minmax(150px, 286px);
    align-items: center;
    gap: 14px;
    transition: border-color 0.15s ease, background-color 0.15s ease;
  }
  .setting-row.active {
    border-color: var(--accent);
    background: color-mix(in srgb, var(--accent) 7%, var(--surface));
  }
  .setting-label {
    display: flex;
    flex-direction: column;
    gap: 2px;
  }
  .micro {
    font-size: 10px;
    letter-spacing: 0.12em;
    text-transform: uppercase;
  }
  .setting-title {
    font-family: var(--font-display);
    font-size: 21px;
    line-height: 1.15;
  }
  .setting-row.active .setting-title {
    color: var(--accent);
  }
  .setting-control {
    display: flex;
    align-items: center;
    gap: 10px;
    min-width: 0;
  }
  .step-btn {
    min-width: 32px;
    padding: 4px 10px;
    font-size: 16px;
    line-height: 1;
    user-select: none;
  }
  .level-range {
    flex: 1;
    min-width: 80px;
    accent-color: var(--accent);
  }
  .colour-control {
    justify-content: flex-start;
  }
  .colour-btn {
    gap: 7px;
  }
  .colour-btn.chosen {
    border-color: var(--accent);
    color: var(--accent);
  }
  .setting-note {
    font-size: 12.5px;
    color: var(--dim);
    text-align: right;
    line-height: 1.35;
  }
  .setup-note {
    margin-top: 4px;
    padding: 12px 14px;
    border-radius: 10px;
    border: 1px solid color-mix(in srgb, var(--border) 50%, transparent);
    background: color-mix(in srgb, var(--bg) 30%, transparent);
    color: var(--dim);
    font-size: 13px;
    line-height: 1.45;
  }
  .setup-faint {
    font-size: 12px;
    padding: 0 4px;
  }
  .setup-engine {
    margin-top: 14px;
  }
  .setup-actions {
    margin-top: auto;
    padding-top: 22px;
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 14px;
  }
  .setup-actions-right {
    display: flex;
    align-items: center;
    gap: 16px;
  }
  @media (max-width: 720px) {
    .setting-row {
      grid-template-columns: 1fr;
      gap: 8px;
    }
    .setting-note {
      text-align: left;
      max-width: none;
    }
  }
</style>
