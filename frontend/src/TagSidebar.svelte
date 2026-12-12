<script lang="ts">
  import type { Book, Tag } from "../bindings/github.com/jsaari97/hylla/internal/books/models";
  import { CreateTag, DeleteTag, RenameTag } from "../bindings/github.com/jsaari97/hylla/libraryservice";
  import { clearTags, toggleTag, type ChangeTags, type TagFilter } from "./tags";
  import Dropdown from "./Dropdown.svelte";
  import Icon from "./Icon.svelte";

  export let tags: Tag[];
  export let books: Book[];
  export let counts: Map<string, number>;
  export let busy: boolean;
  export let filter: TagFilter;
  export let changeTags: ChangeTags;

  const matchOptions = [
    { value: "all", label: "Match all" },
    { value: "any", label: "Match any" },
  ] as const;

  let dialog: HTMLDialogElement;
  let target: Tag | undefined;
  let name = "";
  let deleting = false;
  let failed = false;

  $: affected = target ? counts.get(target.ID) ?? 0 : 0;
  $: action = deleting ? "Delete tag" : target ? "Rename tag" : "Create tag";

  function manage(tag?: Tag) {
    if (busy) return;
    target = tag;
    name = tag?.Name ?? "";
    deleting = false;
    failed = false;
    dialog.showModal();
  }

  async function submit(event: SubmitEvent) {
    event.preventDefault();
    const tag = target;
    failed = !await changeTags(() => {
      if (!tag) return CreateTag(name, "");
      return deleting ? DeleteTag(tag.ID) : RenameTag(tag.ID, name);
    });
    if (!failed) dialog.close();
  }
</script>

<section aria-label="Tags">
  <header class="section-label">
    Tags
    {#if filter.ids.length || filter.untagged}
      <button onclick={() => filter = clearTags()}>Clear</button>
    {/if}
    <button class="icon-button" disabled={busy} aria-label="Create tag" onclick={() => manage()}>
      <Icon name="plus" size={14} />
    </button>
  </header>
  {#if filter.ids.length > 1}
    <Dropdown label="Match selected tags" options={matchOptions} value={filter.mode}
      onChange={(mode) => filter = { ...filter, mode }} />
  {/if}
  {#each tags as tag (tag.ID)}
    <div role="group" class:active={filter.ids.includes(tag.ID)}
      oncontextmenu={(event) => { event.preventDefault(); manage(tag); }}>
      <label title={tag.Name}>
        <input type="checkbox" checked={filter.ids.includes(tag.ID)}
          onchange={() => filter = toggleTag(filter, tag.ID)} />
        <span>{tag.Name}</span>
      </label>
      <span class="count">{counts.get(tag.ID) ?? 0}</span>
      <button class="more" disabled={busy} aria-label={`Manage ${tag.Name}`} onclick={() => manage(tag)}>•••</button>
    </div>
  {/each}
  <div class:active={filter.untagged}>
    <label>
      <input type="checkbox" checked={filter.untagged}
        onchange={() => filter = { ...clearTags(), untagged: !filter.untagged }} />
      Untagged
    </label>
    <span class="count">{books.filter((book) => !book.Tags?.length).length}</span>
  </div>
</section>

<dialog bind:this={dialog} aria-labelledby="tag-title">
  <form onsubmit={submit}>
    <h2 id="tag-title">{action}</h2>
    {#if deleting}
      <p>Remove “{target?.Name}” from {affected} {affected === 1 ? "book" : "books"} and delete the tag? All books will stay in the library.</p>
    {:else}
      <input
        aria-label="Tag name" placeholder="Tag name" bind:value={name} disabled={busy}
        autocomplete="off" autocorrect="off" autocapitalize="off" spellcheck="false"
      />
    {/if}
    {#if failed}<p role="alert">Cannot save this change. Check the tag name and library.</p>{/if}
    <footer>
      {#if target && !deleting}
        <button type="button" class="delete" disabled={busy} onclick={() => { deleting = true; failed = false; }}>Delete…</button>
      {/if}
      <button type="button" class="secondary" disabled={busy} onclick={() => dialog.close()}>Cancel</button>
      <button type="submit" class="primary" class:danger={deleting} disabled={busy || (!deleting && !name.trim())}>{action}</button>
    </footer>
  </form>
</dialog>

<style>
  section { display: flex; flex-direction: column; gap: 3px; margin-top: 20px; font-size: 12px; }
  section > :global(.trigger) { min-height: 30px; padding-inline: 11px 9px; }
  header, div, label, footer { display: flex; align-items: center; }
  header { padding-right: 2.5px; margin-bottom: 4px; }
  header button { padding: 3px 6px; min-height: 24px; color: var(--accent); }
  header button:first-of-type { margin-left: auto; }
  div { border-radius: 6px; padding: 0 12px; position: relative; }
  div:hover { background: #e3e7e3; }
  div.active { background: var(--selection); color: #274c37; font-weight: 600; }
  label { min-width: 0; gap: 9px; flex: 1; cursor: pointer; min-height: 30px; }
  label span { white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  input[type="checkbox"] { margin: 0; accent-color: var(--accent); }
  .more { position: absolute; right: 4px; opacity: 0; padding: 4px; min-height: 22px; font-size: 10px; }
  div:is(:hover, :focus-within) .more { opacity: 1; }
  div:is(:hover, :focus-within):has(.more) .count { visibility: hidden; }
  .count { padding-left: 6px; min-width: 20px; text-align: right; }
  dialog { width: min(360px, 90vw); border: 1px solid var(--line); padding: 20px; border-radius: 12px; color: inherit; overflow-wrap: anywhere; }
  dialog::backdrop { background: #17241d55; }
  form { display: grid; gap: 16px; }
  h2 { font-size: 16px; }
  form input { width: 100%; padding: 7px; border: 1px solid var(--line); border-radius: 6px; }
  footer { justify-content: flex-end; gap: 8px; }
  .delete, [role="alert"] { margin-right: auto; color: #983f39; }
  .danger, .danger:enabled:hover { background: #983f39; border-color: #983f39; }
</style>
