//go:build linux

package tracker

import (
	"errors"
	"os/exec"
	"strconv"
	"strings"
)

func GetActiveWindowTitle() (string, error) {
	if _, err := exec.LookPath("xdotool"); err != nil {
		return "", errors.New("xdotool is required for active window tracking on linux")
	}

	out, err := exec.Command("xdotool", "getactivewindow", "getwindowname").Output()
	if err != nil {
		return "", err
	}

	return strings.TrimSpace(string(out)), nil
}

func GetIdleDuration() (uint32, error) {
	if _, err := exec.LookPath("xprintidle"); err != nil {
		return 0, errors.New("xprintidle is required for idle tracking on linux")
	}

	out, err := exec.Command("xprintidle").Output()
	if err != nil {
		return 0, err
	}

	ms, err := strconv.ParseUint(strings.TrimSpace(string(out)), 10, 32)
	if err != nil {
		return 0, err
	}

	return uint32(ms / 1000), nil
}
