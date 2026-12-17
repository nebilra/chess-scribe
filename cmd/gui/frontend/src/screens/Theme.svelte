<script lang="ts">
  import type { Catalog, State } from "../lib/types";
  import { fire } from "../lib/session.svelte";

  let { state, catalog }: { state: State; catalog: Catalog } = $props();

  const selectedId = $derived(state.theme?.selected ?? state.themeId);
  const active = $derived(catalog.themes.find((t) => t.id === state.themeId) ?? catalog.themes[0]);
  const selectedIndex = $derived(Math.max(0, catalog.themes.findIndex((t) => t.id === selectedId)));

  function step(delta: number) {
    const n = catalog.themes.length;
    const next = (selectedIndex + delta + n) % n;
    const theme = catalog.themes[next];
    if (theme) void fire("ThemePreview", theme.id);
  }

  function onkeydown(event: KeyboardEvent) {
    if (event.metaKey || event.ctrlKey || event.altKey) return;
    switch (event.key) {
      case "ArrowUp":
      case "ArrowLeft":
      case "k":
      case "h":
        event.preventDefault();
        step(-1);
        break;
      case "ArrowDown":
      case "ArrowRight":
      case "j":
      case "l":
        event.preventDefault();
        step(1);
        break;
      case "Enter":
        event.preventDefault();
        void fire("ThemeApply");
        break;
      case "Escape":
      case "q":
        event.preventDefault();
        void fire("ThemeCancel");
        break;
      default:
        break;
    }
  }
</script>

<svelte:window onkeydown={onkeydown} />

<div class="screen-inner">
  <div class="screen-header">
    <div class="overline">Appearance</div>
    <h1 class="display-title">Choose a theme</h1>
    <p class="subtitle">Preview applies live to every screen. Enter saves the choice locally; Esc cancels.</p>
  </div>

  <div class="theme-layout">
    <div class="card theme-list">
      {#each catalog.themes as theme}
        <button
          type="button"
          class="theme-item"
          class:selected={theme.id === selectedId}
          onclick={() => fire("ThemePreview", theme.id)}
        >
          <span class="theme-mark">▌</span>
          <span class="swatches">
            <i style={`background:${theme.colors.background}`}></i>
            <i style={`background:${theme.colors.surfaceAlt}`}></i>
            <i style={`background:${theme.colors.accent}`}></i>
            <i style={`background:${theme.colors.green}`}></i>
          </span>
          <span class="theme-name">{theme.name}</span>
          {#if theme.default}
            <span class="theme-default">default</span>
          {/if}
        </button>
      {/each}
    </div>

    <div class="card theme-preview">
      <div class="preview-head">
        <div>
          <div class="preview-name" style={`color:${active.colors.accent}`}>{active.name}</div>
          <div class="faint mono" style="font-size:11.5px;">{active.id}{active.default ? " · default" : ""}</div>
        </div>
        <div class="preview-board-sample">
          {#each Array(16) as _, i}
            {@const dark = (Math.floor(i / 4) + (i % 4)) % 2 === 1}
            <div class="mini-sq" style={`background:${dark ? active.colors.boardDark : active.colors.boardLight}`}>
              {#if i === 3}<span style={`color:${active.colors.blackFill}`}>♚</span>{/if}
              {#if i === 12}<span style={`color:${active.colors.whiteFill}`}>♔</span>{/if}
              {#if i === 6}<span style={`color:${active.colors.blackFill}`}>♟</span>{/if}
              {#if i === 9}<span style={`color:${active.colors.whiteFill}`}>♙</span>{/if}
            </div>
          {/each}
        </div>
      </div>

      <div class="section-label">Text</div>
      <div class="sample-lines">
        <div style={`color:${active.colors.green}`}>✓ e4 — exact</div>
        <div style={`color:${active.colors.amber}`}>! Nf3 — missing check</div>
        <div style={`color:${active.colors.red}`}>✗ Nd2 — ambiguous</div>
        <div style={`color:${active.colors.info}`}>hint · knight on b1</div>
        <div style={`color:${active.colors.dim}`}>a quiet line of secondary text</div>
      </div>

      <div class="section-label">Palette</div>
      <div class="palette-row">
        {#each ["surface", "surfaceAlt", "border", "accent", "info", "green", "amber", "red"] as key}
          <div class="palette-swatch" style={`background:${active.colors[key]}`} title={key}></div>
        {/each}
      </div>
      <div class="palette-row">
        {#each ["boardLight", "boardDark", "lastMove", "checkTint", "selectTint", "whiteFill", "blackFill"] as key}
          <div class="palette-swatch" style={`background:${active.colors[key]}`} title={key}></div>
        {/each}
      </div>
    </div>
  </div>

  <div class="theme-actions">
    <div class="key-legend">
      <span><span class="kbd">↑</span><span class="kbd">↓</span> preview</span>
      <span><span class="kbd">Enter</span> save</span>
      <span><span class="kbd">Esc</span> cancel</span>
    </div>
    <div class="theme-buttons">
      <button class="btn btn-ghost" type="button" onclick={() => fire("ThemeCancel")}>Cancel</button>
      <button class="btn btn-primary" type="button" onclick={() => fire("ThemeApply")}>Save theme <span class="kbd">Enter</span></button>
    </div>
  </div>
</div>

<style>
  .theme-layout {
    display: grid;
    grid-template-columns: minmax(240px, 0.8fr) minmax(0, 1.2fr);
    gap: 20px;
    align-items: start;
  }
  .theme-list {
    padding: 10px;
    display: flex;
    flex-direction: column;
    gap: 4px;
  }
  .theme-item {
    display: flex;
    align-items: center;
    gap: 10px;
    border: 1px solid transparent;
    background: transparent;
    padding: 10px 10px 10px 6px;
    border-radius: 9px;
    text-align: left;
    width: 100%;
  }
  .theme-item:hover {
    background: color-mix(in srgb, var(--surface-alt) 55%, transparent);
  }
  .theme-item.selected {
    background: var(--surface-alt);
    border-color: color-mix(in srgb, var(--border-strong) 60%, transparent);
  }
  .theme-mark {
    color: transparent;
    font-size: 13px;
  }
  .theme-item.selected .theme-mark {
    color: var(--accent);
  }
  .swatches {
    display: inline-flex;
    gap: 3px;
  }
  .swatches i {
    width: 11px;
    height: 11px;
    border-radius: 3px;
    border: 1px solid color-mix(in srgb, var(--border-strong) 50%, transparent);
    display: inline-block;
  }
  .theme-name {
    font-weight: 600;
    font-size: 14px;
  }
  .theme-item.selected .theme-name {
    color: var(--accent);
  }
  .theme-default {
    margin-left: auto;
    font-size: 10px;
    letter-spacing: 0.08em;
    text-transform: uppercase;
    color: var(--faint);
  }
  .theme-preview {
    padding: 20px 22px;
  }
  .preview-head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 16px;
    margin-bottom: 16px;
  }
  .preview-name {
    font-family: var(--font-display);
    font-size: 26px;
    line-height: 1.15;
  }
  .preview-board-sample {
    display: grid;
    grid-template-columns: repeat(4, 28px);
    grid-template-rows: repeat(4, 28px);
    border-radius: 7px;
    overflow: hidden;
    border: 1px solid var(--border);
  }
  .mini-sq {
    display: grid;
    place-items: center;
    font-family: var(--font-chess);
    font-size: 20px;
    line-height: 1;
  }
  .sample-lines {
    margin: 12px 0 18px;
    display: flex;
    flex-direction: column;
    gap: 6px;
    font-size: 13.5px;
  }
  .palette-row {
    display: flex;
    gap: 6px;
    margin-top: 12px;
  }
  .palette-swatch {
    flex: 1;
    height: 22px;
    border-radius: 6px;
    border: 1px solid color-mix(in srgb, var(--border-strong) 45%, transparent);
  }
  .theme-actions {
    margin-top: auto;
    padding-top: 22px;
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 14px;
  }
  .theme-buttons {
    display: flex;
    gap: 10px;
  }
  @media (max-width: 760px) {
    .theme-layout {
      grid-template-columns: 1fr;
    }
  }
</style>
