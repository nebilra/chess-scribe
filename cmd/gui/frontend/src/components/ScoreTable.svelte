<script lang="ts">
  import type { SprintScoreView } from "../lib/types";
  import { formatDate, formatInt } from "../lib/theme";

  let { top }: { top: SprintScoreView[] } = $props();
</script>

{#if top.length === 0}
  <div class="empty-note">No runs yet. Set the pace.</div>
{:else}
  <table class="table">
    <thead>
      <tr>
        <th>#</th>
        <th>Score</th>
        <th>Exact</th>
        <th>Streak</th>
        <th>When</th>
      </tr>
    </thead>
    <tbody>
      {#each top as run, i}
        <tr>
          <td class="faint">{i + 1}.</td>
          <td class="num" style="font-weight: 700;">{formatInt(run.score)}</td>
          <td class="num">{run.exact}</td>
          <td class="num">{run.bestStreak}</td>
          <td class="faint">{formatDate(run.at)}</td>
        </tr>
      {/each}
    </tbody>
  </table>
{/if}
