import assert from "node:assert/strict";
import test from "node:test";
import { fileURLToPath } from "node:url";
import { createServer } from "vite";
import { clearTags } from "../src/tags.ts";

const vite = await createServer({
  root: fileURLToPath(new URL("../", import.meta.url)),
  server: { middlewareMode: true, hmr: false, watch: null },
});
const { filterBooks, hasActiveFilter, sortBooks } = await vite
  .ssrLoadModule("/src/libraryView.ts")
  .finally(() => vite.close());

const tag = { ID: "tech", Name: "Tech" };
const books = [
  { ID: "1", Title: "Databases", Format: "epub", ReadingStatus: "reading", Tags: [tag], Authors: [{ Name: "Lee" }], OriginalFilename: "sql.epub", CreatedAt: "2026-01-01" },
  { ID: "2", Title: "Algorithms", Format: "pdf", ReadingStatus: "read", Tags: [tag], Authors: [{ Name: "Kim" }], OriginalFilename: "algorithms.pdf", CreatedAt: "2026-01-02" },
  { ID: "3", Title: "Poetry", Format: "epub", ReadingStatus: "unread", Tags: null, Authors: null, OriginalFilename: "poetry.epub", CreatedAt: "2026-01-03" },
];
const defaults = { status: "all", format: "all", tags: clearTags(), search: "", deviceOnly: false, deviceIDs: new Set(["3"]) };

for (const [name, options, ids] of [
  ["no filters", {}, ["1", "2", "3"]],
  ["status only", { status: "reading" }, ["1"]],
  ["tag only", { tags: { ...clearTags(), ids: [tag.ID] } }, ["1", "2"]],
  ["untagged", { tags: { ...clearTags(), untagged: true } }, ["3"]],
  ["search by author", { search: "LEE" }, ["1"]],
  ["search by filename", { search: "sql.epub" }, ["1"]],
  ["format only", { format: "pdf" }, ["2"]],
  ["device only", { deviceOnly: true }, ["3"]],
  ["combined filters", { status: "reading", tags: { ...clearTags(), ids: [tag.ID] }, search: "sql" }, ["1"]],
  ["no matches", { status: "read", format: "epub" }, []],
]) {
  test(name, () => {
    const filters = { ...defaults, ...options };
    assert.deepEqual(filterBooks(books, filters).map(book => book.ID), ids);
    assert.equal(hasActiveFilter(filters), Object.keys(options).length > 0);
  });
}

test("sort by title, author, or newest without changing the catalog order", () => {
  assert.deepEqual(sortBooks(books, "title").map(book => book.ID), ["2", "1", "3"]);
  assert.deepEqual(sortBooks(books, "author").map(book => book.ID), ["3", "2", "1"]);
  assert.deepEqual(sortBooks(books, "recent").map(book => book.ID), ["3", "2", "1"]);
  assert.deepEqual(books.map(book => book.ID), ["1", "2", "3"]);
});
