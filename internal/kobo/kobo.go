// Package kobo transfers managed books without opening the reader database.
package kobo

import (
	"context"
	"errors"
	"os"
)

type Status struct {
	Name      string
	Key       string
	FreeBytes uint64
	Files     []string
}

// A device is opened again for each operation so it does not prevent eject.
type device struct {
	root   *os.Root
	status Status
}

func Inspect(ctx context.Context) (Status, error) {
	d, err := find(ctx)
	if err != nil || d == nil {
		return Status{}, err
	}
	defer d.root.Close()
	return d.inspect(ctx)
}

// Transfer accepts only the managed path resolved by the library service.
func Transfer(ctx context.Context, key, path string, remove bool) error {
	d, err := find(ctx)
	if err != nil {
		return err
	}
	if d == nil {
		return errors.New("Kobo disconnected")
	}
	defer d.root.Close()
	return d.transfer(ctx, key, path, remove)
}

// Eject resolves the current mount from the reader key, never a UI path.
func Eject(ctx context.Context, key string) error {
	d, err := find(ctx)
	if err != nil {
		return err
	}
	if d == nil {
		return errors.New("Kobo disconnected")
	}
	return d.eject(ctx, key, ejectVolume)
}

func (d *device) eject(ctx context.Context, key string, run func(context.Context, string) error) error {
	path := d.root.Name()
	// Release the mount before asking the OS to eject it.
	if err := d.root.Close(); err != nil {
		return err
	}
	if err := d.checkKey(key); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return run(ctx, path)
}
