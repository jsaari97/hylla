package library

import (
	"os"
	"testing"
)

func TestBookPath(t *testing.T) {
	l, id, source, copyPath, _ := deletionFixture(t)
	ctx := t.Context()
	if path, err := l.BookPath(ctx, id); err != nil || path != copyPath {
		t.Fatalf("got %q, %v, want %q", path, err, copyPath)
	}
	if _, err := l.BookPath(ctx, "../"+id); err == nil {
		t.Fatal("accepted invalid ID")
	}
	if err := os.Remove(copyPath); err != nil {
		t.Fatal(err)
	}
	if _, err := l.BookPath(ctx, id); err == nil {
		t.Fatal("accepted missing book")
	}
	if err := os.Symlink(source, copyPath); err != nil {
		t.Fatal(err)
	}
	if _, err := l.BookPath(ctx, id); err == nil {
		t.Fatal("accepted symlink")
	}
}
