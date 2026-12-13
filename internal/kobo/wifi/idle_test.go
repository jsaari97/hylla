package wifi

import (
	"context"
	"errors"
	"io"
	"os"
	"testing"
	"time"
)

func TestStalledDownload(t *testing.T) {
	dir, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	src, dst := io.Pipe()
	defer src.Close()
	defer dst.Close()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	context.AfterFunc(ctx, func() { dst.CloseWithError(context.Canceled) })
	o := offer{size: 42}
	err = o.write(ctx, dir, ".incomplete", idleReader{src, cancel, 20 * time.Millisecond})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
	if _, err := dir.Lstat(".incomplete"); !os.IsNotExist(err) {
		t.Fatal("temporary file remains")
	}
}
