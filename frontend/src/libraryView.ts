import { ReadingStatus, type Book } from "../bindings/github.com/jsaari97/hylla/internal/books/models";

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
