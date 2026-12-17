<script lang="ts">
  import type { Catalog, HomeView } from "../lib/types";
  import { fire } from "../lib/session.svelte";

  let {
    home,
    catalog,
    onhelp,
  }: {
    home: HomeView;
    catalog: Catalog;
    onhelp: () => void;
  } = $props();

  const groups = [
    {
      heading: "Play",
      items: [
        { label: "Free Play", desc: "a game. mistakes are coaching.", choice: "free" },
        { label: "Score Sheet", desc: "three strikes. every move counts.", choice: "score-sheet" },
      ],
    },
    {
      heading: "Train",
      items: [
        { label: "Sprint", desc: "60 seconds. one score.", choice: "sprint" },
        { label: "Daily", desc: "one sheet a day. keep the streak.", choice: "daily" },
        { label: "Drill", desc: "targeted practice.", choice: "drill" },
        { label: "Progress", desc: "your last 30 days.", choice: "progress" },
      ],
    },
    {
      heading: "Appearance",
      items: [{ label: "Theme", desc: "change the colour scheme.", choice: "theme" }],
    },
  ];

  const items = groups.flatMap((g) => g.items);
  let selected = $state(0);
  const selectedChoice = $derived(items[selected]?.choice ?? "free");

  function choose(choice: string) {
    void fire("HomeChoose", choice);
  }

  function onkeydown(event: KeyboardEvent) {
    if (event.metaKey || event.ctrlKey || event.altKey) return;
    switch (event.key) {
      case "ArrowDown":
      case "j":
        event.preventDefault();
        selected = (selected + 1) % items.length;
        break;
      case "ArrowUp":
      case "k":
        event.preventDefault();
        selected = (selected - 1 + items.length) % items.length;
        break;
      case "Enter":
        event.preventDefault();
        choose(selectedChoice);
        break;
      case "t":
        event.preventDefault();
        choose("theme");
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
    <div class="overline">Training table</div>
    <h1 class="display-title">Type the moves. Learn the notation.</h1>
    <p class="subtitle">Every move is written in standard algebraic notation and graded at once — the move, the spelling, the why.</p>
  </div>

  <div class="two-col home-grid">
    <div class="card home-menu">
      {#each groups as group, gi}
        <div class="menu-group" class:first={gi === 0}>
          <div class="section-label">{group.heading}</div>
          {#each group.items as item}
            {@const index = items.findIndex((x) => x.choice === item.choice)}
            <button
              type="button"
              class="menu-item"
              class:selected={index === selected}
              onclick={() => {
                selected = index;
                choose(item.choice);
              }}
              onmouseenter={() => (selected = index)}
            >
              <span class="menu-mark">▌</span>
              <span class="menu-label">{item.label}</span>
              <span class="menu-desc">{item.desc}</span>
              <span class="menu-enter kbd">Enter</span>
            </button>
          {/each}
        </div>
      {/each}
    </div>

    <div class="home-side">
      <div class="card card-pad status-card">
        <div class="section-label">Your library</div>
        <div class="stats-line">{home.stats}</div>
        <div class="engine-line" class:missing={!home.engineReady}>
          <span class="status-dot" class:ready={home.engineReady}></span>
          <span>{home.engineLine}</span>
        </div>
        {#if home.newPlayer}
          <div class="new-note">New here? Press <span class="kbd">?</span> for the notation and keys reference.</div>
        {/if}
      </div>

      <div class="card card-pad">
        <div class="section-label">The loop</div>
        <div class="loop-steps">
          <div class="loop-step"><span class="step-num">1</span><div><strong>Type a move in SAN</strong><span class="muted">Every move is written, not dragged.</span></div></div>
          <div class="loop-step"><span class="step-num">2</span><div><strong>It is graded at once</strong><span class="muted">Exact, inexact, corrected, or rejected with the reason.</span></div></div>
          <div class="loop-step"><span class="step-num">3</span><div><strong>Errors become drills</strong><span class="muted">Your own mistakes come back until they stop.</span></div></div>
        </div>
      </div>

      <div class="card card-pad tip-card">
        <div class="section-label">A tip</div>
        <p class="tip-text">{home.tip}</p>
        <div class="tip-foot faint">● local-first · no account · {catalog.appName}</div>
      </div>
    </div>
  </div>

  <div class="home-footer">
    <div class="key-legend">
      <span><span class="kbd">↑</span><span class="kbd">↓</span> select</span>
      <span><span class="kbd">Enter</span> open</span>
      <span><span class="kbd">t</span> theme</span>
      <span><span class="kbd">?</span> help</span>
      <span><span class="kbd">q</span> quit</span>
    </div>
    <button class="btn btn-ghost btn-sm" type="button" onclick={() => fire("Quit")}>Quit</button>
  </div>
</div>

<style>
  .home-grid {
    align-items: start;
  }
  .home-menu {
    padding: 14px 12px 18px;
  }
  .menu-group {
    padding: 10px 6px 4px;
  }
  .menu-group.first {
    padding-top: 4px;
  }
  .menu-group .section-label {
    padding: 0 8px 6px;
  }
  .menu-item {
    width: 100%;
    display: grid;
    grid-template-columns: 18px minmax(112px, auto) 1fr auto;
    align-items: center;
    gap: 10px;
    text-align: left;
    border: 1px solid transparent;
    background: transparent;
    border-radius: 10px;
    padding: 10px 10px 10px 6px;
    color: var(--text);
    transition: background-color 0.12s ease, border-color 0.12s ease;
  }
  .menu-item .menu-mark {
    color: transparent;
    font-size: 14px;
    line-height: 1;
  }
  .menu-item.selected {
    background: var(--surface-alt);
    border-color: color-mix(in srgb, var(--border-strong) 60%, transparent);
  }
  .menu-item.selected .menu-mark {
    color: var(--accent);
  }
  .menu-item.selected .menu-label {
    color: var(--accent);
  }
  .menu-label {
    font-size: 15px;
    font-weight: 600;
    letter-spacing: 0.01em;
  }
  .menu-desc {
    color: var(--faint);
    font-size: 13px;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .menu-item.selected .menu-desc {
    color: var(--dim);
  }
  .menu-enter {
    opacity: 0;
    transition: opacity 0.12s ease;
  }
  .menu-item.selected .menu-enter {
    opacity: 1;
  }
  .home-side {
    display: flex;
    flex-direction: column;
    gap: 14px;
  }
  .status-card {
    display: flex;
    flex-direction: column;
    gap: 10px;
  }
  .stats-line {
    font-family: var(--font-display);
    font-size: 22px;
    line-height: 1.25;
    color: var(--text);
  }
  .engine-line {
    display: flex;
    align-items: center;
    gap: 8px;
    font-size: 13px;
    color: var(--dim);
  }
  .engine-line.missing {
    color: var(--amber);
  }
  .status-dot {
    width: 8px;
    height: 8px;
    border-radius: 50%;
    background: var(--amber);
    flex: 0 0 auto;
  }
  .status-dot.ready {
    background: var(--green);
    box-shadow: 0 0 10px color-mix(in srgb, var(--green) 55%, transparent);
  }
  .new-note {
    font-size: 12.5px;
    color: var(--faint);
    padding-top: 4px;
  }
  .loop-steps {
    display: flex;
    flex-direction: column;
    gap: 12px;
    margin-top: 14px;
  }
  .loop-step {
    display: flex;
    gap: 12px;
    align-items: flex-start;
  }
  .step-num {
    width: 24px;
    height: 24px;
    border-radius: 7px;
    border: 1px solid var(--border);
    background: var(--surface-alt);
    color: var(--accent);
    font-family: var(--font-mono);
    font-size: 12px;
    font-weight: 700;
    display: grid;
    place-items: center;
    flex: 0 0 auto;
  }
  .loop-step strong {
    display: block;
    font-size: 13.5px;
    font-weight: 600;
  }
  .loop-step span {
    display: block;
    font-size: 12.5px;
  }
  .tip-text {
    margin-top: 12px;
    font-family: var(--font-display);
    font-size: 18px;
    line-height: 1.4;
    color: var(--text);
  }
  .tip-foot {
    margin-top: 14px;
    font-size: 11.5px;
    letter-spacing: 0.04em;
  }
  .home-footer {
    margin-top: auto;
    padding-top: 20px;
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
  }
</style>
