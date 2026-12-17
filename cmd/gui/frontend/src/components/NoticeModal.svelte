<script lang="ts">
  import type { NoticeView } from "../lib/types";
  import { fire } from "../lib/session.svelte";

  let { notice }: { notice: NoticeView } = $props();

  function dismiss() {
    void fire("DismissNotice");
  }
</script>

<div class="modal-backdrop" role="presentation">
  <div class="modal" role="alertdialog" aria-modal="true" aria-label={notice.title}>
    <div class="overline">Notice</div>
    <div class="modal-title" style="margin-top: 4px;">{notice.title}</div>
    <p class="muted" style="margin-top: 12px; white-space: pre-wrap;">{notice.message}</p>
    <div class="modal-actions">
      <button class="btn btn-primary" type="button" onclick={dismiss}>Continue <span class="kbd">Enter</span></button>
    </div>
  </div>
</div>
