import type { Book } from "../bindings/github.com/jsaari97/hylla/internal/books/models";

export type BookView = "grid" | "list";

export const statusViews = [
  { value: "all", label: "All books", icon: "books" },
  { value: "unread", label: "Unread", icon: "unread" },
  { value: "reading", label: "Reading", icon: "reading" },
  { value: "read", label: "Read", icon: "read" },
] as const;

export function authorNames(book: Book) {
  return (book.Authors ?? []).map((author) => author.Name).join(", ");
}
