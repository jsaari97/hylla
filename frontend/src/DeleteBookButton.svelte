<script lang="ts">
  import Icon from "./Icon.svelte";
  import type { Book } from "../bindings/github.com/jsaari97/hylla/internal/books/models";

  export let book: Book;
  export let busy: boolean;
  export let onDelete: (id: string) => Promise<void>;
  let dialog: HTMLDialogElement;

  export function show() { dialog.showModal(); }

  function confirmDeletion() {
    dialog.close();
    void onDelete(book.ID);
  }
</script>

<button type="button" class="remove" disabled={busy} onclick={show}>
  <Icon name="trash" size={14} />Delete book…
</button>
<dialog bind:this={dialog} aria-labelledby="delete-title" aria-describedby="delete-description">
  <h2 id="delete-title">Delete “{book.Title}”?</h2>
  <p id="delete-description">
    Hylla will permanently delete the library copy of {book.OriginalFilename}, its cover, and its metadata.
    The original file will stay in its location.
  </p>
  <div>
    <button type="button" class="secondary" onclick={() => dialog.close()}>Cancel</button>
    <button type="button" class="confirm" disabled={busy} onclick={confirmDeletion}>Delete book</button>
  </div>
</dialog>

<style>
  .remove { margin-left: -7px; padding: 5px 7px; color: #983f39; font-size: 11px; }
  .remove:enabled:hover { background: #f9eae8; }
  dialog { width: min(390px, 90vw); padding: 22px; border: 1px solid var(--line); border-radius: 12px; color: inherit; overflow-wrap: anywhere; box-shadow: 0 12px 48px #0002; }
  dialog::backdrop { background: #17241d55; }
  h2 { font-size: 16px; }
  p { margin: 10px 0 20px; }
  div { display: flex; justify-content: flex-end; gap: 8px; }
  .confirm { background: #a13b35; color: white; }
  .confirm:not(:disabled):hover { background: #852e29; }
</style>
