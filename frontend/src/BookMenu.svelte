<script lang="ts">
  import { onDestroy, onMount, tick } from "svelte";
  import type { Book, ReadingStatus } from "../bindings/github.com/jsaari97/hylla/internal/books/models";
  import { readingStatuses, sendToDeviceLabel } from "./libraryView";
  import { popup, type Anchor } from "./popup";
  import { fade } from "svelte/transition";
  import Icon from "./Icon.svelte";

  export let book: Book;
  export let anchor: Anchor;
  export let close: () => void;
  export let onFile: (reveal: boolean) => void;
  export let onStatus: (value: ReadingStatus) => void;
  export let onSend: (() => void) | undefined;
  export let onRemoveFromDevice: (() => void) | undefined;
  export let onTags: () => void;
  export let onEdit: () => void;
  export let onDelete: () => void;

  // Keep the blur at a fixed size and fade each surface directly.
  const reducedMotion = window.matchMedia("(prefers-reduced-motion: reduce)");
  const enter = () => ({ duration: reducedMotion.matches ? 0 : 120 });
  const exit = () => ({ duration: reducedMotion.matches ? 0 : 90 });

  let menu: HTMLDivElement;
  let statusButton: HTMLButtonElement;
  let submenu: HTMLDivElement;
  let statuses = false;
  let left = false;
  let timer: number;
  const submenuWidth = 154;

  function placeSubmenu() {
    left = menu.offsetLeft + menu.offsetWidth + submenuWidth + 8 > window.innerWidth;
  }

  onMount(placeSubmenu);

  async function showStatuses(focus: boolean) {
    clearTimeout(timer);
    placeSubmenu();
    statuses = true;
    if (focus) {
      await tick();
      submenu?.querySelector<HTMLButtonElement>('[aria-checked="true"]')?.focus();
    }
  }

  function hideStatuses() {
    clearTimeout(timer);
    if (submenu?.contains(document.activeElement)) statusButton.focus();
    statuses = false;
  }

  function hover(show: boolean) {
    clearTimeout(timer);
    if (show === statuses) return;
    timer = window.setTimeout(() => {
      if (show) void showStatuses(false);
      else hideStatuses();
    }, show ? 150 : 220);
  }
  onDestroy(() => clearTimeout(timer));

  function navigate(event: KeyboardEvent) {
    const row = event.target as HTMLButtonElement;
    const rows = Array.from(row.closest('[role="menu"]')!.querySelectorAll("button"));
    const index = rows.indexOf(row);
    const inSubmenu = submenu?.contains(row);
    let next: HTMLButtonElement | undefined;
    switch (event.key) {
      case "ArrowUp": next = rows[(index + rows.length - 1) % rows.length]; break;
      case "ArrowDown": next = rows[(index + 1) % rows.length]; break;
      case "Home": next = rows[0]; break;
      case "End": next = rows[rows.length - 1]; break;
      case "ArrowRight":
        if (row === statusButton) void showStatuses(true);
        break;
      case "Escape":
      case "ArrowLeft":
        if (!statuses) return;
        hideStatuses();
        statusButton.focus();
        break;
      case "Tab": close(); anchor.trigger.focus({ preventScroll: true }); return;
      default: return;
    }
    event.preventDefault();
    if (next) {
      if (!inSubmenu) hideStatuses();
      next.focus();
    }
  }
</script>

<svelte:window onresize={placeSubmenu} />

<div class="menu" bind:this={menu} use:popup={{ anchor, close }}>
  <div class="book-popup" in:fade|global={enter()} out:fade|global={exit()}
    onoutrostart={() => clearTimeout(timer)}
    role="menu" tabindex="-1" onkeydown={navigate} aria-label={book.Title}>
    <button role="menuitem" onclick={() => onFile(false)}><Icon name="open" />Open</button>
    <button role="menuitem" onclick={() => onFile(true)}>
      <Icon name="folder" />{navigator.platform.startsWith("Mac") ? "Show in Finder" : "Show in folder"}
    </button>
    {#if onSend}
      <button role="menuitem" onclick={onSend}><Icon name="device" />{sendToDeviceLabel}</button>
    {:else if onRemoveFromDevice}
      <button role="menuitem" onclick={onRemoveFromDevice}><Icon name="device" />Remove from device…</button>
    {/if}
    <hr />
    <button role="menuitem" bind:this={statusButton} aria-haspopup="menu" aria-expanded={statuses}
      onpointerenter={() => hover(true)} onpointerleave={() => hover(false)}
      onclick={() => showStatuses(true)}>
      <Icon name="reading" />Reading status
      <span class={["arrow", { left }]}><Icon name="chevron" size={13} /></span>
    </button>
    <button role="menuitem" onclick={onTags}><Icon name="tag" />Edit tags…</button>
    <button role="menuitem" onclick={onEdit}><Icon name="edit" />Edit metadata…</button>
    <hr />
    <button role="menuitem" class="delete" onclick={onDelete}><Icon name="trash" />Delete book…</button>
  </div>
  {#if statuses}
    <div class={["book-popup submenu", { left }]} bind:this={submenu} role="menu" tabindex="-1" onkeydown={navigate} aria-label="Reading status"
      style:width={submenuWidth + "px"} style:top={statusButton.offsetTop - 5 + "px"}
      onpointerenter={() => hover(true)} onpointerleave={() => hover(false)}
      in:fade={enter()} out:fade|global={exit()}>
      {#each readingStatuses as status (status.value)}
        <button role="menuitemradio" aria-checked={book.ReadingStatus === status.value}
          onclick={() => onStatus(status.value)}>
          <Icon name={status.icon} />{status.label}
          {#if book.ReadingStatus === status.value}<span><Icon name="check" size={15} /></span>{/if}
        </button>
      {/each}
    </div>
  {/if}
</div>

<style>
  .menu { position: fixed; z-index: 100; width: 220px; }
  .menu:has(> :global(.book-popup:first-child[inert])) { pointer-events: none; }
  .book-popup { position: relative; padding: 5px; }
  .submenu { position: absolute; left: 100%; }
  .submenu.left { left: auto; right: 100%; }
  button { transition: none; width: 100%; justify-content: flex-start; gap: 10px; padding: 5px 9px; }
  span { display: flex; margin-left: auto; }
  .arrow { transform: rotate(-90deg); }
  .arrow.left { transform: rotate(90deg); }
  hr { border: none; border-top: 1px solid #142a1b1c; margin: 4px 7px; }
  .delete { color: #b12d29; --highlight: #b12d29; }
</style>
