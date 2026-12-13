//go:build !linux

package wifi

func readState(string) (readerState, error) { return readerState{}, nil }
