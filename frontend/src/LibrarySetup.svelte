<script lang="ts">
  import Icon from "./Icon.svelte";

  export let busy: boolean;
  export let errorMessage: string;
  export let onCreate: () => void;
  export let onOpen: () => void;
</script>

<main class="setup-shell" aria-busy={busy}>
  <div class="setup-drag-area window-drag-area" aria-hidden="true"></div>
  <section class="setup-card" aria-labelledby="setup-title">
    <span class="app-mark"><Icon name="books" size={34} /></span>
    <h1 id="setup-title">Welcome to Hylla</h1>
    <p class="description">Create a library or open an existing one.</p>
    <div class="setup-actions">
      <button type="button" class="primary" disabled={busy} onclick={onCreate}><Icon name="plus" />Create library</button>
      <button type="button" class="secondary" disabled={busy} onclick={onOpen}><Icon name="folder" />Open library</button>
    </div>
    {#if busy}<p class="setup-note" role="status">Opening your library…</p>{/if}
    {#if errorMessage}<p class="error notice" role="alert">{errorMessage}</p>{/if}
  </section>
</main>
