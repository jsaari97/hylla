package kobo

import "testing"

func TestFindReader(t *testing.T) {
	first, second := fixture(t), fixture(t)
	paths := []string{t.TempDir(), first.root.Name()}
	reader, err := findReader(t.Context(), paths)
	if err != nil || reader == nil {
		t.Fatal("reader not found", err)
	}
	defer reader.root.Close()
	if reader.status.FreeBytes == 0 || reader.status.Key != first.status.Key {
		t.Fatal(reader.status)
	}
	if _, err := findReader(t.Context(), append(paths, second.root.Name())); err == nil {
		t.Fatal("ambiguous device selection")
	}
}
