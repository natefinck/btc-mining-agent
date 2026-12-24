package miner

import (
	"fmt"
	"os/exec"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

type childProcess struct {
	pid uint32
	job windows.Handle
}

func configureProcess(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NEW_PROCESS_GROUP}
}

func trackProcess(cmd *exec.Cmd) (childProcess, error) {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return childProcess{}, fmt.Errorf("create miner job: %w", err)
	}
	limits := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{}
	limits.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	_, err = windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits)))
	if err == nil {
		var handle windows.Handle
		handle, err = windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(cmd.Process.Pid))
		if err == nil {
			err = windows.AssignProcessToJobObject(job, handle)
			windows.CloseHandle(handle)
		}
	}
	if err != nil {
		windows.CloseHandle(job)
		return childProcess{}, fmt.Errorf("track miner in Windows job: %w", err)
	}
	return childProcess{uint32(cmd.Process.Pid), job}, nil
}

func (p childProcess) close() { _ = windows.CloseHandle(p.job) }

func (p childProcess) kill() { _ = windows.TerminateJobObject(p.job, 1) }

func (p childProcess) stop(wait <-chan error) {
	// A console process can receive CTRL_BREAK; background services fall back to the job.
	if windows.GenerateConsoleCtrlEvent(windows.CTRL_BREAK_EVENT, p.pid) == nil {
		timer := time.NewTimer(4 * time.Second)
		defer timer.Stop()
		select {
		case <-wait:
			return
		case <-timer.C:
		}
	}
	p.kill()
	<-wait
}
