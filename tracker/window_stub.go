//go:build !windows && !linux

package tracker

import "errors"

func GetActiveWindowTitle() (string, error) {
	return "", errors.New("active window tracking is only supported on windows")
}

func GetIdleDuration() (uint32, error) {
	return 0, errors.New("idle duration tracking is only supported on windows")
}
