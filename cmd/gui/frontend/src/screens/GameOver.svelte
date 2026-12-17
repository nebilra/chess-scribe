<script lang="ts">
  import type { GameOverView } from "../lib/types";
  import { fire } from "../lib/session.svelte";
  import Board from "../components/Board.svelte";
  import PlayerStrip from "../components/PlayerStrip.svelte";

  let { over }: { over: GameOverView } = $props();

  const playerSide = $derived(over.playerColor === "black" ? "black" : "white");
  const topSide = $derived(playerSide === "white" ? "black" : "white");
  const topCaptured = $derived(topSide === "white" ? over.board.capturedByWhite : over.board.capturedByBlack);
  const bottomCaptured = $derived(playerSide === "white" ? over.board.capturedByWhite : over.board.capturedByBlack);

  function materialFor(side: "white" | "black") {
    const value = side === "white" ? over.board.material : -over.board.material;
    return value > 0 ? `+${value}` : "";
  }

  const exactRate = $derived(over.stats.accepted > 0 ? `${Math.round((over.stats.exact / over.stats.accepted) * 100)}%` : "—");

  const mood = $derived.by(() => {
    const lower = over.title.toLowerCase();
    if (lower.includes("failed")) return "amber";
    if (lower.includes("you win")) return "green";
    if (lower.includes("stockfish wins") || lower.includes("resigned") || lower.includes("loss")) return "red";
    if (lower.includes("draw") || lower.includes("stalemate")) return "info";
    return "plain";
  });

  function act(action: string) {
    void fire("GameOverAction", action);
  }

  function onkeydown(event: KeyboardEvent) {
    if (event.metaKey || event.ctrlKey || event.altKey) return;
    const key = event.key;
    if (key === "Enter") {
      event.preventDefault();
      act("rematch");
      return;
    }
    if (key === "Escape" || key === "h" || key === "H") {
      event.preventDefault();
      act("home");
      return;
    }
    const lower = key.toLowerCase();
    const candidate = over.actions.find((a) => a.hint.toLowerCase() === lower);
    if (candidate) {
      event.preventDefault();
      act(candidate.action);
    }
  }
</script>

<svelte:window onkeydown={onkeydown} />

<div class="screen-inner">
  <div class="game-layout">
    <div class="game-board-col">
      <PlayerStrip side={topSide} name="Stockfish" role={`Level ${over.level}`} captured={topCaptured} material={materialFor(topSide)} />
      <Board board={over.board} />
      <PlayerStrip side={playerSide} name="You" role={playerSide === "white" ? "White" : "Black"} captured={bottomCaptured} material={materialFor(playerSide)} />
    </div>

    <div class="sidebar over-sidebar">
      <div class="card side-card result-card">
        <div class="overline">Result · {over.subtitle}</div>
        <div class="result-title {mood}">
          {over.headline}
          {#if over.result}<span class="result-word">{over.result}</span>{/if}
        </div>
        {#if over.coach}
          <div class="coach-line">✦ {over.coach}</div>
        {/if}
        <div class="stats-grid over-stats">
          <div class="stat-tile">
            <div class="stat-label">Played</div>
            <div class="stat-value">{over.stats.accepted}</div>
          </div>
          <div class="stat-tile">
            <div class="stat-label">Exact</div>
            <div class="stat-value">{exactRate}</div>
          </div>
          <div class="stat-tile">
            <div class="stat-label">{over.mode === "score-sheet" ? "Strikes" : "Errors"}</div>
            <div class="stat-value">{over.mode === "score-sheet" ? `${over.stats.strikes}/3` : over.stats.errors}</div>
          </div>
          <div class="stat-tile">
            <div class="stat-label">Streak</div>
            <div class="stat-value">{over.stats.bestStreak}</div>
          </div>
        </div>
        {#if over.stats.hints > 0}
          <div class="faint" style="font-size: 11.5px; margin-top: 8px;">{over.stats.hints} {over.stats.hints === 1 ? "hint" : "hints"} used</div>
        {/if}
      </div>

      <div class="card side-card">
        <div class="section-label">Mistakes</div>
        {#if over.mistakes.length === 0}
          <div class="clean-line">none — every move was canonical</div>
        {:else}
          <div class="mistake-list">
            {#each over.mistakes as item}
              <div class="mistake-row" title={item.note}>
                <span class="mistake-typed mono">{item.typed}</span>
                {#if item.correct}
                  <span class="faint">→</span>
                  <span class="mistake-correct mono">{item.correct}</span>
                {/if}
                {#if item.count > 1}
                  <span class="faint">×{item.count}</span>
                {/if}
              </div>
            {/each}
          </div>
        {/if}
      </div>

      {#if over.classes.length > 0}
        <div class="card side-card">
          <div class="section-label">Error classes</div>
          <div class="class-list">
            {#each over.classes as row}
              <div class="class-row">
                <span>{row.label}</span>
                <span class="mono faint">×{row.count}</span>
              </div>
            {/each}
          </div>
        </div>
      {/if}

      {#if over.pgnPath || over.pgnErr || over.note}
        <div class="card side-card meta-card">
          {#if over.pgnErr}
            <div class="msg red">PGN: {over.pgnErr}</div>
          {:else if over.pgnPath}
            <div class="faint mono" style="font-size: 12px;">PGN saved → {over.pgnPath}</div>
          {/if}
          {#if over.note}
            <div class="msg red" style="margin-top: 8px;">{over.note}</div>
          {/if}
        </div>
      {/if}

      <div class="card side-card">
        <div class="section-label">Next</div>
        <div class="over-actions">
          {#each over.actions as action}
            <button
              class="btn"
              class:btn-primary={action.primary}
              class:btn-danger={action.danger}
              type="button"
              onclick={() => act(action.action)}
            >
              {action.label}
              {#if action.hint}<span class="kbd">{action.hint}</span>{/if}
            </button>
          {/each}
        </div>
      </div>
    </div>
  </div>
</div>

<style>
  .over-sidebar {
    max-height: calc(100vh - 110px);
    overflow: auto;
    padding-right: 2px;
  }
  .result-card {
    background:
      linear-gradient(135deg, color-mix(in srgb, var(--accent) 7%, transparent), transparent 60%),
      color-mix(in srgb, var(--surface) 92%, transparent);
  }
  .result-title {
    font-family: var(--font-display);
    font-size: clamp(27px, 3vw, 38px);
    line-height: 1.1;
    margin: 8px 0 6px;
    display: flex;
    flex-direction: column;
    gap: 2px;
  }
  .result-title .result-word {
    font-size: 0.72em;
    opacity: 0.95;
  }
  .result-title.green {
    color: var(--green);
  }
  .result-title.red {
    color: var(--red);
  }
  .result-title.amber {
    color: var(--amber);
  }
  .result-title.info {
    color: var(--info);
  }
  .coach-line {
    color: var(--green);
    font-size: 13px;
    margin-bottom: 12px;
  }
  .over-stats {
    margin-top: 12px;
  }
  .clean-line {
    color: var(--green);
    font-size: 13px;
    margin-top: 10px;
  }
  .mistake-list,
  .class-list {
    display: flex;
    flex-direction: column;
    gap: 6px;
    margin-top: 10px;
  }
  .mistake-row {
    display: flex;
    align-items: baseline;
    gap: 8px;
    font-size: 13px;
  }
  .mistake-typed {
    color: var(--red);
  }
  .mistake-correct {
    color: var(--green);
  }
  .class-row {
    display: flex;
    justify-content: space-between;
    gap: 10px;
    font-size: 13px;
  }
  .meta-card {
    padding-top: 12px;
    padding-bottom: 12px;
  }
  .over-actions {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
    margin-top: 12px;
  }
</style>
