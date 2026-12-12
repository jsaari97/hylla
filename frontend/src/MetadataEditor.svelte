<script lang="ts">
  import { onMount } from "svelte";
  import type { Book } from "../bindings/github.com/jsaari97/hylla/internal/books/models";

  export let book: Book;
  export let busy = false;
  export let onSave: (title: string, authors: string[]) => Promise<void>;

  export let onClose: () => void;

  let title = book.Title;
  let authors = (book.Authors ?? []).map((author) => author.Name).join("\n");
  let errorMessage = "";
  let titleInput: HTMLInputElement;

  onMount(() => titleInput.focus());

  async function save(event: SubmitEvent) {
    event.preventDefault();
    if (busy) return;
    errorMessage = "";
    if (!title.trim()) {
      errorMessage = "Enter a title.";
      return;
    }
    try {
      await onSave(title, authors.split(/\r?\n/));
      onClose();
    } catch (error) {
      errorMessage = error instanceof Error ? error.message : String(error);
    }
  }
</script>

<form aria-label="Edit metadata" onsubmit={save}>
  <fieldset disabled={busy}>
    <label for="metadata-title">Title</label>
    <input
      id="metadata-title" type="text" bind:this={titleInput} bind:value={title} required
      autocomplete="off" autocorrect="off" autocapitalize="off" spellcheck="false"
    />
    <label for="metadata-authors">Authors</label>
    <textarea
      id="metadata-authors" bind:value={authors} rows="2" aria-describedby="authors-help"
      autocomplete="off" autocorrect="off" autocapitalize="off" spellcheck="false"
    ></textarea>
    <p id="authors-help">One author per line</p>
    {#if errorMessage}<p class="error" role="alert">{errorMessage}</p>{/if}
    <div class="actions">
      <button type="button" onclick={onClose}>Cancel</button>
      <button class="primary" type="submit">{busy ? "Saving…" : "Save"}</button>
    </div>
  </fieldset>
</form>

<style>
  fieldset { display: grid; gap: 6px; min-width: 0; margin: 0; padding: 0; border: 0; }
  label { font-size: 11px; color: #48594e; font-weight: 600; }
  input, textarea {
    width: 100%;
    padding: 8px 9px;
    border: 1px solid #d3dbd4;
    border-radius: 7px;
    background: white;
    color: inherit;
    font: inherit;
  }
  textarea { resize: vertical; }
  input:focus, textarea:focus { outline: 2px solid #36634b26; border-color: var(--accent); }
  input + label { margin-top: 6px; }
  p { font-size: 11px; }
  #authors-help { color: #616c64; }
  .actions { display: flex; justify-content: flex-end; gap: 6px; margin-top: 6px; }
  button:not(.primary):enabled:hover { background: #edf1ed; }
  @media (prefers-reduced-motion: no-preference) {
    form { animation: enter 150ms ease-out; }
    @keyframes enter { from { opacity: 0; transform: translateY(3px); } }
  }
</style>
