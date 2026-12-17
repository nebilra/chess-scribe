<script lang="ts">
  import type { BoardView, SquareView } from "../lib/types";
  import { glyphFor } from "../lib/theme";

  let {
    board,
    markStyle = "none",
    onSquareClick = undefined,
  }: {
    board: BoardView;
    markStyle?: "none" | "cursor" | "question";
    onSquareClick?: (square: string) => void;
  } = $props();

  function tintFor(sq: SquareView): [string, number] {
    switch (sq.overlay) {
      case "check":
        return ["var(--check-tint)", 0.62];
      case "hint":
        return ["var(--select-tint)", 0.48];
      case "lastMove":
        return ["var(--last-move)", 0.38];
      case "selected":
        return ["var(--select-tint)", 0.56];
      case "mark":
        return ["var(--select-tint)", markStyle === "cursor" ? 0.26 : 0.5];
      default:
        return ["transparent", 0];
    }
  }
</script>

<div class="board-wrap">
  <div class="board-frame">
    <div class="board-grid" role="grid" aria-label="Chess board">
      {#each board.squares as sq, i (sq.square)}
        {@const [tint, alpha] = tintFor(sq)}
        {@const clickable = Boolean(onSquareClick)}
        <button
          type="button"
          class="sq"
          class:dark={sq.dark}
          class:clickable={clickable}
          class:cursor={markStyle === "cursor" && sq.mark}
          role="gridcell"
          aria-label={`${sq.square}${sq.piece ? ` ${sq.color} ${sq.piece}` : ""}`}
          style={`--tint: ${tint}; --tint-alpha: ${alpha};`}
          disabled={!clickable}
          onclick={() => onSquareClick?.(sq.square)}
        >
          <span class="tint"></span>
          {#if sq.piece}
            <span class="piece" class:white={sq.color === "white"} class:black={sq.color === "black"}>{glyphFor(sq.piece)}</span>
          {/if}
          {#if markStyle === "question" && sq.mark}
            <span class="mark-glyph">?</span>
          {/if}
          {#if Math.floor(i / 8) === 7}
            <span class="coord file">{sq.file}</span>
          {/if}
          {#if i % 8 === 0}
            <span class="coord rank">{sq.rank}</span>
          {/if}
        </button>
      {/each}
    </div>
  </div>
</div>
