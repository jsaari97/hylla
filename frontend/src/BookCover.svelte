<script module lang="ts">
  import { GetCover } from "../bindings/github.com/jsaari97/hylla/libraryservice";

  // The shelf and details panel share a request while either displays the book.
  const covers = new Map<string, { request: ReturnType<typeof GetCover>; users: number }>();
</script>

<script lang="ts">
  import { onMount } from "svelte";

  export let id: string;
  export let title: string;
  export let format: string;
  let source: string | undefined;
  let loaded = false;

  onMount(() => {
    if (format !== "epub" && format !== "pdf") {
      source = "";
      return;
    }
    // The parent can clear its selection before this component unmounts.
    const bookID = id;
    const entry = covers.get(bookID) ?? { request: GetCover(bookID), users: 0 };
    covers.set(bookID, entry);
    entry.users++;
    let mounted = true;
    void entry.request.then((cover) => {
      if (mounted) source = cover || "";
    }).catch(() => {
      if (mounted) source = "";
    });
    return () => {
      mounted = false;
      if (--entry.users === 0) {
        covers.delete(bookID);
        void entry.request.cancel().catch(() => {});
      }
    };
  });
</script>

{#if source !== ""}
  <span class="image-cover">
    {#if source}
      <img src={source} alt="Cover of {title}" class:loaded
        onload={() => loaded = true} onerror={() => source = ""} />
    {/if}
  </span>
{:else}
  <span class="format-cover" class:pdf={format === "pdf"} aria-hidden="true">
    <span class="cover-format">{format.toUpperCase()}</span>
    <span class="cover-lines"></span>
    <span class="cover-title">{title}</span>
  </span>
{/if}

<style>
  img { opacity: 0; }
  img.loaded { opacity: 1; }
  @media (prefers-reduced-motion: no-preference) {
    img { transition: opacity 150ms ease-out; }
  }
</style>
