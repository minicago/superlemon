//go:build windows

package main

import (
	"fmt"
	"os"
	"syscall"
	"time"
	"unsafe"
)

// debugEnabled turns on the diagnostic output of the runner.
var debugEnabled = os.Getenv("LEMON_JUDGE_DEBUG") != ""

var (
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	psapi    = syscall.NewLazyDLL("psapi.dll")

	procCreateJobObjectW         = kernel32.NewProc("CreateJobObjectW")
	procSetInformationJobObject  = kernel32.NewProc("SetInformationJobObject")
	procAssignProcessToJobObject = kernel32.NewProc("AssignProcessToJobObject")
	procTerminateJobObject       = kernel32.NewProc("TerminateJobObject")
	procTerminateProcess         = kernel32.NewProc("TerminateProcess")
	procCloseHandle              = kernel32.NewProc("CloseHandle")
	procWaitForSingleObject      = kernel32.NewProc("WaitForSingleObject")
	procGetExitCodeProcess       = kernel32.NewProc("GetExitCodeProcess")
	procGetProcessTimes          = kernel32.NewProc("GetProcessTimes")
	procGetProcessMemoryInfo     = psapi.NewProc("GetProcessMemoryInfo")
)

const (
	genericRead  = 0x80000000
	genericWrite = 0x40000000

	fileShareRead   = 0x00000001
	fileShareWrite  = 0x00000002
	fileShareDelete = 0x00000004

	openAlways   = 4
	createAlways = 2

	fileAttributeNormal = 0x00000080

	// invalidHandle is the value of an unusable Windows handle.
	invalidHandle = ^syscall.Handle(0)

	waitObject0 = 0
	waitTimeout = 0x00000102

	jobObjectLimitKillOnJobClose           = 0x00002000
	jobObjectExtendedLimitInformationClass = 9
)

type fileTime struct {
	lowDateTime  uint32
	highDateTime uint32
}

type processMemoryCounters struct {
	cb                         uint32
	pageFaultCount             uint32
	peakWorkingSetSize         uintptr
	workingSetSize             uintptr
	quotaPeakPagedPoolUsage    uintptr
	quotaPagedPoolUsage        uintptr
	quotaPeakNonPagedPoolUsage uintptr
	quotaNonPagedPoolUsage     uintptr
	pagefileUsage              uintptr
	peakPagefileUsage          uintptr
}

type processMemoryCountersEx struct {
	processMemoryCounters
	privateUsage uintptr
}

type jobObjectBasicLimitInformation struct {
	perProcessUserTimeLimit int64
	perJobUserTimeLimit     int64
	limitFlags              uint32
	minimumWorkingSetSize   uintptr
	maximumWorkingSetSize   uintptr
	activeProcessLimit      uint32
	affinity                uintptr
	priorityClass           uint32
	schedulingClass         uint32
}

type ioCounters struct {
	readOperationCount  uint64
	writeOperationCount uint64
	otherOperationCount uint64
	readTransferCount   uint64
	writeTransferCount  uint64
	otherTransferCount  uint64
}

type jobObjectExtendedLimitInformation struct {
	basicLimitInformation jobObjectBasicLimitInformation
	ioInfo                ioCounters
	processMemoryLimit    uintptr
	jobMemoryLimit        uintptr
	peakProcessMemoryUsed uintptr
	peakJobMemoryUsed     uintptr
}

// runProgramPlatform starts the program and watches it the way Lemon's
// JudgingThread does on Windows: the process is polled every ten
// milliseconds, the peak memory is read with GetProcessMemoryInfo and the
// process is killed when it exceeds the time or memory limit.
func runProgramPlatform(request runRequest) runResult {
	result := runResult{Started: true}

	stdinHandle, stdoutHandle, stderrHandle := invalidHandle, invalidHandle, invalidHandle

	var owned []syscall.Handle
	closeOwned := func() {
		for _, handle := range owned {
			procCloseHandle.Call(uintptr(handle))
		}
	}

	if request.InputFile != "" {
		handle, err := openInheritable(request.InputFile, genericRead, openAlways)
		if err != nil {
			result.Started = false
			result.Error = "Cannot open standard input file"
			return result
		}
		owned = append(owned, handle)
		stdinHandle = handle
	}

	if request.OutputFile != "" {
		handle, err := openInheritable(request.OutputFile, genericWrite, createAlways)
		if err != nil {
			closeOwned()
			result.Started = false
			result.Error = "Cannot create contestant's output file"
			return result
		}
		owned = append(owned, handle)
		stdoutHandle = handle
	}

	if request.ErrorFile != "" {
		handle, err := openInheritable(request.ErrorFile, genericWrite, createAlways)
		if err != nil {
			closeOwned()
			result.Started = false
			result.Error = "Cannot create contestant's error file"
			return result
		}
		owned = append(owned, handle)
		stderrHandle = handle
	}

	argv := append([]string{request.Executable}, request.Arguments...)
	attributes := &syscall.ProcAttr{
		Files: []uintptr{uintptr(stdinHandle), uintptr(stdoutHandle), uintptr(stderrHandle)},
		Dir:   request.WorkingDirectory,
		Env:   request.Environment,
	}

	pid, rawHandle, err := syscall.StartProcess(request.Executable, argv, attributes)
	if err != nil {
		closeOwned()
		result.Started = false
		result.Error = "Cannot start program"
		return result
	}
	handle := syscall.Handle(rawHandle)
	owned = append(owned, handle)

	// A job object lets us terminate the program together with every child it
	// spawned, which is what a judge needs to keep the machine clean.
	job := createKillOnCloseJob()
	if job != 0 {
		defer procCloseHandle.Call(uintptr(job))
		procAssignProcessToJobObject.Call(uintptr(job), uintptr(handle))
	}

	deadline := time.Now().Add(time.Duration(request.TimeLimit+request.ExtraTime) * time.Millisecond)
	start := time.Now()

	for {
		status, _, _ := procWaitForSingleObject.Call(uintptr(handle), 0)
		if status == waitObject0 {
			break
		}

		if request.MemoryLimit > 0 {
			used, ok := peakMemoryBytes(handle)
			if debugEnabled {
				fmt.Fprintf(os.Stderr, "[debug] memory=%d ok=%v limit=%d\n", used, ok, request.MemoryLimit*1024*1024)
			}
			if ok && used > uintptr(request.MemoryLimit)*1024*1024 {
				terminate(job, handle)
				result.MemoryExceeded = true
				result.ExitCode = -1
				result.WallTime = int(time.Since(start).Milliseconds())
				closeOwned()
				return result
			}
		}

		if time.Now().After(deadline) {
			terminate(job, handle)
			result.TimedOut = true
			result.ExitCode = -1
			result.WallTime = int(time.Since(start).Milliseconds())
			closeOwned()
			return result
		}

		time.Sleep(10 * time.Millisecond)
	}

	result.WallTime = int(time.Since(start).Milliseconds())
	result.TimeUsed = userTimeMilliseconds(handle)
	result.MemoryUsed = peakWorkingSetKB(handle)

	var exitCode uint32
	procGetExitCodeProcess.Call(uintptr(handle), uintptr(unsafe.Pointer(&exitCode)))
	result.ExitCode = int(exitCode)

	closeOwned()
	_ = pid
	return result
}

// openInheritable opens a file with a handle that the child process can
// inherit, which is required to redirect the standard streams.
func openInheritable(path string, access uint32, creation uint32) (syscall.Handle, error) {
	name, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return 0, err
	}
	attributes := &syscall.SecurityAttributes{
		Length:        uint32(unsafe.Sizeof(syscall.SecurityAttributes{})),
		InheritHandle: 1,
	}
	return syscall.CreateFile(
		name,
		access,
		fileShareRead|fileShareWrite|fileShareDelete,
		attributes,
		creation,
		fileAttributeNormal,
		0,
	)
}

// createKillOnCloseJob creates a job object that terminates every process
// inside it when the job handle is closed.
func createKillOnCloseJob() syscall.Handle {
	rawJob, _, err := procCreateJobObjectW.Call(0, 0)
	if err != nil || rawJob == 0 {
		return 0
	}
	job := syscall.Handle(rawJob)
	information := jobObjectExtendedLimitInformation{}
	information.basicLimitInformation.limitFlags = jobObjectLimitKillOnJobClose
	ok, _, _ := procSetInformationJobObject.Call(
		uintptr(job),
		jobObjectExtendedLimitInformationClass,
		uintptr(unsafe.Pointer(&information)),
		unsafe.Sizeof(information),
	)
	if ok == 0 {
		procCloseHandle.Call(uintptr(job))
		return 0
	}
	return syscall.Handle(job)
}

// terminate kills the program and all of its children.
func terminate(job syscall.Handle, handle syscall.Handle) {
	if job != 0 {
		procTerminateJobObject.Call(uintptr(job), 1)
		return
	}
	procTerminateProcess.Call(uintptr(handle), 1)
}

// peakMemoryBytes returns the larger of the private usage and the peak
// working set of a process, both in bytes. Lemon compares exactly this value
// against the memory limit.
func peakMemoryBytes(handle syscall.Handle) (uintptr, bool) {
	counters := processMemoryCountersEx{}
	counters.cb = uint32(unsafe.Sizeof(counters))
	ok, _, _ := procGetProcessMemoryInfo.Call(
		uintptr(handle),
		uintptr(unsafe.Pointer(&counters)),
		uintptr(unsafe.Sizeof(counters)),
	)
	if ok == 0 {
		return 0, false
	}
	used := counters.privateUsage
	if counters.peakWorkingSetSize > used {
		used = counters.peakWorkingSetSize
	}
	return used, true
}

// peakWorkingSetKB returns the peak working set size of a process in
// kilobytes, which is the value Lemon reports as the memory used.
func peakWorkingSetKB(handle syscall.Handle) int {
	counters := processMemoryCountersEx{}
	counters.cb = uint32(unsafe.Sizeof(counters))
	ok, _, _ := procGetProcessMemoryInfo.Call(
		uintptr(handle),
		uintptr(unsafe.Pointer(&counters)),
		uintptr(unsafe.Sizeof(counters)),
	)
	if ok == 0 {
		return 0
	}
	return int(counters.peakWorkingSetSize / 1024)
}

// userTimeMilliseconds returns the user mode CPU time of a process.
func userTimeMilliseconds(handle syscall.Handle) int {
	var creation, exit, kernel, user fileTime
	ok, _, _ := procGetProcessTimes.Call(
		uintptr(handle),
		uintptr(unsafe.Pointer(&creation)),
		uintptr(unsafe.Pointer(&exit)),
		uintptr(unsafe.Pointer(&kernel)),
		uintptr(unsafe.Pointer(&user)),
	)
	if ok == 0 {
		return 0
	}
	ticks := uint64(user.highDateTime)<<32 | uint64(user.lowDateTime)
	return int(ticks / 10000)
}

var _ = os.Getpid
