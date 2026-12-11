<script lang="ts" generics="T extends string">
  import type { ComponentProps } from "svelte";
  import Icon from "./Icon.svelte";

  type Option = {
    value: T;
    label: string;
    icon?: ComponentProps<typeof Icon>["name"];
    tone?: "muted" | "amber" | "green";
  };

  export let label: string;
  export let options: readonly Option[];
  export let value: T;
  export let disabled = false;
  export let onChange: (value: T) => void;

  let trigger: HTMLButtonElement;
  let open = false;
  $: current = options.find((option) => option.value === value) ?? options[0];
  $: if (disabled) open = false;

  function close() {
    open = false;
    trigger.focus({ preventScroll: true });
  }

  function choose(option: T) {
    close();
    if (option !== value && !disabled) void onChange(option);
  }

  function openWithKeyboard(event: KeyboardEvent) {
    if (event.key === "ArrowDown" || event.key === "ArrowUp") {
      event.preventDefault();
      open = true;
    }
  }

  // The shelf and the details panel scroll independently.
  function showMenu(menu: HTMLElement) {
    const rect = trigger.getBoundingClientRect();
    const below = rect.bottom + 5;
    const top = below + menu.offsetHeight <= window.innerHeight - 8
      ? below : rect.top - menu.offsetHeight - 5;
    menu.style.top = Math.max(8, top) + "px";
    menu.style.left = Math.max(8, rect.right - menu.offsetWidth) + "px";

    const items = Array.from(menu.querySelectorAll("button"));
    items[options.indexOf(current)].focus({ preventScroll: true });

    function dismiss(event: Event) {
      if (!event.composedPath().includes(menu) && !event.composedPath().includes(trigger)) open = false;
    }
    function navigate(event: KeyboardEvent) {
      const index = items.indexOf(document.activeElement as HTMLButtonElement);
      switch (event.key) {
        case "Escape": close(); break;
        case "ArrowDown": items[(index + 1) % items.length].focus(); break;
        case "ArrowUp": items[(index + items.length - 1) % items.length].focus(); break;
        case "Home": items[0].focus(); break;
        case "End": items[items.length - 1].focus(); break;
        case "Tab": close(); return;
        default: return;
      }
      event.preventDefault();
    }

    menu.addEventListener("keydown", navigate);
    window.addEventListener("pointerdown", dismiss, true);
    window.addEventListener("focusin", dismiss);
    window.addEventListener("scroll", dismiss, true);
    window.addEventListener("resize", dismiss);
    return {
      destroy() {
        menu.removeEventListener("keydown", navigate);
        window.removeEventListener("pointerdown", dismiss, true);
        window.removeEventListener("focusin", dismiss);
        window.removeEventListener("scroll", dismiss, true);
        window.removeEventListener("resize", dismiss);
      },
    };
  }
</script>

<button type="button" class="trigger {current.tone ?? 'neutral'}" bind:this={trigger} {disabled}
  aria-label={`${label}: ${current.label}`} aria-haspopup="menu" aria-expanded={open}
  onclick={() => open = !open} onkeydown={openWithKeyboard}>
  {#if current.icon}<Icon name={current.icon} size={13} />{/if}
  <span>{current.label}</span>
  <Icon name="chevron" size={11} />
</button>

{#if open}
  <div class="menu" role="menu" aria-label={label} use:showMenu>
    {#each options as option (option.value)}
      <button type="button" role="menuitemradio" aria-checked={option.value === value}
        tabindex="-1" onclick={() => choose(option.value)}>
        {#if option.icon}<Icon name={option.icon} size={15} />{/if}
        <span>{option.label}</span>
        {#if option.value === value}<Icon name="check" size={15} />{/if}
      </button>
    {/each}
  </div>
{/if}

<style>
  .trigger {
    width: 100%;
    min-height: 25px;
    padding: 3px 5px;
    gap: 3px;
    border-radius: 6px;
    font-size: 11px;
    font-weight: 500;
  }
  .neutral { color: #4e5a51; gap: 6px; }
  .muted { background: #edf0ed; color: #536158; }
  .amber { background: #f9edd4; color: #80530f; }
  .green { background: #dceee2; color: #245c3b; }
  .trigger:is(:hover, [aria-expanded="true"]):enabled {
    background-image: linear-gradient(#17291c0d, #17291c0d);
  }
  span { flex: 1; text-align: left; }
  .menu {
    position: fixed;
    display: flex;
    flex-direction: column;
    z-index: 10;
    width: 146px;
    padding: 4px;
    border: 1px solid var(--line);
    border-radius: 10px;
    background: var(--surface);
    box-shadow: 0 4px 18px #17291c24, 0 1px 3px #17291c12;
    color: #292d2b;
    font-size: 12px;
  }
  .menu button { width: 100%; padding: 7px 9px; gap: 8px; }
  .menu button[aria-checked="true"] { color: var(--accent); font-weight: 600; }
  .menu button:hover, .menu button:focus-visible { background: var(--selection); outline-offset: -2px; }
</style>
