//go:build !windows

package claudecli

import "os/exec"

func hideWindow(*exec.Cmd) {}
