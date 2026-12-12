<script lang="ts">
  import Icon from "./Icon.svelte";
  import type { Book } from "../bindings/github.com/jsaari97/hylla/internal/books/models";
  import { statusViews } from "./libraryView";

  export let libraryPath: string;
  export let books: Book[];
  export let statusFilter: string;
  export let formatFilter: string;
  export let deviceOnly: boolean;
  export let deviceCount: number | null;

  $: libraryName = libraryPath.split(/[\\/]/).filter(Boolean).pop() ?? "Library";
</script>

<aside class="sidebar" aria-label="Library navigation">
  <div class="window-drag-area" aria-hidden="true"></div>
  <nav aria-label="Reading status">
    {#each statusViews as view (view.value)}
      <button type="button" class="nav-item" class:active={statusFilter === view.value}
        aria-pressed={statusFilter === view.value} onclick={() => statusFilter = view.value}>
        <Icon name={view.icon} /><span>{view.label}</span>
        <span class="count">{books.filter((book) => view.value === "all" || book.ReadingStatus === view.value).length}</span>
      </button>
    {/each}
  </nav>
  {#if deviceCount !== null}
    <nav aria-label="Device">
      <button type="button" class="nav-item" class:active={deviceOnly}
        aria-pressed={deviceOnly} onclick={() => deviceOnly = !deviceOnly}>
        <Icon name="device" /><span>On device</span>
        <span class="count">{deviceCount}</span>
      </button>
    </nav>
  {/if}
  <p class="section-label formats-label">Formats</p>
  <nav aria-label="Book format">
    {#each [{ value: "all", label: "All formats" }, { value: "epub", label: "EPUB" }, { value: "pdf", label: "PDF" }] as format (format.value)}
      <button type="button" class="nav-item format-item" class:active={formatFilter === format.value}
        aria-pressed={formatFilter === format.value} onclick={() => formatFilter = format.value}>
        <span>{format.label}</span>
      </button>
    {/each}
  </nav>
  <slot />
  <div class="library-location" title={libraryPath}>
    <Icon name="folder" size={18} />
    <strong>{libraryName}</strong>
  </div>
</aside>

<style>
  nav + nav { margin-top: 3px; }
</style>
