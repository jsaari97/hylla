<script lang="ts">
  import type { ReadingStatus } from "../bindings/github.com/jsaari97/hylla/internal/books/models";
  import { readingStatuses } from "./libraryView";
  import Dropdown from "./Dropdown.svelte";

  export let value: ReadingStatus;
  export let title: string;
  export let disabled = false;
  export let onChange: (status: ReadingStatus) => Promise<void>;
</script>

<Dropdown label={`Reading status for ${title}`} options={readingStatuses} {value} {disabled} {onChange} />
