//go:build !linux && !darwin

package pane

import "os"

func foregroundProcessID(f *os.File) int {
	return 0
}

func processName(pid int) string {
	return ""
}

func processCwd(pid int) string {
	return ""
}
