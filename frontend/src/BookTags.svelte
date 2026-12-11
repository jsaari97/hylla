<script lang="ts">
  import type { Book } from "../bindings/github.com/jsaari97/hylla/internal/books/models";
  import Icon from "./Icon.svelte";
  import type { Anchor } from "./popup";

  export let book: Book;
  export let busy: boolean;
  export let onEdit: (anchor: Anchor) => void;

  function edit(trigger: HTMLButtonElement) {
    const rect = trigger.getBoundingClientRect();
    onEdit({ trigger, x: rect.right - 280, y: rect.bottom + 5 });
  }
</script>

<section aria-label="Book tags">
  <header>
    Tags
    <button disabled={busy} aria-haspopup="dialog" aria-label="Edit tags" onclick={(event) => edit(event.currentTarget)}>
      {#if book.Tags?.length}Edit{:else}<Icon name="plus" size={13} />Add tags{/if}
    </button>
  </header>
  {#if book.Tags?.length}
    <div class="chips">
      {#each book.Tags as tag (tag.ID)}
        <span class="tag-chip">{tag.Name}</span>
      {/each}
    </div>
  {/if}
</section>

<style>
  section { padding: 8px 0; border-bottom: 1px solid var(--line); }
  header { display: flex; align-items: center; justify-content: space-between; font-size: 11px; }
  button { color: var(--accent); padding: 4px 6px; font-size: 12px; font-weight: 550; }
  button:hover { background: var(--sidebar); }
  .chips { display: flex; flex-wrap: wrap; gap: 4px; margin: 4px 0; }
</style>
