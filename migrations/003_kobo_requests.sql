-- Each library has its own database. Removing a book must not silently
-- discard an accepted request or issue a removal on the reader.
CREATE TABLE kobo_requests (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    pairing_id TEXT NOT NULL,
    book_id TEXT NOT NULL,
    action TEXT NOT NULL CHECK (action IN ('send', 'remove')),
    state TEXT NOT NULL DEFAULT 'pending' CHECK (state IN ('pending', 'accepted')),
    UNIQUE (pairing_id, book_id)
);
