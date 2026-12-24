//go:build !windows

package app

func redirectOutput(string) error { return nil }
