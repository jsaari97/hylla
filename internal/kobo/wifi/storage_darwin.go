package wifi

import (
	"golang.org/x/sys/unix"
	"os"
)

func (o offer) publish(dir *os.Root, tmp string) error {
	f, err := dir.Open(".")
	if err != nil {
		return err
	}
	defer f.Close()
	fd := int(f.Fd())
	return unix.RenameatxNp(fd, tmp, fd, sampleName, unix.RENAME_EXCL)
}
