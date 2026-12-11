<script lang="ts">
  import Icon from "./Icon.svelte";
  import type { FileImportResult } from "../bindings/github.com/jsaari97/hylla/models";

  export let results: FileImportResult[];
  export let onDismiss: () => void;
  export let onShowBook: (id: string) => void;

  $: importSummary = [
    { count: results.filter((result) => result.BookID && !result.Duplicate).length, label: "imported" },
    { count: results.filter((result) => result.Duplicate).length, label: "already in library" },
    { count: results.filter((result) => result.Error).length, label: "failed" },
  ].filter(({ count }) => count > 0).map(({ count, label }) => `${count} ${label}`).join(" · ");
</script>

{#if results.length}
  <section class="import-results notice" aria-label="Import results" aria-live="polite">
    <div class="notice-heading">
      <strong>{importSummary}</strong>
      <button type="button" class="icon-button" aria-label="Dismiss import results" onclick={onDismiss}><Icon name="close" size={14} /></button>
    </div>
    <details>
      <summary>Show details</summary>
      <ul>
        {#each results as result (result)}
          <li class:error={!!result.Error}>
            {#if result.Error}
              {result.Filename}: {result.Error}
            {:else}
              <button type="button" class="text-button" onclick={() => onShowBook(result.BookID)}>
                {result.Title} — {result.Duplicate ? "Already in library" : "Imported"}
              </button>
            {/if}
          </li>
        {/each}
      </ul>
    </details>
  </section>
{/if}
