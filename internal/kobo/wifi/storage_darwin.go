package wifi

import (
	"context"
	"os"

	"golang.org/x/sys/unix"
)

func (o offer) publish(_ context.Context, dir *os.Root, tmp string) error {
	f, err := dir.Open(".")
	if err != nil {
		return err
	}
	defer f.Close()
	fd := int(f.Fd())
	return unix.RenameatxNp(fd, tmp, fd, o.name(), unix.RENAME_EXCL)
}
