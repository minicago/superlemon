//go:build !windows

package main

import (
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// runProgramPlatform runs the program and watches its resource usage through
// /proc and wait4, which mirrors Lemon's watcher_unix.c.
func runProgramPlatform(request runRequest) runResult {
	result := runResult{Started: true}

	command := exec.Command(request.Executable, request.Arguments...)
	command.Dir = request.WorkingDirectory
	command.Env = request.Environment
	command.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}

	if request.InputFile != "" {
		file, err := os.Open(request.InputFile)
		if err != nil {
			result.Started = false
			result.Error = "Cannot open standard input file"
			return result
		}
		defer file.Close()
		command.Stdin = file
	}

	if request.OutputFile != "" {
		file, err := os.Create(request.OutputFile)
		if err != nil {
			result.Started = false
			result.Error = "Cannot create contestant's output file"
			return result
		}
		defer file.Close()
		command.Stdout = file
	}

	if request.ErrorFile != "" {
		file, err := os.Create(request.ErrorFile)
		if err != nil {
			result.Started = false
			result.Error = "Cannot create contestant's error file"
			return result
		}
		defer file.Close()
		command.Stderr = file
	}

	if err := command.Start(); err != nil {
		result.Started = false
		result.Error = "Cannot start program"
		return result
	}

	pid := command.Process.Pid
	deadline := time.Now().Add(time.Duration(request.TimeLimit+request.ExtraTime) * time.Millisecond)

	done := make(chan error, 1)
	go func() {
		done <- command.Wait()
	}()

	ticker := time.NewTicker(5 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case err := <-done:
			result.ExitCode = command.ProcessState.ExitCode()
			applyUnixUsage(&result, command)
			if err != nil {
				// A process killed by a signal reports a negative exit code.
				if status, ok := command.ProcessState.Sys().(syscall.WaitStatus); ok && status.Signaled() {
					result.ExitCode = 128 + int(status.Signal())
				}
			}
			return result
		case <-ticker.C:
			if request.MemoryLimit > 0 {
				used := peakMemoryKB(pid)
				if used > 0 && used > request.MemoryLimit*1024 {
					killProcessGroup(pid)
					<-done
					result.MemoryExceeded = true
					result.ExitCode = -1
					return result
				}
			}
			if time.Now().After(deadline) {
				killProcessGroup(pid)
				<-done
				result.TimedOut = true
				result.ExitCode = -1
				return result
			}
		}
	}
}

// applyUnixUsage copies the resource usage of the finished process into the
// result. Lemon reports the user time and the maximum resident set size.
func applyUnixUsage(result *runResult, command *exec.Cmd) {
	usage, ok := command.ProcessState.SysUsage().(*syscall.Rusage)
	if !ok {
		return
	}
	result.TimeUsed = int(usage.Utime.Sec)*1000 + int(usage.Utime.Usec)/1000
	result.MemoryUsed = int(usage.Maxrss)
}

// peakMemoryKB reads the peak resident set size of a process from /proc.
func peakMemoryKB(pid int) int {
	data, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/status")
	if err != nil {
		return 0
	}
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(line, "VmHWM:") {
			fields := strings.Fields(line)
			if len(fields) >= 2 {
				value, err := strconv.Atoi(fields[1])
				if err == nil {
					return value
				}
			}
		}
	}
	return 0
}

// killProcessGroup kills the program together with all of its children.
func killProcessGroup(pid int) {
	if pid <= 0 {
		return
	}
	_ = syscall.Kill(-pid, syscall.SIGKILL)
}
