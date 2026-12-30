package main

import (
	"runtime"
)

const isWindows = runtime.GOOS == "windows"

// runRequest describes one execution of a contestant program.
type runRequest struct {
	// Executable is the absolute path of the program to run.
	Executable string
	// Arguments are the command line arguments.
	Arguments []string
	// WorkingDirectory is the directory the program runs in.
	WorkingDirectory string
	// InputFile is fed to the program's standard input. An empty value means
	// the program inherits the standard input of the judge.
	InputFile string
	// OutputFile receives the program's standard output. An empty value means
	// the program inherits the standard output of the judge.
	OutputFile string
	// ErrorFile receives the program's standard error.
	ErrorFile string
	// TimeLimit is the limit in milliseconds.
	TimeLimit int
	// ExtraTime is the grace period in milliseconds that Lemon grants before
	// a program is killed.
	ExtraTime int
	// MemoryLimit is the limit in megabytes. A negative value disables it.
	MemoryLimit int
	// Environment holds KEY=VALUE entries.
	Environment []string
}

// runResult reports what happened during one execution.
type runResult struct {
	// Started is false when the program could not be started at all.
	Started bool
	// ExitCode is the exit code of the program.
	ExitCode int
	// TimeUsed is the CPU time in milliseconds, like Lemon's timeUsed.
	TimeUsed int
	// MemoryUsed is the peak memory usage in kilobytes, like Lemon's
	// memoryUsed.
	MemoryUsed int
	// WallTime is the wall clock time in milliseconds.
	WallTime int
	// TimedOut is true when the program was killed because it ran too long.
	TimedOut bool
	// MemoryExceeded is true when the program was killed because it used too
	// much memory.
	MemoryExceeded bool
	// Error describes why the program could not be started.
	Error string
}

// runProgram executes the program described by request and enforces the
// time and memory limits the way Lemon's JudgingThread does.
func runProgram(request runRequest) runResult {
	return runProgramPlatform(request)
}

// extraTimeFor mirrors Lemon's
// int extraTime = qCeil(qMax(2000, timeLimit * 2) * extraTimeRatio);
func extraTimeFor(timeLimit int, extraTimeRatio float64) int {
	base := 2000
	if timeLimit*2 > base {
		base = timeLimit * 2
	}
	return int(float64(base)*extraTimeRatio + 0.999999)
}
