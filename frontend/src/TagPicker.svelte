<script lang="ts">
  import type { Book, Tag } from "../bindings/github.com/jsaari97/hylla/internal/books/models";
  import { CreateTag, SetBookTag } from "../bindings/github.com/jsaari97/hylla/libraryservice";
  import { tagChoices, type ChangeTags } from "./tags";
  import { popup, popupMotion, type Anchor } from "./popup";
  import Icon from "./Icon.svelte";

  export let book: Book;
  export let anchor: Anchor;
  export let tags: Tag[];
  export let counts: Map<string, number>;
  export let busy: boolean;
  export let changeTags: ChangeTags;
  export let close: () => void;

  // Keep the initial groups stable while check marks and counts change.
  const initial = new Set(book.Tags?.map(tag => tag.ID));
  let query = "";
  let search: HTMLInputElement;
  let list: HTMLDivElement;
  let failed = false;
  $: assigned = new Set(book.Tags?.map(tag => tag.ID));
  $: choices = tagChoices(tags, initial, query);
  $: groups = [choices.assigned, choices.other];

  async function toggle(tag: Tag) {
    if (busy) return;
    failed = !await changeTags(() => SetBookTag(book.ID, tag.ID, !assigned.has(tag.ID)));
  }

  async function create() {
    if (busy || !choices.canCreate) return;
    const submitted = query;
    failed = !await changeTags(() => CreateTag(submitted.trim(), book.ID));
    if (!failed && query === submitted) query = "";
    search?.focus();
  }

  function navigate(event: KeyboardEvent) {
    if (event.isComposing) return;
    const rows = Array.from(list.querySelectorAll("button"));
    if (event.key === "Enter" && event.target === search) {
      event.preventDefault();
      const exact = tags.find(tag => tag.Name.toLocaleLowerCase() === query.trim().toLocaleLowerCase());
      if (exact) void toggle(exact);
      else if (choices.canCreate) void create();
      else rows[0]?.focus();
    }
    if (event.key !== "ArrowDown" && event.key !== "ArrowUp") return;
    event.preventDefault();
    const index = rows.indexOf(event.target as HTMLButtonElement);
    const next = event.key === "ArrowDown" ? index + 1 : index < 0 ? rows.length - 1 : index - 1;
    (rows[next] ?? search).focus();
  }
</script>

<div class="book-popup picker" role="dialog" aria-label={'Edit tags for ' + book.Title}
  in:popupMotion|global out:popupMotion|global={{ closing: true }}
  tabindex="-1" use:popup={{ anchor, close }} onkeydown={navigate}>
  <header>Edit tags<button onclick={() => { close(); anchor.trigger.focus({ preventScroll: true }); }}>Done</button></header>
  <div class="search">
    <Icon name="search" size={15} />
    <input
      bind:this={search} type="search" bind:value={query}
      aria-label="Search or create a tag" placeholder="Search or create a tag…"
      autocomplete="off" autocorrect="off" autocapitalize="off" spellcheck="false"
    />
  </div>
  {#if failed}<p class="error" role="alert">Could not save tag changes.</p>{/if}
  <div class="choices" bind:this={list}>
    {#each groups as group, i (i)}
      {#if group.length && !query.trim()}
        <h4>{i === 0 ? "Initially assigned" : "Other tags"}</h4>
      {/if}
      {#each group as tag (tag.ID)}
        <button aria-pressed={assigned.has(tag.ID)} aria-disabled={busy} onclick={() => toggle(tag)}>
          <span>{#if assigned.has(tag.ID)}<Icon name="check" size={15} />{/if}</span>
          {tag.Name}
          <small>{counts.get(tag.ID) ?? 0}</small>
        </button>
      {/each}
    {/each}
    {#if choices.canCreate}
      <button class="create" aria-disabled={busy} onclick={create}><Icon name="plus" size={15} />Create “{query.trim()}”</button>
    {:else if !tags.length}
      <p>Enter a name to create your first tag.</p>
    {/if}
  </div>
</div>

<style>
  .picker { display: flex; flex-direction: column; width: 280px; padding: 6px; }
  header { display: flex; align-items: center; justify-content: space-between; padding-left: 8px; font-weight: 600; }
  header button, .create { color: var(--accent); font-weight: 550; }
  .search { display: flex; align-items: center; gap: 6px; margin: 5px 6px 7px; padding: 6px 8px; color: var(--muted); border: 1px solid var(--line); border-radius: 7px; }
  .search:focus-within { border-color: var(--accent); box-shadow: 0 0 0 2px var(--selection); }
  input { flex: 1; min-width: 0; padding: 0; background: transparent; border: none; outline: none; color: #292d2b; }
  .choices { overflow: auto; max-height: 270px; }
  h4, p { margin: 7px 8px 4px; color: var(--muted); font-size: 12px; }
  h4 { font-size: 10px; text-transform: uppercase; letter-spacing: .06em; }
  .choices button { width: 100%; justify-content: start; text-align: left; padding: 5px 8px; overflow-wrap: anywhere; }
  span { display: flex; flex: 0 0 15px; }
  small { margin-left: auto; color: #606c64; font-variant-numeric: tabular-nums; }
  [aria-pressed="true"] { background: #36634b10; color: var(--accent); }
  button:is(:hover, :focus-visible) small { color: inherit; }
</style>
