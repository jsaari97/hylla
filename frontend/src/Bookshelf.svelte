<script lang="ts">
  import BookCover from "./BookCover.svelte";
  import ReadingStatusMenu from "./ReadingStatusMenu.svelte";
  import type { Book, ReadingStatus } from "../bindings/github.com/jsaari97/hylla/internal/books/models";
  import { authorNames, type BookView } from "./libraryView";

  import type { Anchor } from "./popup";
  export let onMenu: (id: string, anchor: Anchor) => void;
  export let visibleBooks: Book[];
  export let libraryEmpty: boolean;
  export let selectedID: string;
  export let bookView: BookView;
  export let busy: boolean;
  export let onSelect: (id: string) => void;
  export let onClearFilters: () => void;
  export let onStatusChange: (book: Book, status: ReadingStatus) => Promise<void>;

  function showMenu(event: MouseEvent | KeyboardEvent, id: string) {
    event.preventDefault();
    if (busy) return;
    const item = event.currentTarget as HTMLElement;
    const trigger = item.querySelector("button") ?? item;
    const rect = trigger.getBoundingClientRect();
    const pointer = event instanceof MouseEvent && (event.clientX || event.clientY);
    onMenu(id, { trigger, x: pointer ? event.clientX : rect.left, y: pointer ? event.clientY : rect.top + 16 });
  }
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
        <div role="group" oncontextmenu={(event) => showMenu(event, book.ID)} class="book-item" class:selected={selectedID === book.ID}>
          <button type="button" class="book-card" aria-haspopup="menu"
            onkeydown={(event) => {
              if (event.key === "ContextMenu" || (event.shiftKey && event.key === "F10")) showMenu(event, book.ID);
            }}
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
              <ReadingStatusMenu value={book.ReadingStatus} title={book.Title} disabled={busy}
                onChange={(status) => onStatusChange(book, status)} />
            </div>
          </div>
        </div>
      {/each}
    </div>
  {/if}
</section>
