//go:build !linux && !darwin

package main

func menuSync(string, string, bool) string { return "Background sync requires Linux or macOS." }
