<script lang="ts">
  import { tick } from "svelte";
  import type { Book, ReadingStatus } from "../bindings/github.com/jsaari97/hylla/internal/books/models";
  import { readingStatuses } from "./libraryView";
  import { popup, type Anchor } from "./popup";
  import Icon from "./Icon.svelte";

  export let book: Book;
  export let anchor: Anchor;
  export let close: () => void;
  export let onFile: (reveal: boolean) => void;
  export let onStatus: (value: ReadingStatus) => void;
  export let onTags: () => void;
  export let onEdit: () => void;
  export let onDelete: () => void;

  let menu: HTMLDivElement;
  let statuses = false;
  async function switchMenu(show: boolean) {
    statuses = show;
    await tick();
    menu?.querySelector<HTMLButtonElement>(show ? '[aria-checked="true"]' : '[aria-haspopup]')?.focus();
  }

  function navigate(event: KeyboardEvent) {
    const rows = Array.from(menu.querySelectorAll("button"));
    const index = rows.indexOf(event.target as HTMLButtonElement);
    switch (event.key) {
      case "ArrowUp": rows[(index + rows.length - 1) % rows.length].focus(); break;
      case "ArrowDown": rows[(index + 1) % rows.length].focus(); break;
      case "ArrowRight": if (rows[index]?.hasAttribute("aria-haspopup")) void switchMenu(true); break;
      case "Escape":
      case "ArrowLeft": if (!statuses) return; void switchMenu(false); break;
      default: return;
    }
    event.preventDefault();
  }
</script>

<div class="book-popup menu" bind:this={menu} role="menu" tabindex="-1"
  aria-label={statuses ? "Reading status" : book.Title} onkeydown={navigate} use:popup={{ anchor, close }}>
  {#if statuses}
    <button role="menuitem" onclick={() => switchMenu(false)}>‹ Reading status</button>
    <hr />
    {#each readingStatuses as status (status.value)}
      <button role="menuitemradio" aria-checked={book.ReadingStatus === status.value}
        onclick={() => onStatus(status.value)}>
        {status.label}
        {#if book.ReadingStatus === status.value}<Icon name="check" size={15} />{/if}
      </button>
    {/each}
  {:else}
    <button role="menuitem" onclick={() => onFile(false)}>Open</button>
    <button role="menuitem" onclick={() => onFile(true)}>{navigator.platform.startsWith("Mac") ? "Show in Finder" : "Show in folder"}</button>
    <hr />
    <button role="menuitem" aria-haspopup="menu" onclick={() => switchMenu(true)}>Reading status <span>›</span></button>
    <button role="menuitem" onclick={onTags}>Edit tags…</button>
    <button role="menuitem" onclick={onEdit}>Edit metadata…</button>
    <hr />
    <button role="menuitem" class="delete" onclick={onDelete}>Delete book…</button>
  {/if}
</div>

<style>
  .menu { width: 194px; padding: 5px; }
  button { width: 100%; justify-content: space-between; padding: 4px 10px; }
  button:focus-visible, button:hover { background: var(--selection); outline-offset: -2px; }
  span { font-size: 18px; line-height: 1; }
  hr { border: none; border-top: 1px solid var(--line); margin: 4px 6px; }
  .delete { color: #b12d29; }
  .delete:hover, .delete:focus-visible { background: #fcebea; }
</style>
