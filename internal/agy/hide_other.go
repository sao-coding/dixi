//go:build !windows

package agy

import "os/exec"

func hideWindow(*exec.Cmd) {}
