<script lang="ts">
  import { glyphFor } from "../lib/theme";

  let {
    side,
    name,
    role = "",
    captured = [],
    material = "",
  }: {
    side: "white" | "black";
    name: string;
    role?: string;
    captured?: string[];
    material?: string;
  } = $props();

  // Pieces captured by White are Black pieces, and vice versa.
  const capturedClass = $derived(side === "white" ? "black" : "white");
</script>

<div class="player-strip">
  <span class="player-dot {side}"></span>
  <span class="player-name">{name}</span>
  {#if role}
    <span class="player-role">{role}</span>
  {/if}
  <div class="captured-strip" aria-hidden="true">
    {#each captured as piece}
      <span class="cap {capturedClass}">{glyphFor(piece)}</span>
    {/each}
  </div>
  {#if material}
    <span class="material-badge">{material}</span>
  {/if}
</div>
