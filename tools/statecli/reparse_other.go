//go:build !windows

package main

func reparse(string) bool { return false }
