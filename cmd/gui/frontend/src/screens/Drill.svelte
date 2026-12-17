<script lang="ts">
  import type { DrillView } from "../lib/types";
  import { fire } from "../lib/session.svelte";
  import Board from "../components/Board.svelte";

  let { drill }: { drill: DrillView } = $props();

  let inputEl: HTMLInputElement | undefined = $state();
  let inputText = $state("");
  let lastBackend = "";
  let confirmEnd = $state(false);

  const isCoordinate = $derived(drill.kind === "coordinate");
  const showReadingCursor = $derived(drill.isReading && !drill.review);
  const markStyle = $derived(isCoordinate ? "question" : showReadingCursor ? "cursor" : "none");
  const boardClickable = $derived(drill.isReading && !drill.review && !drill.pending);
  const progressPct = $derived(Math.max(4, Math.min(100, ((drill.index + (drill.review ? 1 : 0)) / Math.max(1, drill.total)) * 100)));

  $effect(() => {
    const backend = drill.input ?? "";
    if (backend !== lastBackend) {
      lastBackend = backend;
      inputText = backend;
    }
  });

  $effect(() => {
    const canType = !drill.isReading && !drill.review && !drill.pending && !confirmEnd;
    if (canType && inputEl && document.activeElement !== inputEl) {
      inputEl.focus();
    } else if (!canType && inputEl && document.activeElement === inputEl) {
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
    void fire("DrillInput", next);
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
      void fire("DrillSubmit");
    } else if (event.key === "Escape") {
      event.preventDefault();
      confirmEnd = true;
    } else if (event.key === "?" && inputText === "") {
      event.preventDefault();
      void fire("DrillHint");
    }
  }

  function onSquareClick(square: string) {
    void fire("DrillPickSquare", square);
  }

  function onkeydown(event: KeyboardEvent) {
    if (event.metaKey || event.ctrlKey || event.altKey) return;
    if (confirmEnd) {
      event.preventDefault();
      if (event.key === "y" || event.key === "Y" || event.key === "Enter") {
        confirmEnd = false;
        void fire("DrillEnd");
      } else if (event.key === "n" || event.key === "N" || event.key === "Escape") {
        confirmEnd = false;
      }
      return;
    }
    if (drill.pending) {
      const key = event.key.toLowerCase();
      if (key === "y" || key === "n") {
        event.preventDefault();
        void fire("DrillPendingAnswer", key === "y");
      }
      return;
    }
    if (drill.review) {
      if (event.key === "Enter" || event.key === " ") {
        event.preventDefault();
        void fire("DrillReviewNext");
      } else if (event.key === "Escape") {
        event.preventDefault();
        confirmEnd = true;
      }
      return;
    }
    if (drill.isReading) {
      switch (event.key) {
        case "ArrowUp":
          event.preventDefault();
          void fire("DrillMoveCursor", 0, 1);
          break;
        case "ArrowDown":
          event.preventDefault();
          void fire("DrillMoveCursor", 0, -1);
          break;
        case "ArrowLeft":
          event.preventDefault();
          void fire("DrillMoveCursor", -1, 0);
          break;
        case "ArrowRight":
          event.preventDefault();
          void fire("DrillMoveCursor", 1, 0);
          break;
        case "Enter":
          event.preventDefault();
          void fire("DrillSelectCursor");
          break;
        case "Backspace":
          event.preventDefault();
          void fire("DrillCancelSelection");
          break;
        case "?":
          event.preventDefault();
          void fire("DrillHint");
          break;
        case "Escape":
          event.preventDefault();
          confirmEnd = true;
          break;
        default:
          break;
      }
      return;
    }
    if (event.target instanceof HTMLInputElement) return;
    switch (event.key) {
      case "Enter":
        event.preventDefault();
        void fire("DrillSubmit");
        break;
      case "?":
        event.preventDefault();
        void fire("DrillHint");
        break;
      case "Escape":
        event.preventDefault();
        confirmEnd = true;
        break;
      default:
        break;
    }
  }
</script>

<svelte:window onkeydown={onkeydown} />

<div class="screen-inner">
  <div class="game-layout">
    <div class="game-board-col">
      <Board board={drill.board} {markStyle} onSquareClick={boardClickable ? onSquareClick : undefined} />
    </div>

    <div class="sidebar">
      <div class="card side-card drill-head-card">
        <div class="status-row">
          <div>
            <div class="overline">Drill · {drill.kindLabel} · {drill.index + 1}/{drill.total} · {drill.board.turn} to move</div>
            <div class="status-title" style="text-transform: uppercase; letter-spacing: 0.04em;">{drill.kindLabel}</div>
          </div>
          <div class="drill-count">{drill.index + 1} <span class="faint">/ {drill.total}</span></div>
        </div>
        <div class="drill-progress"><div class="drill-progress-fill" style={`width: ${progressPct}%`}></div></div>
      </div>

      <div class="card side-card">
        {#if showReadingCursor}
          <div class="reading-status">
            {#if drill.hasSelected}
              <span class="mono" style="color: var(--info);">from {drill.selected}</span>
              <span class="faint">· pick destination</span>
            {:else}
              <span class="mono" style="color: var(--info);">cursor {drill.cursor}</span>
            {/if}
          </div>
        {/if}
        <div class="drill-prompt">{drill.prompt}</div>

        {#if drill.review}
          <div class="msg {drill.messageStyle} review-banner">{drill.message}</div>
          <div class="review-actions">
            <span class="faint" style="font-size: 12.5px;">{drill.index + 1 >= drill.total ? "Enter to finish." : "Enter for the next drill."}</span>
            <button class="btn btn-primary btn-sm" type="button" onclick={() => fire("DrillReviewNext")}>
              {drill.index + 1 >= drill.total ? "Finish set" : "Next drill"} <span class="kbd">{drill.index + 1 >= drill.total ? "Enter" : "Enter"}</span>
            </button>
          </div>
        {:else if drill.pending}
          <div class="pending-card">
            <div class="overline">Check your answer</div>
            <div class="pending-message">{drill.message}</div>
            <div class="pending-actions">
              <button class="btn btn-primary btn-sm" type="button" onclick={() => fire("DrillPendingAnswer", true)}>Yes <span class="kbd">y</span></button>
              <button class="btn btn-sm" type="button" onclick={() => fire("DrillPendingAnswer", false)}>No <span class="kbd">n</span></button>
            </div>
          </div>
        {:else if drill.isReading}
          <div class="reading-help">
            <p class="muted">Pick the piece, then its destination. Click a square, or move the cursor with the arrow keys and press Enter.</p>
            {#if drill.hintText}
              <div class="msg info hint-box"><span class="hint-tag">Hint</span><span>{drill.hintText}</span></div>
            {/if}
            {#if drill.message}
              <div class="msg {drill.messageStyle}">{drill.message}</div>
            {/if}
          </div>
        {:else}
          <div class="input-shell" class:disabled={drill.pending} style="margin-top: 12px;">
            <span class="input-prefix">›</span>
            <input
              bind:this={inputEl}
              class="san-input"
              type="text"
              value={inputText}
              placeholder={drill.placeholder}
              autocomplete="off"
              autocapitalize="off"
              spellcheck="false"
              maxlength="16"
              oninput={onInput}
              onkeydown={onInputKeydown}
              aria-label="Drill answer"
            />
          </div>
          {#if drill.hintText}
            <div class="msg info hint-box" style="margin-top: 10px;"><span class="hint-tag">Hint</span><span>{drill.hintText}</span></div>
          {:else if drill.message}
            <div class="msg {drill.messageStyle}" style="margin-top: 10px;">{drill.message}</div>
          {:else}
            <div class="feedback-placeholder faint">Answers submit automatically when complete. Enter submits now.</div>
          {/if}
        {/if}

        <div class="input-actions">
          {#if !drill.review && !drill.pending}
            <button class="btn btn-sm" type="button" onclick={() => fire("DrillHint")} title="Next hint (?)">
              Hint <span class="kbd">?</span>
            </button>
            <span class="hint-pips" title="Hints used on this drill">
              {#each Array(drill.maxHints) as _, i}
                <i class:on={i < drill.hintLevel}></i>
              {/each}
            </span>
          {/if}
          <span class="spacer"></span>
          <button class="btn btn-sm btn-ghost" type="button" onclick={() => (confirmEnd = true)}>
            End set <span class="kbd">Esc</span>
          </button>
        </div>
      </div>

      <div class="card side-card">
        <div class="stats-grid">
          <div class="stat-tile">
            <div class="stat-label">Exact</div>
            <div class="stat-value">{drill.stats.exact}</div>
          </div>
          <div class="stat-tile">
            <div class="stat-label">Inexact</div>
            <div class="stat-value">{drill.stats.inexact}</div>
          </div>
          <div class="stat-tile">
            <div class="stat-label">Corrected</div>
            <div class="stat-value">{drill.stats.corrected}</div>
          </div>
          <div class="stat-tile">
            <div class="stat-label">Rejected</div>
            <div class="stat-value">{drill.stats.rejected}</div>
          </div>
        </div>
        <div class="key-legend" style="margin-top: 12px;">
          {#if drill.isReading}
            <span><span class="kbd">←↑↓→</span> cursor</span>
            <span><span class="kbd">Enter</span> pick</span>
            <span><span class="kbd">Backspace</span> cancel</span>
          {:else}
            <span><span class="kbd">Enter</span> submit</span>
            <span><span class="kbd">?</span> hint</span>
            <span><span class="kbd">Ctrl-U</span> clear</span>
          {/if}
        </div>
      </div>
    </div>
  </div>
</div>

{#if confirmEnd}
  <div class="modal-backdrop" role="presentation">
    <div class="modal confirm-modal" role="dialog" aria-modal="true" aria-label="End drill set">
      <div class="overline">Confirm</div>
      <div class="modal-title" style="margin-top: 4px;">End this drill set?</div>
      <p class="muted" style="margin-top: 10px;">Unanswered drills are skipped. Your answers so far stay in the summary.</p>
      <div class="modal-actions">
        <button class="btn" type="button" onclick={() => (confirmEnd = false)}>Keep going <span class="kbd">N</span></button>
        <button class="btn btn-danger" type="button" onclick={() => { confirmEnd = false; void fire("DrillEnd"); }}>End set <span class="kbd">Y</span></button>
      </div>
    </div>
  </div>
{/if}

<style>
  .drill-head-card {
    background:
      linear-gradient(135deg, color-mix(in srgb, var(--accent) 7%, transparent), transparent 65%),
      color-mix(in srgb, var(--surface) 92%, transparent);
  }
  .drill-count {
    font-family: var(--font-display);
    font-size: 24px;
    white-space: nowrap;
  }
  .drill-progress {
    height: 5px;
    border-radius: 999px;
    background: color-mix(in srgb, var(--bg) 45%, var(--surface-alt));
    overflow: hidden;
    margin-top: 12px;
  }
  .drill-progress-fill {
    height: 100%;
    border-radius: inherit;
    background: var(--accent);
    transition: width 0.25s ease;
  }
  .reading-status {
    display: flex;
    gap: 8px;
    font-size: 12.5px;
    margin-bottom: 8px;
  }
  .drill-prompt {
    font-family: var(--font-display);
    font-size: 23px;
    line-height: 1.25;
    color: var(--text);
  }
  .review-banner {
    margin-top: 12px;
    font-weight: 500;
  }
  .review-actions {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    margin-top: 12px;
  }
  .pending-card {
    border: 1px solid color-mix(in srgb, var(--amber) 45%, var(--border));
    background: color-mix(in srgb, var(--amber) 9%, var(--surface));
    border-radius: 11px;
    padding: 13px 14px;
    margin-top: 12px;
  }
  .pending-message {
    color: var(--amber);
    font-size: 14px;
    font-weight: 500;
    margin-top: 5px;
  }
  .pending-actions {
    display: flex;
    gap: 8px;
    margin-top: 12px;
  }
  .reading-help {
    margin-top: 12px;
    font-size: 13px;
    display: flex;
    flex-direction: column;
    gap: 10px;
  }
  .hint-box {
    display: flex;
    align-items: baseline;
    gap: 9px;
  }
  .hint-tag {
    font-size: 10px;
    font-weight: 700;
    letter-spacing: 0.12em;
    text-transform: uppercase;
    flex: 0 0 auto;
    opacity: 0.85;
  }
  .feedback-placeholder {
    margin-top: 10px;
    font-size: 12.5px;
  }
  .input-actions {
    display: flex;
    align-items: center;
    gap: 8px;
    margin-top: 12px;
  }
  .spacer {
    flex: 1;
  }
  .confirm-modal {
    width: min(100%, 440px);
  }
</style>
