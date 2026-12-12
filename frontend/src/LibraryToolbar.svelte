<script lang="ts">
  import Dropdown from "./Dropdown.svelte";
  import Icon from "./Icon.svelte";
  import type { BookView } from "./libraryView";

  export let viewTitle: string;
  export let search: string;
  export let sortOrder: string;
  export let bookView: BookView;
  export let filteredCount: number | null;
  export let busy: boolean;
  export let cancelled: boolean;
  export let cancelImport: (() => void) | null;
  export let onImport: () => void;

  const sortOptions = [
    { value: "recent", label: "Date added" },
    { value: "title", label: "Title" },
    { value: "author", label: "Author" },
  ];
</script>

<header class="library-toolbar">
  <h1>{viewTitle}</h1>
  <label class="search-field">
    <Icon name="search" size={15} />
    <span class="sr-only">Search books</span>
    <input
      type="search"
      bind:value={search}
      placeholder="Search books"
      autocomplete="off"
      autocorrect="off"
      autocapitalize="off"
      spellcheck="false"
    />
  </label>
  {#if cancelImport}
    <button type="button" class="secondary" disabled={cancelled} onclick={cancelImport}>
      {cancelled ? "Stopping…" : "Stop import"}
    </button>
  {/if}
  <button type="button" class="primary import-button" disabled={busy} onclick={onImport}>
    <Icon name="plus" /><span>{cancelImport ? "Importing…" : "Import books"}</span>
  </button>
</header>
<div class="collection-toolbar">
  {#if filteredCount !== null}
    <span>{filteredCount} {filteredCount === 1 ? "book" : "books"}</span>
  {/if}
  <slot />
  <div class="collection-controls">
    <div class="sort-field">
      <span>Sort by</span>
      <Dropdown label="Sort books by" options={sortOptions} value={sortOrder}
        onChange={(order) => sortOrder = order} />
    </div>
    <div class="view-switch" role="group" aria-label="Book view">
      <button type="button" class:active={bookView === "grid"} aria-label="Grid view" title="Grid view"
        aria-pressed={bookView === "grid"} onclick={() => bookView = "grid"}><Icon name="grid" size={14} /></button>
      <button type="button" class:active={bookView === "list"} aria-label="List view" title="List view"
        aria-pressed={bookView === "list"} onclick={() => bookView = "list"}><Icon name="list" size={15} /></button>
    </div>
  </div>
</div>
