package main

// CompileState and ResultState keep the exact values of Lemon's
// globaltype.h so that results produced here are interchangeable with the
// ones the Lemon GUI shows.

// CompileState mirrors Lemon's enum CompileState.
type CompileState int

const (
	CompileSuccessfully CompileState = iota
	NoValidSourceFile
	CompileError
	CompileTimeLimitExceeded
	InvalidCompiler
	NoValidGraderFile
)

var compileStateNames = map[CompileState]string{
	CompileSuccessfully:      "CompileSuccessfully",
	NoValidSourceFile:        "NoValidSourceFile",
	CompileError:             "CompileError",
	CompileTimeLimitExceeded: "CompileTimeLimitExceeded",
	InvalidCompiler:          "InvalidCompiler",
	NoValidGraderFile:        "NoValidGraderFile",
}

func (s CompileState) String() string {
	if name, ok := compileStateNames[s]; ok {
		return name
	}
	return "Unknown"
}

// ResultState mirrors Lemon's enum ResultState.
type ResultState int

const (
	CorrectAnswer ResultState = iota
	WrongAnswer
	PartlyCorrect
	TimeLimitExceeded
	MemoryLimitExceeded
	CannotStartProgram
	FileError
	RunTimeError
	InvalidSpecialJudge
	SpecialJudgeTimeLimitExceeded
	SpecialJudgeRunTimeError
	Skipped
	InteractorError
	PresentationError
	OutputLimitExceeded
)

var resultStateNames = map[ResultState]string{
	CorrectAnswer:                "CorrectAnswer",
	WrongAnswer:                  "WrongAnswer",
	PartlyCorrect:                "PartlyCorrect",
	TimeLimitExceeded:            "TimeLimitExceeded",
	MemoryLimitExceeded:          "MemoryLimitExceeded",
	CannotStartProgram:           "CannotStartProgram",
	FileError:                    "FileError",
	RunTimeError:                 "RunTimeError",
	InvalidSpecialJudge:          "InvalidSpecialJudge",
	SpecialJudgeTimeLimitExceeded: "SpecialJudgeTimeLimitExceeded",
	SpecialJudgeRunTimeError:     "SpecialJudgeRunTimeError",
	Skipped:                      "Skipped",
	InteractorError:              "InteractorError",
	PresentationError:            "PresentationError",
	OutputLimitExceeded:          "OutputLimitExceeded",
}

func (s ResultState) String() string {
	if name, ok := resultStateNames[s]; ok {
		return name
	}
	return "Unknown"
}

// Task types and comparison modes, matching Lemon's Task class.
const (
	taskTypeTraditional = "traditional"
	taskTypeAnswersOnly = "answers-only"
)

const (
	comparisonLineByLine   = "line-by-line"
	comparisonIgnoreSpaces = "ignore-spaces"
	comparisonExternalTool = "external-tool"
	comparisonRealNumber   = "real-number"
	comparisonSpecialJudge = "special-judge"
)
