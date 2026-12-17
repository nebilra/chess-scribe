<script lang="ts">
  import type { DrillSetupView } from "../lib/types";
  import { callState, fire } from "../lib/session.svelte";

  let { setup }: { setup: DrillSetupView } = $props();

  let row = $state(0); // 0 kind, 1 count

  function stepKind(delta: number) {
    const index = Math.max(0, setup.kinds.findIndex((k) => k.kind === setup.selectedKind));
    const n = setup.kinds.length;
    if (n === 0) return;
    const next = setup.kinds[(index + delta + n) % n];
    if (next) void callState("DrillSetupSelectKind", next.kind);
  }

  function stepCount(delta: number) {
    const index = Math.max(0, setup.counts.indexOf(setup.selectedCount));
    const n = setup.counts.length;
    if (n === 0) return;
    const next = setup.counts[(index + delta + n) % n];
    if (next !== undefined) void callState("DrillSetupSelectCount", next);
  }

  const selectedUnavailable = $derived(
    setup.kinds.find((k) => k.kind === setup.selectedKind)?.available === false,
  );

  function start() {
    void fire("DrillSetupStart");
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
        if (row === 0) stepKind(-1);
        else stepCount(-1);
        break;
      case "ArrowRight":
      case "l":
        event.preventDefault();
        if (row === 0) stepKind(1);
        else stepCount(1);
        break;
      case "Enter":
        event.preventDefault();
        start();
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

<div class="screen-inner drill-setup-inner">
  <div class="screen-header">
    <div class="overline">Train · Drill setup</div>
    <h1 class="display-title">Targeted practice</h1>
    <p class="subtitle">Practice the notation you actually use: transcription, ambiguity, coordinates, reading SAN, and your own mistakes.</p>
  </div>

  <div class="card card-pad setup-card">
    <div class="section-label">Drill set</div>

    <div class="kind-grid" class:active-row={row === 0} onclick={() => (row = 0)} role="presentation">
      {#each setup.kinds as kind}
        <button
          type="button"
          class="kind-card"
          class:selected={setup.selectedKind === kind.kind}
          class:unavailable={!kind.available}
          onclick={() => {
            row = 0;
            void callState("DrillSetupSelectKind", kind.kind);
          }}
        >
          <span class="kind-radio"></span>
          <span class="kind-text">
            <span class="kind-name">{kind.name}</span>
            <span class="kind-desc">{kind.desc}</span>
          </span>
          {#if !kind.available}
            <span class="kind-lock">needs logged mistakes</span>
          {/if}
        </button>
      {/each}
    </div>

    <div class="count-row" class:active-row={row === 1} onclick={() => (row = 1)} role="presentation">
      <div>
        <div class="overline">Count</div>
        <div class="faint" style="font-size: 12px; margin-top: 2px;">How many drills in this set.</div>
      </div>
      <div class="count-chips">
        {#each setup.counts as count}
          <button
            type="button"
            class="count-chip"
            class:selected={setup.selectedCount === count}
            onclick={() => {
              row = 1;
              void callState("DrillSetupSelectCount", count);
            }}
          >
            {count}
          </button>
        {/each}
      </div>
    </div>

    {#if !setup.errorReplayAvailable}
      <div class="faint" style="font-size: 12px; margin-top: 12px;">Error replay needs at least one logged mistake. Play a game first.</div>
    {/if}
    {#if setup.message}
      <div class="msg amber" style="margin-top: 12px;">{setup.message}</div>
    {/if}
    {#if selectedUnavailable && setup.selectedKind === "error_replay"}
      <div class="msg amber" style="margin-top: 12px;">No replayable errors yet. Play a game first.</div>
    {/if}
  </div>

  <div class="drill-actions">
    <button class="btn btn-ghost" type="button" onclick={() => fire("GoHome")}>← Back <span class="kbd">Esc</span></button>
    <div class="drill-actions-right">
      <span class="key-legend">
        <span><span class="kbd">↑</span><span class="kbd">↓</span> row</span>
        <span><span class="kbd">←</span><span class="kbd">→</span> change</span>
      </span>
      <button class="btn btn-primary" type="button" disabled={selectedUnavailable} onclick={start}>
        Start drills <span class="kbd">Enter</span>
      </button>
    </div>
  </div>
</div>

<style>
  .drill-setup-inner {
    max-width: 900px;
  }
  .setup-card {
    display: flex;
    flex-direction: column;
    gap: 14px;
  }
  .kind-grid {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 8px;
    border: 1px solid transparent;
    border-radius: 13px;
    padding: 4px;
    margin: 0 -4px;
  }
  .kind-grid.active-row {
    border-color: color-mix(in srgb, var(--accent) 55%, transparent);
    background: color-mix(in srgb, var(--accent) 5%, transparent);
  }
  .kind-card {
    display: flex;
    align-items: center;
    gap: 10px;
    text-align: left;
    border: 1px solid color-mix(in srgb, var(--border) 60%, transparent);
    background: color-mix(in srgb, var(--bg) 24%, transparent);
    border-radius: 10px;
    padding: 11px 12px;
    transition: border-color 0.15s ease, background-color 0.15s ease;
  }
  .kind-card:last-child:nth-child(odd) {
    grid-column: 1 / -1;
  }
  .kind-card:hover {
    border-color: var(--border-strong);
  }
  .kind-card.selected {
    border-color: var(--accent);
    background: color-mix(in srgb, var(--accent) 9%, var(--surface));
  }
  .kind-card.unavailable {
    opacity: 0.72;
  }
  .kind-radio {
    width: 14px;
    height: 14px;
    border-radius: 50%;
    border: 1.5px solid var(--border-strong);
    flex: 0 0 auto;
    display: grid;
    place-items: center;
  }
  .kind-card.selected .kind-radio {
    border-color: var(--accent);
  }
  .kind-card.selected .kind-radio::after {
    content: "";
    width: 7px;
    height: 7px;
    border-radius: 50%;
    background: var(--accent);
  }
  .kind-text {
    display: flex;
    flex-direction: column;
    gap: 1px;
    min-width: 0;
  }
  .kind-name {
    font-weight: 600;
    font-size: 14px;
  }
  .kind-card.selected .kind-name {
    color: var(--accent);
  }
  .kind-desc {
    font-size: 12px;
    color: var(--faint);
  }
  .kind-lock {
    margin-left: auto;
    font-size: 10px;
    letter-spacing: 0.04em;
    color: var(--amber);
    white-space: nowrap;
  }
  .count-row {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 16px;
    border: 1px solid transparent;
    border-radius: 13px;
    padding: 12px 14px;
    margin: 0 -4px;
  }
  .count-row.active-row {
    border-color: color-mix(in srgb, var(--accent) 55%, transparent);
    background: color-mix(in srgb, var(--accent) 5%, transparent);
  }
  .count-chips {
    display: flex;
    gap: 6px;
  }
  .count-chip {
    min-width: 48px;
    border-radius: 9px;
    border: 1px solid var(--border);
    background: color-mix(in srgb, var(--bg) 25%, transparent);
    padding: 7px 12px;
    font-family: var(--font-mono);
    font-size: 14px;
    color: var(--dim);
  }
  .count-chip:hover {
    border-color: var(--border-strong);
    color: var(--text);
  }
  .count-chip.selected {
    border-color: var(--accent);
    background: color-mix(in srgb, var(--accent) 14%, var(--surface));
    color: var(--accent);
    font-weight: 700;
  }
  .drill-actions {
    margin-top: auto;
    padding-top: 22px;
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 14px;
  }
  .drill-actions-right {
    display: flex;
    align-items: center;
    gap: 16px;
  }
</style>
