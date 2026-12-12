<script lang="ts">
  import BookTags from "./BookTags.svelte";
  import type { Anchor } from "./popup";
  import BookCover from "./BookCover.svelte";
  import ReadingStatusMenu from "./ReadingStatusMenu.svelte";
  import DeleteBookButton from "./DeleteBookButton.svelte";
  import MetadataEditor from "./MetadataEditor.svelte";
  import Icon from "./Icon.svelte";
  import type { Book, ReadingStatus } from "../bindings/github.com/jsaari97/hylla/internal/books/models";
  import { authorNames } from "./libraryView";

  export let selectedBook: Book | undefined;
  export let onTags: (anchor: Anchor) => void;
  let deletion: DeleteBookButton;
  export function confirmDelete() { deletion.show(); }
  export function editMetadata() { editingID = selectedID; }
  export let busy: boolean;
  export let onClose: () => void;
  export let onStatusChange: (book: Book, status: ReadingStatus) => Promise<void>;
  export let onSave: (id: string, title: string, authors: string[]) => Promise<void>;
  export let onDelete: (id: string) => Promise<void>;

  let editingID: string | undefined;
  $: selectedID = selectedBook?.ID;
  $: if (editingID !== selectedID) editingID = undefined;
</script>

<aside class="inspector" aria-label="Book details">
  <div class="inspector-header">
    <h2>Book details</h2>
    {#if selectedBook}
      {#if editingID !== selectedBook.ID}
        <button type="button" class="edit" aria-label="Edit metadata" disabled={busy}
          onclick={editMetadata}>
          <Icon name="edit" size={13} />Edit
        </button>
      {/if}
      <button type="button" class="icon-button" aria-label="Clear book selection" onclick={onClose}>
        <Icon name="close" size={16} />
      </button>
    {/if}
  </div>
  <slot />
  {#if selectedBook}
    {@const book = selectedBook}
    {#key book.ID}
      <div class="book-details">
        <div class="detail-cover">
          <BookCover id={book.ID} title={book.Title} format={book.Format} />
        </div>
        {#if editingID === book.ID}
          <MetadataEditor {book} {busy} onClose={() => editingID = undefined}
            onSave={(title, authors) => onSave(book.ID, title, authors)} />
        {:else}
          <div class="identity">
            <h3>{book.Title}</h3>
            <p>{authorNames(book) || "Unknown author"}</p>
          </div>
        {/if}
        <div class="detail-status-control">
          <span>Reading status</span>
          <div class="status">
            <ReadingStatusMenu value={book.ReadingStatus} title={book.Title} disabled={busy}
              onChange={(status) => onStatusChange(book, status)} />
          </div>
        </div>
        <BookTags {book} {busy} onEdit={onTags} />
        <dl>
          <div>
            <dt><Icon name="file" size={14} />File name</dt>
            <dd class="format">{book.Format.toUpperCase()}</dd>
            <dd class="filename">{book.OriginalFilename}</dd>
          </div>
          {#if book.PageCount != null && book.PageCount > 0}
            <div>
              <dt><Icon name="reading" size={14} />Pages</dt>
              <dd>{book.PageCount.toLocaleString()}</dd>
            </div>
          {/if}
          <div>
            <dt><Icon name="calendar" size={14} />Date added</dt>
            <dd>{new Date(book.CreatedAt).toLocaleDateString(undefined, { year: "numeric", month: "short", day: "numeric" })}</dd>
          </div>
        </dl>
        <DeleteBookButton bind:this={deletion} {book} {busy} {onDelete} />
      </div>
    {/key}
  {:else}
    <div class="inspector-empty">
      <Icon name="reading" size={30} />
      <p>Select a book to see its details.</p>
    </div>
  {/if}
</aside>

<style>
  h2 { margin-right: auto; }
  .edit { color: var(--accent); font-size: 12px; font-weight: 550; padding: 4px 7px; min-height: 26px; margin-right: 4px; }
  .edit:enabled:hover { background: #e8efe9; }
  .book-details {
    overflow: auto;
    padding: 0 16px 16px;
    background: linear-gradient(#edf2ed, transparent 220px);
    font-size: 12px;
  }
  .detail-cover { display: flex; justify-content: center; padding: 18px 0; }
  .detail-cover :global(.image-cover), .detail-cover :global(.format-cover) {
    width: 134px;
    height: 184px;
  }
  .detail-cover :global(.image-cover) { align-items: center; }
  .detail-cover :global(img) {
    box-shadow: 0 8px 14px -5px #1f372f36, 0 1px 3px #1f372f26;
  }
  .identity { text-align: center; overflow-wrap: anywhere; }
  h3 { font-size: 17px; line-height: 1.28; letter-spacing: -.35px; font-weight: 650; text-wrap: balance; }
  .identity p { margin-top: 6px; color: #616c64; }
  .detail-status-control, dl > div {
    display: flex;
    align-items: center;
    justify-content: space-between;
    flex-wrap: wrap;
    gap: 6px;
  }
  .detail-status-control { margin-top: 18px; padding: 13px 0; border-block: 1px solid var(--line); font-size: 11px; }
  .status { width: 90px; }
  dl { display: grid; gap: 16px; margin: 16px 0; font-size: 11px; }
  dt { display: flex; align-items: center; gap: 6px; color: #616c64; }
  dd { margin: 0; }
  .format { font-size: 10px; font-weight: 600; color: #48594e; background: #edf1ed; border-radius: 4px; padding: 2px 5px; }
  .filename { flex-basis: 100%; overflow-wrap: anywhere; font-size: 12px; user-select: text; }
  @media (max-width: 800px) {
    .status { width: 100%; }
  }
  @media (max-height: 600px), (max-width: 620px) {
    .detail-cover { padding: 12px 0; }
    .detail-cover :global(.image-cover), .detail-cover :global(.format-cover) { width: 90px; height: 124px; }
  }
  @media (prefers-reduced-motion: no-preference) {
    .book-details { animation: reveal 170ms ease-out; }
    @keyframes reveal { from { opacity: 0; } }
  }
</style>
