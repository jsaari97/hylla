<script lang="ts">
  import BookCover from "./BookCover.svelte";
  import ReadingStatusSelect from "./ReadingStatusSelect.svelte";
  import DeleteBookButton from "./DeleteBookButton.svelte";
  import MetadataEditor from "./MetadataEditor.svelte";
  import Icon from "./Icon.svelte";
  import type { Book, ReadingStatus } from "../bindings/github.com/jsaari97/hylla/internal/books/models";
  import { authorNames } from "./libraryView";

  export let selectedBook: Book | undefined;
  export let busy: boolean;
  export let onClose: () => void;
  export let onStatusChange: (book: Book, status: ReadingStatus) => Promise<void>;
  export let onSave: (id: string, title: string, authors: string[]) => Promise<void>;
  export let onDelete: (id: string) => Promise<void>;
</script>

<aside class="inspector" aria-label="Book details">
  <div class="inspector-header"><h2>Book details</h2>
    {#if selectedBook}<button type="button" class="icon-button" aria-label="Clear book selection" onclick={onClose}><Icon name="close" size={15} /></button>{/if}
  </div>
  {#if selectedBook}
    <div class="book-details">
      <div class="detail-cover">{#key selectedBook.ID}<BookCover id={selectedBook.ID} title={selectedBook.Title} format={selectedBook.Format} />{/key}</div>
      <h3>{selectedBook.Title}</h3>
      <p class="detail-author">{authorNames(selectedBook) || "Unknown author"}</p>
      {#key selectedBook.ID}
        <MetadataEditor book={selectedBook} {busy}
          onSave={(title, authors) => onSave(selectedBook!.ID, title, authors)} />
      {/key}
      <div class="detail-status-control">
        <span>Reading status</span>
        <ReadingStatusSelect value={selectedBook.ReadingStatus} title={selectedBook.Title} disabled={busy}
          onChange={(status) => onStatusChange(selectedBook!, status)} />
      </div>
      <dl>
        <dt>Format</dt><dd>{selectedBook.Format.toUpperCase()}</dd>
        <dt>File name</dt><dd>{selectedBook.OriginalFilename}</dd>
        <dt>Date added</dt><dd>{new Date(selectedBook.CreatedAt).toLocaleDateString(undefined, { year: "numeric", month: "short", day: "numeric" })}</dd>
      </dl>
      {#key selectedBook.ID}
        <DeleteBookButton book={selectedBook} {busy} {onDelete} />
      {/key}
    </div>
  {:else}
    <div class="inspector-empty">
      <Icon name="reading" size={30} />
      <p>Select a book to see its details.</p>
    </div>
  {/if}
</aside>
