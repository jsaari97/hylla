# Hylla

Hylla is a personal ebook manager for macOS 13 or later. It keeps your books,
covers, and metadata in one local folder. You can organize books with tags,
track your reading status, and send books to a Kobo reader over USB.

## Start a library

Create a library in an empty folder or open an existing Hylla library.
Drag EPUB or PDF files into the window, or select **Import books**.
Hylla copies the files into your library and leaves the originals unchanged.

Search by title, author, or file name. Use the sidebar to filter books by
tag, format, or reading status.

## Send books to a Kobo

1. Connect the reader by USB and select **Connect** on the reader.
2. Right-click a book in Hylla and select **Send to device**.
3. Wait for **On device** in **Book details**.
4. Select **Eject** and wait for **Safe to disconnect** before you unplug the cable.

Hylla uses [kepubify](https://github.com/pgaskin/kepubify) to convert EPUB
files to KEPUB during transfer. It copies PDFs without conversion.
**Remove from device** keeps the library copy.

## Development

Use Go 1.27, Node.js with npm, and Wails CLI 3.1.0.
Run these commands from the project root.

| Task | Command |
| --- | --- |
| Run with live reload | `wails3 dev` |
| Build | `wails3 build` |
| Check the frontend | `cd frontend && npm run check` |
| Run frontend tests | `cd frontend && node --test tests/*.mjs` |
| Run Go tests | `go test ./...` |

See the [project specification](docs/PROJECT_SPECS.md) for design details and planned features.
