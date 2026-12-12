<script lang="ts">
  import { onMount, tick } from "svelte";
  import { EjectKobo, GetKobo, RemoveFromKobo, SendToKobo } from "../bindings/github.com/jsaari97/hylla/libraryservice";
  import type { Status } from "../bindings/github.com/jsaari97/hylla/internal/kobo/models";
  import type { Book } from "../bindings/github.com/jsaari97/hylla/internal/books/models";
  import { sendToDeviceLabel } from "./libraryView";
  import Icon from "./Icon.svelte";

  export let book: Book | undefined;
  export let busy: boolean;

  export let reader: Status | undefined;
  let checking: Promise<void> | undefined;
  let pending = "";
  let showSending = false;
  let sendingTimer: ReturnType<typeof setTimeout>;
  let ejectedName = "";
  let hideConfirmation: ReturnType<typeof setTimeout>;
  let failure = "";
  let scanError = "";
  let confirmID = "";
  let cancelRemoval: HTMLButtonElement | undefined;
  $: onDevice = book && reader?.Files?.includes(`${book.ID}.${book.Format}`);
  $: if (!onDevice || confirmID !== book?.ID) confirmID = "";

  function freeSpace(bytes: number) {
    return bytes >= 1e9 ? (bytes / 1e9).toFixed(1) + " GB" : Math.floor(bytes / 1e6) + " MB";
  }

  async function refresh() {
    try {
      const current = await GetKobo();
      if (current.Key) ejectedName = "";
      if (current.Key !== reader?.Key) confirmID = "";
      reader = current.Key ? current : undefined;
      scanError = "";
    } catch (error) {
      reader = undefined;
      ejectedName = "";
      scanError = error instanceof Error ? error.message : String(error);
    } finally {
      checking = undefined;
    }
  }

  onMount(() => {
    checking = refresh();
    const timer = setInterval(() => {
      if (!checking && !pending) checking = refresh();
    }, 5000);
    return () => {
      clearInterval(timer);
      clearTimeout(sendingTimer);
      clearTimeout(hideConfirmation);
    };
  });

  export async function confirmRemoval(id: string) {
    if (busy || !onDevice || id !== book?.ID) return;
    confirmID = id;
    await tick();
    cancelRemoval?.focus();
  }

  export function sendToDevice(target: Book) {
    return perform("send", target);
  }

  async function perform(action: "send" | "remove" | "eject", target = book) {
    if (!reader || busy) return;
    if (action !== "eject" && !target) return;
    const key = reader.Key;
    busy = true;
    confirmID = "";
    failure = "";
    pending = action;
    if (action === "send") {
      sendingTimer = setTimeout(() => showSending = true, 500);
    }
    try {
      if (checking) await checking;
      if (reader?.Key !== key) return;
      if (action === "eject") {
        await EjectKobo(key);
        ejectedName = reader.Name;
        reader = undefined;
        clearTimeout(hideConfirmation);
        hideConfirmation = setTimeout(() => ejectedName = "", 5000);
      } else if (target) {
        const transfer = action === "remove" ? RemoveFromKobo : SendToKobo;
        await transfer(key, target.ID);
      }
    } catch (error) {
      failure = error instanceof Error ? error.message : String(error);
    } finally {
      if (!ejectedName) await refresh();
      clearTimeout(sendingTimer);
      showSending = false;
      pending = "";
      busy = false;
    }
  }
</script>

{#if reader || ejectedName || failure || scanError}
  <section aria-label="Kobo USB">
    {#if ejectedName || (reader && pending === "eject")}
      <div class="device" role="status" aria-atomic="true">
        {#if ejectedName}
          <Icon name="read" size={16} />
        {:else}
          <span class="spinner" aria-hidden="true"></span>
        {/if}
        <div>
          <strong>{ejectedName || reader?.Name}</strong>
          <p>{ejectedName ? "Safe to disconnect." : "Ejecting…"}</p>
        </div>
      </div>
    {:else if reader}
      <div class="device">
        <Icon name="device" size={16} />
        <div>
          <strong>{reader.Name}</strong>
          <p>{freeSpace(reader.FreeBytes)} free</p>
        </div>
        <button class="eject secondary" disabled={busy}
          onclick={() => perform("eject")}>
          <Icon name="eject" size={13} />Eject
        </button>
      </div>
    {/if}
    {#if pending === "remove"}
      <p role="status">Removing from Kobo…</p>
    {:else if showSending}
      <p class="sending" role="status">Sending to device…</p>
    {:else if reader && book && pending !== "eject"}
      {#if confirmID}
        <p>Remove “{book.Title}” from Kobo? The library copy will stay in Hylla.</p>
        <div class="actions">
          <button bind:this={cancelRemoval} class="secondary" onclick={() => confirmID = ""}>Cancel</button>
          <button class="remove" disabled={busy} onclick={() => perform("remove")}>Remove</button>
        </div>
      {:else if onDevice}
        <div class="actions">
          <span><Icon name="check" size={13} />On device</span>
          <button disabled={busy} onclick={() => book && confirmRemoval(book.ID)}>Remove…</button>
        </div>
      {:else}
        <button class="primary" class:waiting={pending === "send"} disabled={busy}
          onclick={() => perform("send")}>{sendToDeviceLabel}</button>
      {/if}
    {/if}
    {#if failure}
      <p class="error" role="alert">{failure}</p>
      <button onclick={() => failure = ""}>Dismiss</button>
    {/if}
    {#if scanError}<p class="error" role="alert">{scanError}</p>{/if}
  </section>
{/if}

<style>
  section {
    display: grid;
    gap: 8px;
    padding: 12px 16px;
    border-bottom: 1px solid var(--line);
    background: #edf2ed;
    font-size: 11px;
    overflow-wrap: anywhere;
    max-height: 45%;
    overflow: auto;
    flex-shrink: 0;
  }
  .device, .actions, span { display: flex; align-items: center; gap: 6px; }
  .device { gap: 7px; color: var(--accent); }
  .spinner {
    flex: none;
    width: 14px;
    height: 14px;
    margin: 1px;
    border: 2px solid #c3d5c9;
    border-top-color: currentColor;
    border-radius: 50%;
  }
  @media (prefers-reduced-motion: no-preference) {
    .spinner { animation: spin 800ms linear infinite; }
    @keyframes spin { to { transform: rotate(1turn); } }
  }
  .eject { margin-left: auto; gap: 4px; flex-shrink: 0; }
  .device p { color: #616c64; }
  .actions { justify-content: space-between; flex-wrap: wrap; }
  span { color: var(--accent); font-weight: 600; }
  button { min-height: 26px; padding: 4px 6px; }
  .waiting:disabled { opacity: 1; cursor: progress; }
  .sending { min-height: 26px; display: grid; place-items: center; color: var(--accent); }
  .remove { background: #a13b35; color: white; }
</style>
