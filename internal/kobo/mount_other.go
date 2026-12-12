//go:build !darwin

package kobo

import (
	"context"
	"errors"
	"os"
)

func find(context.Context) (*device, error)  { return nil, nil }
func publish(*os.Root, string, string) error { return errors.New("USB transfer requires macOS") }

func ejectVolume(context.Context, string) error { return errors.New("USB eject requires macOS") }
