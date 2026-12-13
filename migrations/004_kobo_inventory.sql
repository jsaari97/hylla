ALTER TABLE kobo_requests ADD COLUMN size INTEGER;
ALTER TABLE kobo_requests ADD COLUMN digest TEXT;

CREATE TABLE kobo_scans (
    pairing_id TEXT PRIMARY KEY NOT NULL,
    scanned_at INTEGER NOT NULL
);

CREATE TABLE kobo_inventory (
    pairing_id TEXT NOT NULL,
    book_id TEXT NOT NULL,
    PRIMARY KEY (pairing_id, book_id)
);

CREATE TABLE kobo_transfers (
    pairing_id TEXT NOT NULL,
    book_id TEXT NOT NULL,
    request_id INTEGER NOT NULL UNIQUE,
    size INTEGER NOT NULL CHECK (size > 0),
    digest TEXT NOT NULL CHECK (length(digest) = 64),
    receipt TEXT NOT NULL UNIQUE CHECK (length(receipt) = 64),
    PRIMARY KEY (pairing_id, book_id)
);
