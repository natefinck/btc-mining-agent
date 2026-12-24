//go:build darwin || linux

package miner

import (
	"os/exec"
	"syscall"
	"time"
)

type childProcess struct{ pid int }

func configureProcess(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

func trackProcess(cmd *exec.Cmd) (childProcess, error) {
	return childProcess{pid: cmd.Process.Pid}, nil
}

func (p childProcess) close() { p.kill() }

func (p childProcess) kill() { _ = syscall.Kill(-p.pid, syscall.SIGKILL) }

func (p childProcess) stop(wait <-chan error) {
	_ = syscall.Kill(-p.pid, syscall.SIGTERM)
	timer := time.NewTimer(4 * time.Second)
	defer timer.Stop()
	select {
	case <-wait:
	case <-timer.C:
		p.close()
		<-wait
	}
}
