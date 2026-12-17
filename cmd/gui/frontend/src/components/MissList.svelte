<script lang="ts">
  import type { SprintMissView } from "../lib/types";

  let { misses }: { misses: SprintMissView[] } = $props();
</script>

{#if misses.length === 0}
  <div class="clean-run">Clean run — no misses.</div>
{:else}
  <div class="miss-list">
    {#each misses as miss}
      <div class="miss-row">
        <span class="miss-typed mono">{miss.typed || "—"}</span>
        <span class="faint">→</span>
        <span class="miss-correct mono">{miss.correct}</span>
      </div>
    {/each}
  </div>
{/if}

<style>
  .clean-run {
    color: var(--green);
    font-size: 13px;
    margin-top: 10px;
  }
  .miss-list {
    display: flex;
    flex-direction: column;
    gap: 6px;
    margin-top: 10px;
    max-height: 220px;
    overflow: auto;
    padding-right: 4px;
  }
  .miss-row {
    display: flex;
    align-items: baseline;
    gap: 8px;
    font-size: 13px;
  }
  .miss-typed {
    color: var(--red);
  }
  .miss-correct {
    color: var(--green);
  }
</style>
