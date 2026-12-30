package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// CaseOutcome is the verdict of a single input/output pair.
type CaseOutcome struct {
	TestCaseIndex int         `json:"testCaseIndex"`
	CaseIndex     int         `json:"caseIndex"`
	InputFile     string      `json:"inputFile"`
	OutputFile    string      `json:"outputFile"`
	Result        ResultState `json:"result"`
	ResultName    string      `json:"resultName"`
	Message       string      `json:"message"`
	Score         int         `json:"score"`
	TimeUsed      int         `json:"timeUsed"`
	MemoryUsed    int         `json:"memoryUsed"`
}

// JudgeOutcome is the complete verdict for one contestant and one problem.
type JudgeOutcome struct {
	Contestant       string        `json:"contestant"`
	Problem          string        `json:"problem"`
	ProblemTitle     string        `json:"problemTitle"`
	CompileState     CompileState  `json:"compileState"`
	CompileStateName string        `json:"compileStateName"`
	CompileMessage   string        `json:"compileMessage"`
	SourceFile       string        `json:"sourceFile"`
	Cases            []CaseOutcome `json:"cases"`
	Score            int           `json:"score"`
	Result           ResultState   `json:"result"`
	ResultName       string        `json:"resultName"`
	Message          string        `json:"message"`
}

// JudgeProblem runs the full Lemon judging pipeline for one contestant and
// one problem. The workspace is a directory that is used for the temporary
// files, exactly like Lemon's "temp" directory.
func JudgeProblem(contest *Contest, contestant string, problem *Problem, workspace string) JudgeOutcome {
	outcome := JudgeOutcome{
		Contestant:     contestant,
		Problem:        problem.ID,
		ProblemTitle:   problem.Title,
		CompileState:   NoValidSourceFile,
		Cases:          []CaseOutcome{},
		Result:         CorrectAnswer,
		CompileMessage: "",
	}

	compiler, configuration, sourceFile, state, message := prepareSource(contest, contestant, problem, workspace)
	outcome.CompileState = state
	outcome.CompileStateName = state.String()
	outcome.CompileMessage = message
	outcome.SourceFile = sourceFile

	if state != CompileSuccessfully {
		outcome.Result = CannotStartProgram
		outcome.ResultName = outcome.Result.String()
		outcome.Message = message
		return outcome
	}

	compilerDir := filepath.Join(workspace, contestant)
	executableName := executableFileName(problem.SourceFileName)

	switch problem.TaskType {
	case taskTypeAnswersOnly:
		judgeAnswersOnly(contest, problem, contestant, compilerDir, &outcome)
	default:
		judgeTraditional(contest, problem, contestant, compiler, configuration,
			compilerDir, executableName, workspace, &outcome)
	}

	outcome.Score = aggregateScore(outcome.Cases)
	outcome.Result = overallResult(outcome.Cases)
	outcome.ResultName = outcome.Result.String()
	return outcome
}

// prepareSource finds the source file and compiles it. It is the equivalent
// of Lemon's AssignmentThread::traditionalTaskPrepare.
func prepareSource(contest *Contest, contestant string, problem *Problem,
	workspace string) (*Compiler, CompilerConfiguration, string, CompileState, string) {

	contestantDir := contest.ContestantDir(contestant)
	limit := int64(contest.FileSizeLimit) * 1024

	for _, compiler := range contest.Compilers {
		if problem.CompilerConfiguration[compiler.Name] == "disable" {
			continue
		}

		filters := make([]string, 0, len(compiler.SourceExtensions))
		for _, extension := range compiler.SourceExtensions {
			filters = append(filters, problem.SourceFileName+"."+extension)
		}

		sourceFile := ""
		for _, filter := range filters {
			candidate := filepath.Join(contestantDir, filter)
			info, err := os.Stat(candidate)
			if err != nil || info.IsDir() {
				continue
			}
			if info.Size() <= limit {
				sourceFile = filter
				break
			}
		}
		if sourceFile == "" {
			continue
		}

		configuration, ok := compiler.Configurations[problem.CompilerConfiguration[compiler.Name]]
		if !ok {
			configuration = compiler.Configurations["default"]
		}

		compilerDir := filepath.Join(workspace, contestant)
		if err := os.MkdirAll(compilerDir, 0o755); err != nil {
			return compiler, configuration, sourceFile, InvalidCompiler, err.Error()
		}

		source, err := os.ReadFile(filepath.Join(contestantDir, sourceFile))
		if err != nil {
			return compiler, configuration, sourceFile, NoValidSourceFile, err.Error()
		}
		if err := os.WriteFile(filepath.Join(compilerDir, sourceFile), source, 0o644); err != nil {
			return compiler, configuration, sourceFile, InvalidCompiler, err.Error()
		}

		state, message := compileProgram(contest, compiler, configuration, sourceFile,
			problem.SourceFileName, compilerDir)
		return compiler, configuration, sourceFile, state, message
	}

	return nil, CompilerConfiguration{}, "", NoValidSourceFile, ""
}

// compileProgram runs the compiler and reports the state Lemon would report.
func compileProgram(contest *Contest, compiler *Compiler, configuration CompilerConfiguration,
	sourceFile, sourceFileName, workingDir string) (CompileState, string) {

	arguments := configuration.Arguments
	arguments = strings.ReplaceAll(arguments, "%s.*", sourceFile)
	arguments = strings.ReplaceAll(arguments, "%s", sourceFileName)

	location := compiler.Location
	if location == "" {
		return InvalidCompiler, "Compiler location is empty"
	}
	if !strings.ContainsAny(location, `/\`) {
		resolved, err := exec.LookPath(location)
		if err != nil {
			return InvalidCompiler, fmt.Sprintf("Cannot find compiler %s", location)
		}
		location = resolved
	}

	command := exec.Command(location, splitArguments(arguments)...)
	command.Dir = workingDir
	command.Env = compilerEnvironment(compiler)

	output := &strings.Builder{}
	command.Stdout = output
	command.Stderr = output

	timeout := time.Duration(contest.CompileTimeLimit) * time.Millisecond

	if err := command.Start(); err != nil {
		return InvalidCompiler, fmt.Sprintf("Cannot start compiler %s", location)
	}

	finished := make(chan error, 1)
	go func() {
		finished <- command.Wait()
	}()

	select {
	case err := <-finished:
		if err != nil {
			return CompileError, output.String()
		}
		if executable := filepath.Join(workingDir, executableFileName(sourceFileName)); !fileExists(executable) {
			return InvalidCompiler, "Compiler did not produce an executable"
		}
		return CompileSuccessfully, output.String()
	case <-time.After(timeout):
		_ = command.Process.Kill()
		<-finished
		return CompileTimeLimitExceeded, output.String()
	}
}

// compilerEnvironment merges the compiler's environment with the environment of
// the judge, the way Lemon's AssignmentThread does.
func compilerEnvironment(compiler *Compiler) []string {
	environment := os.Environ()
	if len(compiler.Environment) == 0 {
		return environment
	}
	for key, value := range compiler.Environment {
		if system, ok := os.LookupEnv(key); ok {
			value = value + ";" + system
		}
		environment = append(environment, key+"="+value)
	}
	return environment
}

// judgeTraditional runs every test case of a traditional task.
func judgeTraditional(contest *Contest, problem *Problem, contestant string,
	compiler *Compiler, configuration CompilerConfiguration, compilerDir,
	executableName, workspace string, outcome *JudgeOutcome) {

	extraTimeRatio := 0.1 * float64(contest.NumberOfThreads)

	for testCaseIndex, testCase := range problem.TestCases {
		for caseIndex := range testCase.InputFiles {
			workingDir := filepath.Join(workspace, fmt.Sprintf("_%d.%d", testCaseIndex, caseIndex))
			if err := os.MkdirAll(workingDir, 0o755); err != nil {
				continue
			}
			copyDirectoryFiles(compilerDir, workingDir)

			inputFile := filepath.Join(contest.DataPath(), testCase.InputFiles[caseIndex])
			outputFile := filepath.Join(contest.DataPath(), testCase.OutputFiles[caseIndex])

			caseOutcome := CaseOutcome{
				TestCaseIndex: testCaseIndex,
				CaseIndex:     caseIndex,
				InputFile:     filepath.Base(testCase.InputFiles[caseIndex]),
				OutputFile:    filepath.Base(testCase.OutputFiles[caseIndex]),
			}

			timeLimit := int(float64(testCase.TimeLimit)*compiler.TimeLimitRatio + 0.999999)
			memoryLimit := -1
			if !compiler.DisableMemoryLimitCheck {
				memoryLimit = int(float64(testCase.MemoryLimit)*compiler.MemoryLimitRatio + 0.999999)
			}

			executable := filepath.Join(workingDir, executableName)
			arguments := []string{}
			if compiler.Type == compilerTypeInterpretive || compiler.Type == compilerTypeInterpretiveWithoutByte {
				arguments = splitArguments(strings.ReplaceAll(
					strings.ReplaceAll(configuration.InterpreterArguments, "%s.*", executableName),
					"%s", problem.SourceFileName))
			}

			result := runProgram(runRequest{
				Executable:        executable,
				Arguments:         arguments,
				WorkingDirectory:  workingDir,
				InputFile:         inputFile,
				OutputFile:        filepath.Join(workingDir, "_tmpout"),
				ErrorFile:         filepath.Join(workingDir, "_tmperr"),
				TimeLimit:         timeLimit,
				ExtraTime:         extraTimeFor(timeLimit, extraTimeRatio),
				MemoryLimit:       memoryLimit,
				Environment:       compilerEnvironment(compiler),
			})

			caseOutcome.TimeUsed = result.TimeUsed
			caseOutcome.MemoryUsed = result.MemoryUsed

			switch {
			case !result.Started:
				caseOutcome.Result = CannotStartProgram
				caseOutcome.Message = result.Error
			case result.MemoryExceeded:
				caseOutcome.Result = MemoryLimitExceeded
				caseOutcome.Message = "Memory limit exceeded"
			case result.TimedOut:
				caseOutcome.Result = TimeLimitExceeded
				caseOutcome.Message = "Time limit exceeded"
			case result.ExitCode != 0:
				caseOutcome.Result = RunTimeError
				caseOutcome.Message = readTextFile(filepath.Join(workingDir, "_tmperr"))
			default:
				comparison := compareOutput(contest, problem, workingDir, outputFile, testCase.FullScore)
				caseOutcome.Result = comparison.Result
				caseOutcome.Message = comparison.Message
				caseOutcome.Score = comparison.Score
			}

			caseOutcome.ResultName = caseOutcome.Result.String()
			outcome.Cases = append(outcome.Cases, caseOutcome)
		}
	}
}

// judgeAnswersOnly compares the answer files of the contestant with the
// standard output, which is Lemon's AnswersOnly task type.
func judgeAnswersOnly(contest *Contest, problem *Problem, contestant string,
	compilerDir string, outcome *JudgeOutcome) {

	for testCaseIndex, testCase := range problem.TestCases {
		for caseIndex, input := range testCase.InputFiles {
			base := strings.TrimSuffix(filepath.Base(input), filepath.Ext(input))
			answerFile := filepath.Join(contest.ContestantDir(contestant),
				base+"."+problem.AnswerFileExtension)
			outputFile := filepath.Join(contest.DataPath(), testCase.OutputFiles[caseIndex])

			caseOutcome := CaseOutcome{
				TestCaseIndex: testCaseIndex,
				CaseIndex:     caseIndex,
				InputFile:     filepath.Base(input),
				OutputFile:    filepath.Base(testCase.OutputFiles[caseIndex]),
			}

			if !fileExists(answerFile) {
				caseOutcome.Result = FileError
				caseOutcome.Message = "Cannot find contestant's output file"
				caseOutcome.ResultName = caseOutcome.Result.String()
				outcome.Cases = append(outcome.Cases, caseOutcome)
				continue
			}

			comparison := compareOutput(contest, problem, compilerDir, outputFile, testCase.FullScore)
			caseOutcome.Result = comparison.Result
			caseOutcome.Message = comparison.Message
			caseOutcome.Score = comparison.Score
			caseOutcome.ResultName = caseOutcome.Result.String()
			outcome.Cases = append(outcome.Cases, caseOutcome)
		}
	}
}

// compareOutput compares the output of the contestant with the standard
// output using the comparison mode of the problem.
func compareOutput(contest *Contest, problem *Problem, workingDir, outputFile string,
	fullScore int) comparisonOutcome {

	contestantOutput := filepath.Join(workingDir, "_tmpout")

	switch problem.ComparisonMode {
	case comparisonIgnoreSpaces:
		return compareIgnoreSpaces(contestantOutput, outputFile, fullScore)
	case comparisonExternalTool:
		return compareWithDiff(contest.DiffPath, problem.DiffArguments, outputFile,
			contestantOutput, fullScore)
	case comparisonRealNumber:
		return compareRealNumbers(contestantOutput, outputFile, fullScore, problem.RealPrecision)
	case comparisonSpecialJudge:
		return runSpecialJudge(contest, problem, workingDir, contestantOutput, outputFile, fullScore)
	default:
		return compareLineByLine(contestantOutput, outputFile, fullScore)
	}
}

// runSpecialJudge runs the special judge of a problem. The judge is called
// with the same arguments Lemon uses: input file, contestant output, standard
// output, full score, score file and message file.
func runSpecialJudge(contest *Contest, problem *Problem, workingDir, contestantOutput,
	outputFile string, fullScore int) comparisonOutcome {

	judgePath := filepath.Join(contest.DataPath(), problem.SpecialJudge)
	if !fileExists(judgePath) {
		return comparisonOutcome{Result: InvalidSpecialJudge, Message: "Cannot find special judge"}
	}

	scoreFile := filepath.Join(workingDir, "_score")
	messageFile := filepath.Join(workingDir, "_message")
	os.Remove(scoreFile)
	os.Remove(messageFile)

	command := exec.Command(judgePath, filepath.Base(contestantOutput), outputFile,
		strconv.Itoa(fullScore), scoreFile, messageFile)
	command.Dir = contest.DataPath()

	timeout := time.Duration(contest.SpecialJudgeTimeLimit) * time.Millisecond

	if err := command.Start(); err != nil {
		return comparisonOutcome{Result: InvalidSpecialJudge, Message: "Cannot start special judge"}
	}

	finished := make(chan error, 1)
	go func() {
		finished <- command.Wait()
	}()

	select {
	case err := <-finished:
		if err != nil {
			return comparisonOutcome{Result: SpecialJudgeRunTimeError, Message: err.Error()}
		}
	case <-time.After(timeout):
		_ = command.Process.Kill()
		<-finished
		return comparisonOutcome{Result: SpecialJudgeTimeLimitExceeded}
	}

	text, err := os.ReadFile(scoreFile)
	if err != nil {
		return comparisonOutcome{Result: InvalidSpecialJudge, Message: "Cannot open score file"}
	}
	score, err := strconv.Atoi(strings.TrimSpace(string(text)))
	if err != nil || score < 0 {
		return comparisonOutcome{Result: InvalidSpecialJudge, Message: "Invalid score file"}
	}

	message := readTextFile(messageFile)
	result := CorrectAnswer
	switch {
	case score == 0:
		result = WrongAnswer
	case score < fullScore:
		result = PartlyCorrect
	}

	return comparisonOutcome{Result: result, Message: message, Score: score}
}

// aggregateScore is the equivalent of Lemon's Contestant::getTaskScore: every
// test case contributes the lowest score of its cases.
func aggregateScore(cases []CaseOutcome) int {
	byTestCase := map[int][]int{}
	for _, item := range cases {
		byTestCase[item.TestCaseIndex] = append(byTestCase[item.TestCaseIndex], item.Score)
	}

	indexes := make([]int, 0, len(byTestCase))
	for index := range byTestCase {
		indexes = append(indexes, index)
	}
	sort.Ints(indexes)

	total := 0
	for _, index := range indexes {
		lowest := 1000000000
		for _, score := range byTestCase[index] {
			if score < lowest {
				lowest = score
			}
		}
		if lowest == 1000000000 {
			lowest = 0
		}
		total += lowest
	}
	return total
}

// overallResult reduces the results of all cases to a single verdict.
func overallResult(cases []CaseOutcome) ResultState {
	if len(cases) == 0 {
		return CorrectAnswer
	}
	result := CorrectAnswer
	for _, item := range cases {
		if item.Result == CorrectAnswer {
			continue
		}
		if result == CorrectAnswer {
			result = item.Result
			continue
		}
		if result < item.Result {
			result = item.Result
		}
	}
	return result
}

// copyDirectoryFiles copies the files of a directory into another directory.
func copyDirectoryFiles(from, to string) {
	entries, err := os.ReadDir(from)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		data, err := os.ReadFile(filepath.Join(from, entry.Name()))
		if err != nil {
			continue
		}
		_ = os.WriteFile(filepath.Join(to, entry.Name()), data, 0o644)
	}
}

// executableFileName returns the name of the compiled program, which is the
// task's source file name with an ".exe" suffix on Windows.
func executableFileName(sourceFileName string) string {
	if isWindows {
		return sourceFileName + ".exe"
	}
	return sourceFileName
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func readTextFile(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return string(data)
}
