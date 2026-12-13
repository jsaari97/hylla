CREATE TABLE kobo_results (
    request_id INTEGER PRIMARY KEY,
    pairing_id TEXT NOT NULL,
    book_id TEXT NOT NULL,
    action TEXT NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('verified','present','removed','absent','failed')),
    completed_at INTEGER NOT NULL
);
