<script lang="ts">
  import BookCover from "./BookCover.svelte";
  import ReadingStatusSelect from "./ReadingStatusSelect.svelte";
  import type { Book, ReadingStatus } from "../bindings/github.com/jsaari97/hylla/internal/books/models";
  import { authorNames, type BookView } from "./libraryView";

  export let visibleBooks: Book[];
  export let libraryEmpty: boolean;
  export let selectedID: string;
  export let bookView: BookView;
  export let busy: boolean;
  export let onSelect: (id: string) => void;
  export let onClearFilters: () => void;
  export let onStatusChange: (book: Book, status: ReadingStatus) => Promise<void>;
</script>

<section class="bookshelf" aria-label="Books">
  {#if libraryEmpty}
    <div class="empty-state">
      <h2>No books yet</h2>
      <p>Import EPUB or PDF books, or drop files here.</p>
    </div>
  {:else if visibleBooks.length === 0}
    <div class="empty-state">
      <h2>No books found</h2>
      <button type="button" class="secondary" onclick={onClearFilters}>Clear search and filters</button>
    </div>
  {:else}
    {#if bookView === "list"}
      <div class="list-heading" aria-hidden="true"><span></span><span>Title / Author</span><span>Format</span><span>Status</span></div>
    {/if}
    <div class:book-grid={bookView === "grid"} class:book-list={bookView === "list"}>
      {#each visibleBooks as book (book.ID)}
        <div class="book-item" class:selected={selectedID === book.ID}>
          <button type="button" class="book-card"
            aria-pressed={selectedID === book.ID} onclick={() => onSelect(book.ID)}>
            <span class="cover-well"><BookCover id={book.ID} title={book.Title} format={book.Format} /></span>
            <span class="book-summary">
              <span class="book-title" title={book.Title}>{book.Title}</span>
              <span class="book-author" title={authorNames(book)}>{authorNames(book) || "Unknown author"}</span>
            </span>
          </button>
          <div class="book-caption">
            <span class="format-label">{book.Format.toUpperCase()}</span>
            <div class="book-status-control">
              <ReadingStatusSelect value={book.ReadingStatus} title={book.Title} disabled={busy}
                onChange={(status) => onStatusChange(book, status)} />
            </div>
          </div>
        </div>
      {/each}
    </div>
  {/if}
</section>
