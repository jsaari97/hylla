package storage

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"
	"uuid"

	"github.com/jsaari97/hylla/internal/books"
)

func ListTags(ctx context.Context, db *sql.DB) ([]books.Tag, error) {
	return listTags(ctx, db, "")
}

func listTags(ctx context.Context, db *sql.DB, bookID string) ([]books.Tag, error) {
	query := "SELECT id,name FROM tags"
	var args []any
	if bookID != "" {
		query += " JOIN book_tags ON tag_id=tags.id WHERE book_id=?"
		args = append(args, bookID)
	}
	rows, err := db.QueryContext(ctx, query+" ORDER BY name", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var tags []books.Tag
	for rows.Next() {
		var tag books.Tag
		if err := rows.Scan(&tag.ID, &tag.Name); err != nil {
			return nil, err
		}
		tags = append(tags, tag)
	}
	return tags, rows.Err()
}

// An optional book ID assigns a new tag in the same transaction.
func CreateTag(ctx context.Context, db *sql.DB, name, bookID string) error {
	return saveTag(ctx, db, "", name, bookID)
}

func RenameTag(ctx context.Context, db *sql.DB, id, name string) error {
	if id == "" {
		return fmt.Errorf("missing tag ID")
	}
	return saveTag(ctx, db, id, name, "")
}

func saveTag(ctx context.Context, db *sql.DB, id, name, bookID string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return fmt.Errorf("enter a tag name")
	}
	tags, err := ListTags(ctx, db)
	if err != nil {
		return err
	}
	for _, tag := range tags {
		if tag.ID != id && strings.EqualFold(tag.Name, name) {
			return fmt.Errorf("a tag named %q already exists", tag.Name)
		}
	}
	if id != "" {
		return checkTagResult(db.ExecContext(ctx, "UPDATE tags SET name=? WHERE id=?", name, id))
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	id = uuid.New().String()
	if _, err = tx.ExecContext(ctx, "INSERT INTO tags(id,name,created_at) VALUES(?,?,?)", id, name, time.Now().UTC().Format(time.RFC3339Nano)); err != nil {
		return err
	}
	if bookID != "" {
		if _, err = tx.ExecContext(ctx, "INSERT INTO book_tags(book_id,tag_id) VALUES(?,?)", bookID, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func DeleteTag(ctx context.Context, db *sql.DB, id string) error {
	return checkTagResult(db.ExecContext(ctx, "DELETE FROM tags WHERE id=?", id))
}

func checkTagResult(result sql.Result, err error) error {
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err == nil && n == 0 {
		return fmt.Errorf("tag not found: %w", sql.ErrNoRows)
	}
	return err
}

func SetBookTag(ctx context.Context, db *sql.DB, bookID, tagID string, assigned bool) error {
	query := "DELETE FROM book_tags WHERE book_id=? AND tag_id=?"
	if assigned {
		query = "INSERT INTO book_tags(book_id,tag_id) VALUES(?,?) ON CONFLICT DO NOTHING"
	}
	_, err := db.ExecContext(ctx, query, bookID, tagID)
	return err
}
