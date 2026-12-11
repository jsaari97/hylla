<script lang="ts">
  import type { Book, Tag } from "../bindings/github.com/jsaari97/hylla/internal/books/models";
  import { CreateTag, SetBookTag } from "../bindings/github.com/jsaari97/hylla/libraryservice";
  import type { ChangeTags } from "./tags";
  import Icon from "./Icon.svelte";

  export let book: Book;
  export let tags: Tag[];
  export let busy: boolean;
  export let changeTags: ChangeTags;

  let open = false;
  let query = "";
  $: name = query.trim();
  $: matches = tags.filter((tag) => tag.Name.toLowerCase().includes(name.toLowerCase()));
  $: exact = matches.find((tag) => tag.Name.toLowerCase() === name.toLowerCase());
  $: assigned = new Set(book.Tags?.map((tag) => tag.ID));

  async function assign(id: string, value: boolean) {
    if (await changeTags(() => SetBookTag(book.ID, id, value))) query = "";
  }

  async function submit(event: SubmitEvent) {
    event.preventDefault();
    if (!name || busy) return;
    if (exact) {
      if (!assigned.has(exact.ID)) await assign(exact.ID, true);
    } else if (await changeTags(() => CreateTag(name, book.ID))) {
      query = "";
    }
  }
</script>

<section aria-label="Book tags">
  <header>
    Tags
    <button disabled={busy} aria-expanded={open} onclick={() => { open = !open; query = ""; }}>
      {#if open}Done{:else}<Icon name="plus" size={12} />Add tag{/if}
    </button>
  </header>
  {#if book.Tags?.length}
    <div class="chips">
      {#each book.Tags as tag (tag.ID)}
        <button class="tag-chip" disabled={busy} aria-label={`Remove ${tag.Name} from this book`}
          onclick={() => assign(tag.ID, false)}>{tag.Name} ×</button>
      {/each}
    </div>
  {/if}
  {#if open}
    <form onsubmit={submit}>
      <input type="search" aria-label="Search or create a tag" placeholder="Search or create a tag…" bind:value={query}
        onkeydown={(event) => { if (event.key === "Escape") open = false; }} />
      <div class="choices">
        {#if name && !exact}
          <button type="submit" disabled={busy}>Create “{name}”</button>
        {/if}
        {#each matches as tag (tag.ID)}
          <label>
            <input type="checkbox" checked={assigned.has(tag.ID)} disabled={busy}
              onchange={(event) => assign(tag.ID, event.currentTarget.checked)} />
            {tag.Name}
          </label>
        {/each}
      </div>
    </form>
  {/if}
</section>

<style>
  section { padding: 8px 0; border-bottom: 1px solid var(--line); }
  header { display: flex; align-items: center; justify-content: space-between; }
  header button, .choices button { color: var(--accent); padding: 4px; font-weight: 550; }
  .chips { display: flex; flex-wrap: wrap; gap: 4px; margin: 4px 0; }
  input[type="search"] { width: 100%; border: 1px solid var(--line); border-radius: 6px; padding: 6px; margin: 6px 0; }
  .choices { max-height: 150px; overflow: auto; overflow-wrap: anywhere; }
  label { display: flex; align-items: center; gap: 6px; padding: 5px; cursor: pointer; accent-color: var(--accent); }
  label:hover, header button:hover { background: var(--sidebar); }
</style>
