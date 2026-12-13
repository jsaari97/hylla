<script lang="ts">
  import { onMount } from "svelte";
  import BookMenu from "./BookMenu.svelte";
  import TagPicker from "./TagPicker.svelte";
  import type { Anchor } from "./popup";
  import TagSidebar from "./TagSidebar.svelte";
  import { countTags, clearTags, matchesTags, toggleTag, type ChangeTags } from "./tags";
  import KoboPanel from "./KoboPanel.svelte";
  import type { Status } from "../bindings/github.com/jsaari97/hylla/internal/kobo/models";
  import BookDetails from "./BookDetails.svelte";
  import Bookshelf from "./Bookshelf.svelte";
  import ImportResults from "./ImportResults.svelte";
  import LibrarySetup from "./LibrarySetup.svelte";
  import LibrarySidebar from "./LibrarySidebar.svelte";
  import LibraryToolbar from "./LibraryToolbar.svelte";
  import { authorNames, statusViews, type BookView } from "./libraryView";
  import { Events, type CancellablePromise } from "@wailsio/runtime";
  import { CreateLibrary, DeleteBook, OpenBook, OpenLibrary, GetLibrary, ImportBooks, ImportFiles, SetReadingStatus, UpdateBookMetadata } from "../bindings/github.com/jsaari97/hylla/libraryservice";
  import type { Book, ReadingStatus, Tag } from "../bindings/github.com/jsaari97/hylla/internal/books/models";
  import type { FileImportResult } from "../bindings/github.com/jsaari97/hylla/models";

  let libraryPath = "";
  let books: Book[] = [];
  let tags: Tag[] = [];
  let tagFilter = clearTags();
  $: activeTags = tags.filter((tag) => tagFilter.ids.includes(tag.ID));
  let warnings: string[] = [];
  let results: FileImportResult[] = [];
  let errorMessage = "";
  let busy = true;
  let cancelled = false;
  let cancelImport: (() => void) | null = null;
  let search = "";
  let selectedID = "";
  let kobo: KoboPanel;
  let reader: Status | undefined;
  let deviceOnly = false;
  $: deviceFiles = new Set(reader?.Files);
  $: deviceIDs = new Set(books.filter(book => deviceFiles.has(`${book.ID}.${book.Format}`)).map(book => book.ID));
  $: if (!reader) deviceOnly = false;
  let statusFilter = "all";
  let formatFilter = "all";
  let sortOrder = "recent";
  let bookView: BookView = "grid";

  $: viewTitle = statusViews.find((view) => view.value === statusFilter)?.label ?? "All books";
  $: visibleBooks = books.filter((book) =>
    (!deviceOnly || deviceIDs.has(book.ID)) &&
    matchesTags(book.Tags, tagFilter) &&
    (statusFilter === "all" || book.ReadingStatus === statusFilter) &&
    (formatFilter === "all" || book.Format === formatFilter) &&
    `${book.Title} ${authorNames(book)} ${book.OriginalFilename}`.toLocaleLowerCase().includes(search.toLocaleLowerCase()),
  ).sort((a, b) => {
    if (sortOrder === "title") return a.Title.localeCompare(b.Title) || a.ID.localeCompare(b.ID);
    if (sortOrder === "author") return authorNames(a).localeCompare(authorNames(b)) || a.Title.localeCompare(b.Title);
    return String(b.CreatedAt).localeCompare(String(a.CreatedAt)) || a.ID.localeCompare(b.ID);
  });
  $: selectedBook = visibleBooks.find((book) => book.ID === selectedID);

  let details: BookDetails;
  let panel: { kind: "menu" | "tags"; id: string; anchor: Anchor } | undefined;
  $: counts = countTags(books);
  $: target = books.find(book => book.ID === panel?.id);

  function closePanel() {
    panel = undefined;
  }

  async function openFile(id: string, reveal: boolean) {
    closePanel();
    errorMessage = "";
    try {
      await OpenBook(id, reveal);
    } catch (error) {
      errorMessage = message(error);
    }
  }

  function message(error: unknown) {
    return error instanceof Error ? error.message : String(error);
  }

  async function refreshLibrary() {
    const library = await GetLibrary();
    libraryPath = library.Path;
    books = library.Books ?? [];
    tags = (library.Tags ?? []).sort((a, b) => a.Name.localeCompare(b.Name));
    for (const id of tagFilter.ids) {
      if (!tags.some((tag) => tag.ID === id)) tagFilter = toggleTag(tagFilter, id);
    }
    warnings = library.Warnings ?? [];
  }

  const changeTags: ChangeTags = async (action) => {
    if (busy) return false;
    busy = true;
    errorMessage = "";
    try {
      await action();
      await refreshLibrary();
      return true;
    } catch (error) {
      errorMessage = message(error);
      return false;
    } finally {
      busy = false;
    }
  };

  async function changeReadingStatus(book: Book, status: ReadingStatus) {
    if (busy || book.ReadingStatus === status) return;
    busy = true;
    errorMessage = "";
    try {
      const updated = await SetReadingStatus(book.ID, status);
      books = books.map((stored) => stored.ID === updated.ID ? updated : stored);
    } catch (error) {
      errorMessage = message(error);
    } finally {
      busy = false;
    }
  }

  async function deleteBook(id: string) {
    if (busy) return;
    busy = true;
    errorMessage = "";
    try {
      await DeleteBook(id);
      if (selectedID === id) selectedID = "";
      books = books.filter((book) => book.ID !== id);
      results = results.filter((result) => result.BookID !== id);
      await refreshLibrary();
    } catch (error) {
      errorMessage = message(error);
    } finally {
      busy = false;
    }
  }

  async function saveMetadata(id: string, title: string, authors: string[]) {
    busy = true;
    try {
      const updated = await UpdateBookMetadata(id, title, authors);
      books = books.map((stored) => stored.ID === updated.ID ? updated : stored);
    } finally {
      busy = false;
    }
  }

  async function selectLibrary(action: () => Promise<string>) {
    busy = true;
    errorMessage = "";
    try {
      const path = await action();
      if (path) {
        libraryPath = path;
        await refreshLibrary();
      }
    } catch (error) {
      errorMessage = message(error);
    } finally {
      busy = false;
    }
  }

  async function importBooks(action: () => CancellablePromise<FileImportResult[] | null>) {
    if (busy) return;
    if (!libraryPath) {
      errorMessage = "Create or open a library before you import books.";
      return;
    }
    busy = true;
    cancelled = false;
    errorMessage = "";
    results = [];
    const pending = action();
    cancelImport = () => {
      cancelled = true;
      void pending.cancel().catch(() => {});
    };
    try {
      results = (await pending) ?? [];
      const imported = results.filter((result) => result.BookID);
      if (imported.length) showBook(imported[imported.length - 1].BookID);
    } catch (error) {
      if (!cancelled) errorMessage = message(error);
    } finally {
      cancelImport = null;
      try {
        await refreshLibrary();
      } catch (error) {
        errorMessage = message(error);
      }
      busy = false;
    }
  }

  function showBook(id: string) {
    clearFilters();
    selectedID = id;
  }

  function clearFilters() {
    tagFilter = clearTags();
    search = "";
    deviceOnly = false;
    statusFilter = "all";
    formatFilter = "all";
  }

  onMount(() => {
    const unsubscribe = Events.On("books-dropped", (event) => {
      const paths: unknown = event.data;
      if (Array.isArray(paths) && paths.every((path) => typeof path === "string")) {
        void importBooks(() => ImportFiles(paths));
      }
    });
    void refreshLibrary()
      .catch((error) => { errorMessage = message(error); })
      .finally(() => { busy = false; });
    return unsubscribe;
  });
</script>

<svelte:head>
  <meta name="description" content="Hylla is a desktop application for managing a book library." />
</svelte:head>

<div class="app-frame">
  {#if libraryPath}
    <main class="library-shell" aria-busy={busy}>
      <LibrarySidebar {libraryPath} {books} bind:statusFilter bind:formatFilter
        bind:deviceOnly deviceCount={reader ? deviceIDs.size : null}>
        <TagSidebar {counts} {tags} {books} {busy} {changeTags} bind:filter={tagFilter} />
      </LibrarySidebar>

      <section class="workspace" aria-label="Book library">
        <LibraryToolbar
          {viewTitle} bind:search bind:sortOrder bind:bookView
          filteredCount={deviceOnly || activeTags.length || tagFilter.untagged || search || statusFilter !== "all" || formatFilter !== "all" ? visibleBooks.length : null}
          {busy} {cancelled} {cancelImport} onImport={() => importBooks(ImportBooks)}
        >
          {#each activeTags as tag (tag.ID)}
            <button class="tag-chip" aria-label={`Remove filter ${tag.Name}`}
              onclick={() => tagFilter = toggleTag(tagFilter, tag.ID)}>{tag.Name} ×</button>
          {/each}
          {#if tagFilter.untagged}
            <button class="tag-chip" aria-label="Remove Untagged filter" onclick={() => tagFilter = clearTags()}>Untagged ×</button>
          {/if}
        </LibraryToolbar>
        <div class="collection-scroll">
          {#if errorMessage}<p class="error notice" role="alert">{errorMessage}</p>{/if}
          {#each warnings as warning, index (index)}<p class="warning notice" role="status">{warning}</p>{/each}
          {#if cancelled}<p class="notice" role="status">Import stopped. Books already imported remain in your library.</p>{/if}
          <ImportResults {results} onDismiss={() => results = []} onShowBook={showBook} />
          <Bookshelf
            {visibleBooks} libraryEmpty={books.length === 0} {selectedID} {bookView} {busy}
            onMenu={(id, anchor) => { selectedID = id; panel = { kind: "menu", id, anchor }; }}
            onSelect={(id) => selectedID = id}
            onClearFilters={clearFilters}
            onStatusChange={changeReadingStatus}
          />
        </div>
      </section>

      <BookDetails
        bind:this={details} {selectedBook} {busy}
        onTags={(anchor) => panel = { kind: "tags", id: selectedID, anchor }} onClose={() => selectedID = ""}
        onStatusChange={changeReadingStatus} onSave={saveMetadata} onDelete={deleteBook}
      >
        <KoboPanel bind:this={kobo} book={selectedBook} bind:busy bind:reader />
      </BookDetails>
      {#if panel && target}
        {@const book = target}
        {@const anchor = panel.anchor}
        {#key anchor}
          {#if panel.kind === "menu"}
            <BookMenu {book} {anchor} close={closePanel}
              onSend={reader && !deviceIDs.has(book.ID) ? () => { closePanel(); void kobo.sendToDevice(book); } : undefined}
              onRemoveFromDevice={reader && deviceIDs.has(book.ID) ? () => { closePanel(); void kobo.confirmRemoval(book.ID); } : undefined}
              onFile={(reveal) => openFile(book.ID, reveal)}
              onStatus={(status) => { closePanel(); void changeReadingStatus(book, status); }}
              onTags={() => panel = { kind: "tags", id: book.ID, anchor }}
              onEdit={() => { closePanel(); details.editMetadata(); }}
              onDelete={() => { closePanel(); details.confirmDelete(); }} />
          {:else}
            <TagPicker {book} {anchor} {tags} {counts} {busy} {changeTags} close={closePanel} />
          {/if}
        {/key}
      {/if}
    </main>
  {:else}
    <LibrarySetup
      {busy} {errorMessage}
      onCreate={() => selectLibrary(CreateLibrary)}
      onOpen={() => selectLibrary(OpenLibrary)}
    />
  {/if}
</div>
