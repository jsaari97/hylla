# Hylla

Hylla is a desktop application for a personal book library. It keeps books,
covers, and metadata in one local directory. The Mac version requires macOS 13 or later.

## Current features

- Create or open a library.
- Open the previous library automatically after a restart.
- Import EPUB and PDF books through a file dialog or file drop.
- Read embedded titles and authors, generate covers, and detect duplicate files.
- Show the PDF page count in Book details when available.
- Search by title, author, or file name, and view book details.
- Change reading status to Unread, Reading, or Read.
- Delete a book and its cover from the library after confirmation.
- Edit titles and author names in the book detail view.
- Filter by format or reading status, and sort by title, author, or date added.
- Right-click a book in either view to open the library copy, show it in
  Finder, change its reading status, edit tags or metadata, or delete it.
- Search, create, assign, and remove tags in the book menu or Book details.
  Changes take effect immediately. Use the sidebar to rename or delete tags.
- Select multiple tags with Match all or Match any, or select Untagged.
- Switch between a cover grid and a list with small cover thumbnails.

Imports keep the source files unchanged. Missing metadata or covers do not stop
an import. Hylla checks for interrupted imports and deletions when the library opens.

Hylla is in early development.
If the previous library is unavailable,
select its new location or create another library.

## Development

Hylla uses Go 1.27, Wails 3.1.0, Svelte 5, and TypeScript 6.
Use the same version of the Wails CLI as the Wails module in `go.mod`.

| Task | Command |
| --- | --- |
| Run with live reload | `wails3 dev` |
| Build | `wails3 build` |
| Check the frontend | `cd frontend && npm run check` |
| Run frontend tests | `cd frontend && node --test tests/*.mjs` |
| Run Go tests | `go test ./...` |

See the [project specification](docs/PROJECT_SPECS.md) for design and planned features.
