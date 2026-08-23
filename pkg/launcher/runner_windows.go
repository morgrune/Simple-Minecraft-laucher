//go:build windows

package launcher

import (
	"os/exec"
	"syscall"
)

func configureLaunchCommand(cmd *exec.Cmd, debugMode bool) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: !debugMode}
}
