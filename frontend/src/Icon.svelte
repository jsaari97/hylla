<script lang="ts">
  export let name: "eject" | "device" | "open" | "tag" | "edit" | "trash" | "file" | "calendar" | "check" | "chevron" | "books" | "search" | "plus" | "close" | "unread" | "reading" | "read" | "folder" | "grid" | "list";
  export let size = 16;
  const paths = {
    eject: "M3 15 12 4l9 11H3zM3 20h18",
    device: "M6 2h12a2 2 0 0 1 2 2v16a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2zM10 18h4",
    open: "M14 4h6v6m0-6L10 14m0-9H5a1 1 0 0 0-1 1v13a1 1 0 0 0 1 1h13a1 1 0 0 0 1-1v-5",
    tag: "M4 4h8l9 9-8 8-9-9zM8 8h.5v.5H8z",
    edit: "m15 5 4 4M4 20l4-1L21 6l-4-4L4 15z",
    trash: "M3 6h18M9 6V3h6v3M5 6l1 15h12l1-15M10 10v7m4-7v7",
    file: "M5 2h9l5 5v15H5zM14 2v6h5M9 12h6m-6 4h4",
    calendar: "M3 5h18v16H3zM7 3v4m10-4v4M3 10h18",
    check: "m5 12 4 4 10-10",
    chevron: "m6 9 6 6 6-6",
    books: "M4 3h4v17H4zM8 5h4v15H8M15 3l4-1 4 17-4 1z",
    search: "M21 21l-5-5M18 10a8 8 0 1 1-16 0 8 8 0 0 1 16 0",
    plus: "M12 5v14M5 12h14",
    close: "m6 6 12 12M6 18 18 6",
    unread: "M19 21l-7-4-7 4V3h14z",
    reading: "M12 5v16M3 3c4-1 6 0 9 2 3-2 5-3 9-2v16c-4-1-6 0-9 2-3-2-5-3-9-2z",
    read: "m7 12 3 3 7-7M22 12a10 10 0 1 1-10-10 10 10 0 0 1 10 10",
    folder: "M3 7V4h6l2 3h10v13H3z",
    grid: "M3 3h7v7H3zM14 3h7v7h-7zM3 14h7v7H3zM14 14h7v7h-7z",
    list: "M3 4h4v4H3zM11 6h10M3 10h4v4H3zM11 12h10M3 16h4v4H3zM11 18h10",
  };
</script>

<svg width={size} height={size} viewBox="0 0 24 24" fill="none" stroke="currentColor"
  stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
  <path d={paths[name]} />
</svg>
