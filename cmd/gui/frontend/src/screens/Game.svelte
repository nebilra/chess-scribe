<script lang="ts">
  import type { GameView, PauseOption } from "../lib/types";
  import { callState, fire } from "../lib/session.svelte";
  import Board from "../components/Board.svelte";
  import PlayerStrip from "../components/PlayerStrip.svelte";

  let { game, onhelp }: { game: GameView; onhelp: () => void } = $props();

  let inputEl: HTMLInputElement | undefined = $state();
  let historyEl: HTMLDivElement | undefined = $state();
  let inputText = $state("");
  let lastBackend = "";
  let pauseIndex = $state(0);
  let wasPaused = false;

  const playerSide = $derived(game.playerColor === "black" ? "black" : "white");
  const topSide = $derived(playerSide === "white" ? "black" : "white");
  const topCaptured = $derived(topSide === "white" ? game.board.capturedByWhite : game.board.capturedByBlack);
  const bottomCaptured = $derived(playerSide === "white" ? game.board.capturedByWhite : game.board.capturedByBlack);

  function materialFor(side: "white" | "black") {
    const value = side === "white" ? game.board.material : -game.board.material;
    return value > 0 ? `+${value}` : "";
  }


  const hintOption = $derived(game.pauseOptions.find((o) => o.action === "hint"));
  const takebackOption = $derived(game.pauseOptions.find((o) => o.action === "takeback"));
  const canHint = $derived(game.mode === "free" && !game.pending && !game.over && (hintOption?.enabled ?? false));
  const canTakeBack = $derived(game.mode === "free" && !game.pending && !game.over && (takebackOption?.enabled ?? false));

  const exactRate = $derived(game.stats.accepted > 0 ? `${Math.round((game.stats.exact / game.stats.accepted) * 100)}%` : "—");

  const movePairs = $derived.by(() => {
    const rows: { num: number; white?: string; black?: string; whiteLatest: boolean; blackLatest: boolean }[] = [];
    for (const move of game.history) {
      let row = rows[rows.length - 1];
      if (!row || move.color === "white") {
        row = { num: move.number, white: undefined, black: undefined, whiteLatest: false, blackLatest: false };
        rows.push(row);
      }
      if (move.color === "white") row.white = move.san;
      else row.black = move.san;
    }
    const last = game.history[game.history.length - 1];
    if (last && rows.length > 0) {
      const row = rows[rows.length - 1];
      if (last.color === "white") row.whiteLatest = true;
      else row.blackLatest = true;
    }
    return rows;
  });

  $effect(() => {
    const backend = game.input ?? "";
    if (backend !== lastBackend) {
      lastBackend = backend;
      inputText = backend;
    }
  });

  $effect(() => {
    const shouldFocus = game.canAct && !game.pending && !game.paused && !game.confirm;
    if (shouldFocus && inputEl && document.activeElement !== inputEl) {
      inputEl.focus();
    } else if (!shouldFocus && inputEl && document.activeElement === inputEl) {
      inputEl.blur();
    }
  });

  $effect(() => {
    if (historyEl) {
      const count = game.history.length;
      if (count >= 0) historyEl.scrollTop = historyEl.scrollHeight;
    }
  });

  $effect(() => {
    const paused = game.paused;
    if (paused && !wasPaused) pauseIndex = 0;
    wasPaused = paused;
  });

  function sendInput(value: string) {
    let clean = value.replace(/[^\x20-\x7e]/g, "").slice(0, 16);
    if (inputEl && inputEl.value !== clean) inputEl.value = clean;
    inputText = clean;
    lastBackend = clean;
    void fire("GameSetBuffer", clean);
  }

  function onInput(event: Event) {
    const target = event.currentTarget as HTMLInputElement;
    sendInput(target.value);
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
    switch (event.key) {
      case "Enter":
        event.preventDefault();
        void fire("GameSubmit");
        break;
      case "Escape":
        event.preventDefault();
        void fire("GamePause");
        break;
      case "?":
        event.preventDefault();
        void fire("GameHint");
        break;
      case "u":
        event.preventDefault();
        void fire("GameTakeBack");
        break;
      case "ArrowUp":
        event.preventDefault();
        if (game.input === "") void fire("GameRecall");
        break;
      case "PageUp":
        event.preventDefault();
        if (historyEl) historyEl.scrollBy({ top: -72, behavior: "smooth" });
        break;
      case "PageDown":
        event.preventDefault();
        if (historyEl) historyEl.scrollBy({ top: 72, behavior: "smooth" });
        break;
      default:
        break;
    }
  }

  function runPauseAction(option: PauseOption) {
    if (!option.enabled) return;
    if (option.action === "help") {
      onhelp();
      return;
    }
    void fire("GamePauseAction", option.action);
  }

  function onWindowKeydown(event: KeyboardEvent) {
    if (event.ctrlKey || event.metaKey || event.altKey) return;
    if (game.paused) {
      event.preventDefault();
      if (game.confirm) {
        if (event.key === "y" || event.key === "Y") void fire("GameConfirm", true);
        else if (event.key === "n" || event.key === "N" || event.key === "Escape") void fire("GameConfirm", false);
        return;
      }
      const options = game.pauseOptions;
      switch (event.key) {
        case "ArrowUp":
        case "k":
          if (options.length > 0) pauseIndex = (pauseIndex - 1 + options.length) % options.length;
          break;
        case "ArrowDown":
        case "j":
          if (options.length > 0) pauseIndex = (pauseIndex + 1) % options.length;
          break;
        case "Enter": {
          const option = options[pauseIndex];
          if (option) runPauseAction(option);
          break;
        }
        case "Escape":
          void fire("GamePauseAction", "resume");
          break;
        default:
          break;
      }
      return;
    }
    if (game.pending) {
      const key = event.key.toLowerCase();
      if (key === "y" || key === "n") {
        event.preventDefault();
        void fire("GamePendingAnswer", key === "y");
      }
      return;
    }
    const target = event.target;
    if (target instanceof HTMLInputElement) return; // input handles its own keys
    switch (event.key) {
      case "Escape":
        event.preventDefault();
        void fire("GamePause");
        break;
      case "Enter":
        event.preventDefault();
        void fire("GameSubmit");
        break;
      case "?":
        event.preventDefault();
        void fire("GameHint");
        break;
      case "u":
        event.preventDefault();
        void fire("GameTakeBack");
        break;
      case "ArrowUp":
        event.preventDefault();
        void fire("GameRecall");
        break;
      case "PageUp":
        event.preventDefault();
        if (historyEl) historyEl.scrollBy({ top: -72, behavior: "smooth" });
        break;
      case "PageDown":
        event.preventDefault();
        if (historyEl) historyEl.scrollBy({ top: 72, behavior: "smooth" });
        break;
      default:
        break;
    }
  }
</script>

<svelte:window onkeydown={onWindowKeydown} />

<div class="screen-inner">
  <div class="game-layout">
    <div class="game-board-col">
      <PlayerStrip side={topSide} name="Stockfish" role={`Level ${game.level}`} captured={topCaptured} material={materialFor(topSide)} />
      <Board board={game.board} />
      <PlayerStrip side={playerSide} name="You" role={playerSide === "white" ? "White" : "Black"} captured={bottomCaptured} material={materialFor(playerSide)} />
    </div>

    <div class="sidebar">
      <div class="card side-card">
        <div class="status-row">
          <div>
            <div class="overline">{game.modeLabel} · Level {game.level} · {game.playerColor === "black" ? "Black" : "White"}</div>
            <div class="status-title">
              {#if game.thinking}
                Stockfish thinking<span class="thinking-dots"><i></i><i></i><i></i></span>
              {:else if game.playerTurn}
                Your move
              {:else}
                Stockfish to move
              {/if}
            </div>
          </div>
          <div class="status-right">
            {#if game.maxStrikes > 0}
              <div class="strikes" title="Score Sheet strikes">
                {#each Array(game.maxStrikes) as _, i}
                  <span class="strike-pip" class:filled={i < game.strikes}></span>
                {/each}
                <span class="faint strikes-label">{game.strikes}/{game.maxStrikes}</span>
              </div>
            {/if}
          </div>
        </div>
        {#if game.engineText}
          <div class="engine-text mono">{game.engineText}</div>
        {/if}
      </div>

      <div class="card side-card">
        {#if game.pending}
          <div class="pending-card">
            <div class="overline">Check your notation</div>
            <div class="pending-message">{game.message}</div>
            {#if game.pending.kind === "ambiguous"}
              <p class="pending-hint muted">Press <span class="kbd">y</span> for the first reading or <span class="kbd">n</span> for the second.</p>
            {:else}
              <p class="pending-hint muted">Press <span class="kbd">y</span> to play the corrected form or <span class="kbd">n</span> to skip it.</p>
            {/if}
            <div class="pending-actions">
              <button class="btn btn-primary btn-sm" type="button" onclick={() => fire("GamePendingAnswer", true)}>Yes <span class="kbd">y</span></button>
              <button class="btn btn-sm" type="button" onclick={() => fire("GamePendingAnswer", false)}>No <span class="kbd">n</span></button>
            </div>
          </div>
        {:else if game.message}
          <div class="msg {game.messageStyle} game-message">{game.message}</div>
        {/if}

        {#if game.hintText}
          <div class="msg info hint-box"><span class="hint-tag">Hint</span><span>{game.hintText}</span></div>
        {/if}

        <div class="input-block">
          <div class="input-label-row">
            <span class="overline">Your move</span>
            <span class="hint-pips" title="Hints used this move">
              {#each Array(game.maxHints) as _, i}
                <i class:on={i < game.hintLevel}></i>
              {/each}
            </span>
          </div>
          <div class="input-shell" class:disabled={!game.canAct || Boolean(game.pending)}>
            <span class="input-prefix">›</span>
            <input
              bind:this={inputEl}
              class="san-input"
              type="text"
              value={inputText}
              placeholder={game.playerTurn ? "Type a move in SAN…" : "Waiting for Stockfish…"}
              autocomplete="off"
              autocapitalize="off"
              spellcheck="false"
              maxlength="16"
              disabled={!game.canAct || Boolean(game.pending) || game.paused}
              oninput={onInput}
              onkeydown={onInputKeydown}
              aria-label="Move in standard algebraic notation"
            />
          </div>
          <div class="input-actions">
            <button class="btn btn-sm" type="button" disabled={!canHint} onclick={() => fire("GameHint")} title="Next hint (?)">
              Hint <span class="kbd">?</span>
            </button>
            <button class="btn btn-sm" type="button" disabled={!canTakeBack} onclick={() => fire("GameTakeBack")} title="Take back your last move (u)">
              Take back <span class="kbd">u</span>
            </button>
            <span class="spacer"></span>
            <button class="btn btn-sm btn-ghost" type="button" onclick={() => fire("GamePause")}>
              Menu <span class="kbd">Esc</span>
            </button>
          </div>
        </div>
      </div>

      <div class="card side-card moves-card">
        <div class="section-label">Moves</div>
        <div class="move-list" bind:this={historyEl}>
          {#if movePairs.length === 0}
            <div class="empty-note">No moves yet. Write the first one.</div>
          {:else}
            {#each movePairs as pair (pair.num)}
              <div class="move-row">
                <span class="move-num">{pair.num}.</span>
                <span class="move-san" class:latest={pair.whiteLatest}>{pair.white ?? ""}</span>
                <span class="move-san" class:latest={pair.blackLatest}>{pair.black ?? ""}</span>
              </div>
            {/each}
          {/if}
        </div>
      </div>

      <div class="card side-card">
        <div class="stats-grid game-stats">
          <div class="stat-tile">
            <div class="stat-label">Played</div>
            <div class="stat-value">{game.stats.accepted}</div>
          </div>
          <div class="stat-tile">
            <div class="stat-label">Exact</div>
            <div class="stat-value">{exactRate}</div>
          </div>
          <div class="stat-tile">
            <div class="stat-label">Errors</div>
            <div class="stat-value">{game.stats.errors}</div>
          </div>
          <div class="stat-tile">
            <div class="stat-label">Streak</div>
            <div class="stat-value">{game.stats.bestStreak}</div>
          </div>
        </div>
        {#if game.stats.hints > 0}
          <div class="faint hints-used">{game.stats.hints} {game.stats.hints === 1 ? "hint" : "hints"} used</div>
        {/if}
        <div class="key-legend" style="margin-top: 12px;">
          <span><span class="kbd">Enter</span> submit</span>
          <span><span class="kbd">?</span> hint</span>
          <span><span class="kbd">u</span> take back</span>
          <span><span class="kbd">Esc</span> menu</span>
        </div>
      </div>
    </div>
  </div>
</div>

{#if game.paused}
  <div class="modal-backdrop" role="presentation">
    <div class="modal pause-modal" role="dialog" aria-modal="true" aria-label={game.confirm ? "Confirm" : "Paused"}>
      {#if game.confirm === "resign"}
        <div class="overline">Confirm</div>
        <div class="modal-title" style="margin-top: 4px;">Resign this game?</div>
        <p class="muted" style="margin-top: 10px;">It counts as a loss.</p>
        <div class="modal-actions">
          <button class="btn" type="button" onclick={() => fire("GameConfirm", false)}>Cancel <span class="kbd">N</span></button>
          <button class="btn btn-danger" type="button" onclick={() => fire("GameConfirm", true)}>Resign <span class="kbd">Y</span></button>
        </div>
      {:else if game.confirm === "quit"}
        <div class="overline">Confirm</div>
        <div class="modal-title" style="margin-top: 4px;">Quit to the menu?</div>
        <p class="muted" style="margin-top: 10px;">This game will be abandoned. It will not appear as a finished game.</p>
        <div class="modal-actions">
          <button class="btn" type="button" onclick={() => fire("GameConfirm", false)}>Keep playing <span class="kbd">N</span></button>
          <button class="btn btn-danger" type="button" onclick={() => fire("GameConfirm", true)}>Quit game <span class="kbd">Y</span></button>
        </div>
      {:else}
        <div class="overline">Game</div>
        <div class="modal-title" style="margin-top: 4px;">Paused</div>
        <div class="pause-options">
          {#each game.pauseOptions as option, i (option.action)}
            <button
              type="button"
              class="pause-option"
              class:selected={i === pauseIndex}
              class:danger={option.danger}
              disabled={!option.enabled}
              onclick={() => {
                pauseIndex = i;
                runPauseAction(option);
              }}
            >
              <span class="pause-mark">▌</span>
              <span>{option.label}</span>
              <span class="kbd">{i === pauseIndex ? "Enter" : ""}</span>
            </button>
          {/each}
        </div>
        <div class="modal-actions pause-footer">
          <span class="key-legend"><span><span class="kbd">↑</span><span class="kbd">↓</span> select</span><span><span class="kbd">Esc</span> resume</span></span>
        </div>
      {/if}
    </div>
  </div>
{/if}

<style>
  .status-title {
    font-family: var(--font-display);
    font-size: 23px;
    line-height: 1.2;
    margin-top: 4px;
  }
  .status-right {
    display: flex;
    align-items: center;
    gap: 10px;
  }
  .strikes-label {
    font-size: 11px;
    margin-left: 4px;
    font-family: var(--font-mono);
  }
  .engine-text {
    margin-top: 8px;
    font-size: 12.5px;
    color: var(--faint);
  }
  .game-message {
    margin-bottom: 10px;
    animation: slide-up 0.16s ease;
  }
  .pending-card {
    border: 1px solid color-mix(in srgb, var(--amber) 45%, var(--border));
    background: color-mix(in srgb, var(--amber) 9%, var(--surface));
    border-radius: 11px;
    padding: 13px 14px;
    margin-bottom: 10px;
  }
  .pending-message {
    color: var(--amber);
    font-size: 14px;
    font-weight: 500;
    line-height: 1.4;
    margin-top: 5px;
  }
  .pending-hint {
    font-size: 12px;
    margin-top: 8px;
  }
  .pending-actions {
    display: flex;
    gap: 8px;
    margin-top: 12px;
  }
  .hint-box {
    display: flex;
    align-items: baseline;
    gap: 9px;
    margin-bottom: 10px;
  }
  .hint-tag {
    font-size: 10px;
    font-weight: 700;
    letter-spacing: 0.12em;
    text-transform: uppercase;
    flex: 0 0 auto;
    opacity: 0.85;
  }
  .input-block {
    display: flex;
    flex-direction: column;
    gap: 7px;
  }
  .input-label-row {
    display: flex;
    align-items: center;
    justify-content: space-between;
  }
  .input-actions {
    display: flex;
    align-items: center;
    gap: 7px;
    margin-top: 3px;
  }
  .spacer {
    flex: 1;
  }
  .moves-card {
    padding-bottom: 12px;
  }
  .moves-card .move-list {
    margin-top: 10px;
  }
  .game-stats {
    grid-template-columns: repeat(4, minmax(0, 1fr));
  }
  .hints-used {
    font-size: 11.5px;
    margin-top: 8px;
  }
  .pause-modal {
    width: min(100%, 430px);
  }
  .pause-options {
    display: flex;
    flex-direction: column;
    gap: 4px;
    margin-top: 14px;
  }
  .pause-option {
    display: flex;
    align-items: center;
    gap: 8px;
    border: 1px solid transparent;
    background: transparent;
    border-radius: 9px;
    padding: 9px 10px 9px 6px;
    text-align: left;
    font-size: 14px;
    color: var(--text);
  }
  .pause-option .pause-mark {
    color: transparent;
    font-size: 12px;
  }
  .pause-option .kbd {
    margin-left: auto;
    opacity: 0;
  }
  .pause-option.selected {
    background: var(--surface-alt);
    border-color: color-mix(in srgb, var(--border-strong) 60%, transparent);
  }
  .pause-option.selected .pause-mark {
    color: var(--accent);
  }
  .pause-option.selected .kbd {
    opacity: 0.8;
  }
  .pause-option.danger {
    color: var(--red);
  }
  .pause-option:disabled {
    opacity: 0.35;
  }
  .pause-footer {
    justify-content: flex-start;
    margin-top: 14px;
  }
</style>
