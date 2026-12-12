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
	err = unix.Renameat2(fd, tmp, fd, sampleName, unix.RENAME_NOREPLACE)
	switch err {
	case unix.EINVAL, unix.ENOSYS, unix.EOPNOTSUPP:
		// Older FAT drivers lack exclusive rename. Copy only the verified file.
		src, err := dir.Open(tmp)
		if err != nil {
			return err
		}
		defer src.Close()
		return o.write(dir, sampleName, src)
	default:
		return err
	}
}
