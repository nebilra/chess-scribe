<script lang="ts">
  let { onclose }: { onclose: () => void } = $props();

  const notation = [
    ["e4", "pawn move"],
    ["Nf3", "knight move"],
    ["exd5", "pawn capture"],
    ["O-O", "castle kingside"],
    ["O-O-O", "castle queenside"],
    ["e8=Q", "promotion"],
    ["Nbd2", "disambiguation"],
    ["+ / #", "check / mate"],
  ];

  const keys = [
    ["Enter", "submit move"],
    ["?", "next hint"],
    ["u", "take back"],
    ["↑", "recall input"],
    ["PgUp / PgDn", "scroll the game"],
    ["Ctrl-U", "clear input"],
    ["Esc", "pause menu"],
  ];

  const modes = [
    ["Free Play", "a game. mistakes are coaching."],
    ["Score Sheet", "three strikes. no hints or takebacks."],
    ["Sprint", "60 seconds of notation. 100 a move."],
    ["Daily", "one date-seeded sheet a day."],
    ["Drill", "targeted practice, including reading."],
    ["Progress", "your last 30 days, per mode."],
  ];
</script>

<div class="modal-backdrop" role="presentation" onclick={(e) => e.target === e.currentTarget && onclose()}>
  <div class="modal help-modal" role="dialog" aria-modal="true" aria-label="Help">
    <div class="modal-header">
      <div>
        <div class="overline">Reference</div>
        <div class="modal-title">Help</div>
      </div>
      <button class="icon-button" type="button" onclick={onclose}>Close <span class="kbd">Esc</span></button>
    </div>

    <div class="help-columns">
      <section>
        <div class="section-label">Writing SAN</div>
        <div class="help-list">
          {#each notation as [token, meaning]}
            <div class="help-row"><span class="help-key mono">{token}</span><span class="muted">{meaning}</span></div>
          {/each}
        </div>
      </section>
      <section>
        <div class="section-label">Keys</div>
        <div class="help-list">
          {#each keys as [key, meaning]}
            <div class="help-row"><span class="help-key mono">{key}</span><span class="muted">{meaning}</span></div>
          {/each}
        </div>
      </section>
    </div>

    <section style="margin-top: 20px;">
      <div class="section-label">Modes</div>
      <div class="help-modes">
        {#each modes as [name, desc]}
          <div class="help-row"><span class="help-key" style="min-width: 108px;">{name}</span><span class="faint">{desc}</span></div>
        {/each}
      </div>
    </section>

    <div class="help-footer faint">
      The board flips automatically when you play Black. Theme changes apply to every screen and are saved locally.
    </div>
  </div>
</div>

<style>
  .help-modal {
    width: min(100%, 760px);
  }
  .help-columns {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 22px;
  }
  .help-list,
  .help-modes {
    display: flex;
    flex-direction: column;
    gap: 7px;
    margin-top: 12px;
  }
  .help-row {
    display: flex;
    align-items: baseline;
    gap: 12px;
    font-size: 13px;
  }
  .help-key {
    color: var(--accent);
    min-width: 78px;
    flex: 0 0 auto;
  }
  .help-footer {
    margin-top: 20px;
    padding-top: 14px;
    border-top: 1px solid color-mix(in srgb, var(--border) 60%, transparent);
    font-size: 12px;
  }
  @media (max-width: 640px) {
    .help-columns {
      grid-template-columns: 1fr;
    }
  }
</style>
