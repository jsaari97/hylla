import { ReadingStatus, type Book } from "../bindings/github.com/jsaari97/hylla/internal/books/models";
import { matchesTags, type TagFilter } from "./tags";

export type BookView = "grid" | "list";

export const sendToDeviceLabel = "Send to device";

export const readingStatuses = [
  { value: ReadingStatus.StatusUnread, label: "Unread", icon: "unread", tone: "muted" },
  { value: ReadingStatus.StatusReading, label: "Reading", icon: "reading", tone: "amber" },
  { value: ReadingStatus.StatusRead, label: "Read", icon: "read", tone: "green" },
] as const;

export const statusViews = [
  { value: "all", label: "All books", icon: "books" },
  ...readingStatuses,
] as const;

export function authorNames(book: Book) {
  return (book.Authors ?? []).map((author) => author.Name).join(", ");
}

type LibraryFilters = {
  status: string;
  format: string;
  tags: TagFilter;
  search: string;
  deviceOnly: boolean;
  deviceIDs: ReadonlySet<string>;
};

export function filterBooks(books: Book[], filters: LibraryFilters) {
  const search = filters.search.toLocaleLowerCase();
  return books.filter((book) =>
    (!filters.deviceOnly || filters.deviceIDs.has(book.ID)) &&
    matchesTags(book.Tags, filters.tags) &&
    (filters.status === "all" || book.ReadingStatus === filters.status) &&
    (filters.format === "all" || book.Format === filters.format) &&
    `${book.Title} ${authorNames(book)} ${book.OriginalFilename}`.toLocaleLowerCase().includes(search),
  );
}

export function hasActiveFilter(filters: LibraryFilters) {
  return filters.deviceOnly || filters.tags.untagged || filters.tags.ids.length > 0 ||
    filters.search !== "" || filters.status !== "all" || filters.format !== "all";
}

export function sortBooks(books: Book[], order: string) {
  return [...books].sort((a, b) => {
    if (order === "title") return a.Title.localeCompare(b.Title) || a.ID.localeCompare(b.ID);
    if (order === "author") return authorNames(a).localeCompare(authorNames(b)) || a.Title.localeCompare(b.Title);
    return String(b.CreatedAt).localeCompare(String(a.CreatedAt)) || a.ID.localeCompare(b.ID);
  });
}
