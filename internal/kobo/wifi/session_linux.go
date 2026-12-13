package wifi

import (
	"errors"
	"os"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

func readState(mount string) (readerState, error) {
	var s readerState
	if mount != "/mnt/onboard" {
		return s, nil
	}
	// CLOCK_BOOTTIME includes suspend time. CLOCK_MONOTONIC excludes it.
	var mono, boot unix.Timespec
	if unix.ClockGettime(unix.CLOCK_MONOTONIC, &mono) != nil || unix.ClockGettime(unix.CLOCK_BOOTTIME, &boot) != nil {
		return s, ErrStorage
	}
	s.suspended = time.Duration(boot.Nano() - mono.Nano())
	mounts, err := os.ReadFile("/proc/self/mountinfo")
	if err != nil {
		return s, ErrStorage
	}
	s.mountID = onboardMount(mounts)
	for _, name := range []string{"battery", "bd71827_bat", "mc13892_bat"} {
		status, err := os.ReadFile("/sys/class/power_supply/" + name + "/status")
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return s, ErrStorage
		}
		s.power = strings.TrimSpace(string(status))
		return s, s.validate()
	}
	return s, ErrStorage
}
