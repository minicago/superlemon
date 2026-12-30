package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// The structures below mirror the classes of Project Lemon
// (vendor/Lemon/compiler.h, task.h, testcase.h, contest.h) so that a contest
// described here behaves exactly like a contest opened in the Lemon GUI.

// CompilerConfiguration is the equivalent of a Lemon
// Compiler::addConfiguration() entry.
type CompilerConfiguration struct {
	// Arguments is the compiler command line. "%s.*" is replaced by the source
	// file name and "%s" by the task's source file name.
	Arguments string `json:"arguments"`
	// InterpreterArguments is the command line used by interpretive compilers.
	InterpreterArguments string `json:"interpreterArguments"`
}

// Compiler mirrors Lemon's Compiler class.
type Compiler struct {
	Name                    string                          `json:"name"`
	Type                    string                          `json:"type"`
	Location                string                          `json:"location"`
	InterpreterLocation     string                          `json:"interpreterLocation"`
	SourceExtensions        []string                        `json:"sourceExtensions"`
	BytecodeExtensions      []string                        `json:"bytecodeExtensions"`
	Configurations          map[string]CompilerConfiguration `json:"configurations"`
	TimeLimitRatio          float64                         `json:"timeLimitRatio"`
	MemoryLimitRatio        float64                         `json:"memoryLimitRatio"`
	DisableMemoryLimitCheck bool                            `json:"disableMemoryLimitCheck"`
	Environment             map[string]string               `json:"environment"`
}

// TestCase mirrors Lemon's TestCase class: a group of input/output pairs that
// share one time limit, memory limit and score.
type TestCase struct {
	FullScore   int      `json:"fullScore"`
	TimeLimit   int      `json:"timeLimit"`
	MemoryLimit int      `json:"memoryLimit"`
	InputFiles  []string `json:"input"`
	OutputFiles []string `json:"output"`
}

// Problem mirrors Lemon's Task class.
type Problem struct {
	ID                    string            `json:"id"`
	Title                 string            `json:"title"`
	SourceFileName        string            `json:"sourceFileName"`
	TaskType              string            `json:"taskType"`
	ComparisonMode        string            `json:"comparisonMode"`
	DiffArguments         string            `json:"diffArguments"`
	RealPrecision         int               `json:"realPrecision"`
	SpecialJudge          string            `json:"specialJudge"`
	AnswerFileExtension   string            `json:"answerFileExtension"`
	CompilerConfiguration map[string]string `json:"compilerConfiguration"`
	TestCases             []*TestCase       `json:"testCases"`
}

// Contest is the on-disk description of a contest.
type Contest struct {
	Title     string      `json:"title"`
	Compilers []*Compiler `json:"compilers"`
	Problems  []*Problem  `json:"problems"`

	CompileTimeLimit      int    `json:"compileTimeLimit"`
	SpecialJudgeTimeLimit int    `json:"specialJudgeTimeLimit"`
	FileSizeLimit         int    `json:"fileSizeLimit"`
	NumberOfThreads       int    `json:"numberOfThreads"`
	DiffPath              string `json:"diffPath"`

	// Dir is the directory the contest was loaded from.
	Dir string `json:"-"`
}

const (
	compilerTypeTypical                 = "typical"
	compilerTypeInterpretive            = "interpretive"
	compilerTypeInterpretiveWithoutByte = "interpretive-without-bytecode"
)

// LoadContest reads contest.json from dir and applies Lemon's defaults for
// every setting that was left out.
func LoadContest(dir string) (*Contest, error) {
	path := filepath.Join(dir, "contest.json")
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("cannot read %s: %w", path, err)
	}

	contest := &Contest{}
	if err := json.Unmarshal(data, contest); err != nil {
		return nil, fmt.Errorf("cannot parse %s: %w", path, err)
	}
	contest.Dir = dir

	if contest.CompileTimeLimit <= 0 {
		contest.CompileTimeLimit = 10000
	}
	if contest.SpecialJudgeTimeLimit <= 0 {
		contest.SpecialJudgeTimeLimit = 10000
	}
	if contest.FileSizeLimit <= 0 {
		contest.FileSizeLimit = 50
	}
	if contest.NumberOfThreads <= 0 {
		contest.NumberOfThreads = 1
	}
	if contest.DiffPath == "" {
		contest.DiffPath = defaultDiffPath()
	}
	if len(contest.Compilers) == 0 {
		contest.Compilers = []*Compiler{defaultCompiler()}
	}

	for _, compiler := range contest.Compilers {
		if compiler.Type == "" {
			compiler.Type = compilerTypeTypical
		}
		if compiler.TimeLimitRatio <= 0 {
			compiler.TimeLimitRatio = 1
		}
		if compiler.MemoryLimitRatio <= 0 {
			compiler.MemoryLimitRatio = 1
		}
		if len(compiler.SourceExtensions) == 0 {
			compiler.SourceExtensions = []string{"cpp", "cc", "cxx"}
		}
		if compiler.Configurations == nil {
			compiler.Configurations = map[string]CompilerConfiguration{}
		}
		if _, ok := compiler.Configurations["default"]; !ok {
			compiler.Configurations["default"] = CompilerConfiguration{
				Arguments: defaultCompilerArguments(),
			}
		}
	}

	for _, problem := range contest.Problems {
		if problem.SourceFileName == "" {
			problem.SourceFileName = problem.ID
		}
		if problem.Title == "" {
			problem.Title = problem.ID
		}
		if problem.TaskType == "" {
			problem.TaskType = taskTypeTraditional
		}
		if problem.ComparisonMode == "" {
			problem.ComparisonMode = comparisonLineByLine
		}
		if problem.AnswerFileExtension == "" {
			problem.AnswerFileExtension = "out"
		}
		if problem.RealPrecision <= 0 {
			problem.RealPrecision = 6
		}
		for _, testCase := range problem.TestCases {
			if len(testCase.InputFiles) != len(testCase.OutputFiles) {
				return nil, fmt.Errorf("problem %s: test case has %d input files but %d output files",
					problem.ID, len(testCase.InputFiles), len(testCase.OutputFiles))
			}
		}
	}

	return contest, nil
}

// ProblemByID returns the problem with the given identifier.
func (c *Contest) ProblemByID(id string) *Problem {
	for _, problem := range c.Problems {
		if problem.ID == id {
			return problem
		}
	}
	return nil
}

// ProblemIndexByID returns the position of the problem in the task list of
// the contest. The position is the index that Lemon uses for the results of
// a contestant.
func (c *Contest) ProblemIndexByID(id string) int {
	for index, problem := range c.Problems {
		if problem.ID == id || problem.SourceFileName == id {
			return index
		}
	}
	return -1
}

// SourceExtensionFor returns the extension that the source file of a problem
// has to use. It is the extension of the first compiler that is not disabled
// for the problem, the same way Lemon looks for the source file.
func (c *Contest) SourceExtensionFor(problem *Problem) string {
	extensions := c.SourceExtensionsFor(problem)
	if len(extensions) == 0 {
		return "cpp"
	}
	return extensions[0]
}

// SourceExtensionsFor returns the extensions that the source file of a
// problem may have. They are the extensions of the compilers that are not
// disabled for the problem, the same way Lemon looks for the source file.
func (c *Contest) SourceExtensionsFor(problem *Problem) []string {
	extensions := []string{}
	for _, compiler := range c.Compilers {
		if problem.CompilerConfiguration != nil {
			if configuration, ok := problem.CompilerConfiguration[compiler.Name]; ok && configuration == "disable" {
				continue
			}
		}
		extensions = append(extensions, compiler.SourceExtensions...)
	}
	if len(extensions) == 0 {
		extensions = []string{"cpp", "cc", "cxx"}
	}
	return extensions
}

// SourcePath is Lemon's Settings::sourcePath().
func (c *Contest) SourcePath() string { return filepath.Join(c.Dir, "source") }

// DataPath is Lemon's Settings::dataPath().
func (c *Contest) DataPath() string { return filepath.Join(c.Dir, "data") }

// TemporaryPath is Lemon's Settings::temporaryPath().
func (c *Contest) TemporaryPath() string { return filepath.Join(c.Dir, "temp") }

// ContestantDir is the directory holding one contestant's sources, i.e.
// "source/<name>".
func (c *Contest) ContestantDir(name string) string {
	return filepath.Join(c.SourcePath(), name)
}

// SanitizeName turns a user supplied contestant name into a safe directory
// name. A name becomes a directory under "source", so it has to stay inert.
func SanitizeName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", fmt.Errorf("contestant name must not be empty")
	}
	if len(name) > 64 {
		return "", fmt.Errorf("contestant name is too long")
	}
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		case r == '_' || r == '-' || r == '.':
		default:
			return "", fmt.Errorf("contestant name may only contain letters, digits, '_', '-' and '.'")
		}
	}
	if strings.HasPrefix(name, ".") {
		return "", fmt.Errorf("contestant name must not start with '.'")
	}
	return name, nil
}

func defaultCompiler() *Compiler {
	return &Compiler{
		Name:             "g++",
		Type:             compilerTypeTypical,
		Location:         "g++",
		SourceExtensions: []string{"cpp", "cc", "cxx"},
		Configurations: map[string]CompilerConfiguration{
			"default": {Arguments: defaultCompilerArguments()},
		},
		TimeLimitRatio:   1,
		MemoryLimitRatio: 1,
	}
}

func defaultCompilerArguments() string {
	return "-o %s %s.* -O2"
}

func defaultDiffPath() string {
	if isWindows {
		return "diff.exe"
	}
	return "/usr/bin/diff"
}
