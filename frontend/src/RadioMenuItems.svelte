<script lang="ts" generics="T extends string">
  import type { ComponentProps } from "svelte";
  import Icon from "./Icon.svelte";

  export let options: readonly {
    value: T;
    label: string;
    icon?: ComponentProps<typeof Icon>["name"];
  }[];
  export let value: T;
  export let onSelect: (value: T) => void;
  export let tabindex: number | undefined = undefined;
</script>

{#each options as option (option.value)}
  <button type="button" role="menuitemradio" aria-checked={option.value === value}
    {tabindex} onclick={() => onSelect(option.value)}>
    {#if option.icon}<Icon name={option.icon} size={15} />{/if}
    <span>{option.label}</span>
    {#if option.value === value}<Icon name="check" size={15} />{/if}
  </button>
{/each}

<style>
  span { flex: 1; text-align: left; }
</style>
