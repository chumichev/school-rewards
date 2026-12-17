<script>
  import { ui, closeToast } from '../lib/state.svelte.js'
  async function undo() {
    const fn = ui.toast?.undo
    closeToast()
    await fn?.()
  }
</script>

{#if ui.toast}
  {#key ui.toast.id}
    <div class="toast" role="status" aria-live="polite">
      <span>{ui.toast.text}</span>
      {#if ui.toast.undo}<button onclick={undo}>Отменить</button>{:else}<span style="width:8px"></span>{/if}
    </div>
  {/key}
{/if}
