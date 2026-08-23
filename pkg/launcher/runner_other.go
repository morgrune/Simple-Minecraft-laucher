//go:build !windows

package launcher

import "os/exec"

func configureLaunchCommand(_ *exec.Cmd, _ bool) {}
