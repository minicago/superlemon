package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// This file writes a contest in the JSON format of Project LemonLime
// (vendor/LemonLime/src/core/contest.cpp, Contest::writeToJson).
//
// LemonLime 0.3 and newer store the contest in a JSON file and recognise the
// format by the first character of the file, so a contest created for
// lemon-server can be opened with the Lemon GUI without any conversion.
//
// The JSON keys are the names of the member variables of the Lemon classes,
// which is why they look exactly like they do.

const lemonContestVersion = "1.0"

// taskTypeValue maps the task type of contest.json to the enum of Lemon.
func taskTypeValue(taskType string) int {
	switch taskType {
	case taskTypeAnswersOnly:
		return 1
	case "interaction":
		return 2
	case "communication":
		return 3
	case "communication-exec":
		return 4
	default:
		return 0
	}
}

// comparisonModeValue maps the comparison mode of contest.json to the enum of
// Lemon.
func comparisonModeValue(mode string) int {
	switch mode {
	case comparisonIgnoreSpaces:
		return 1
	case comparisonExternalTool:
		return 2
	case comparisonRealNumber:
		return 3
	case comparisonSpecialJudge:
		return 4
	default:
		return 0
	}
}

// buildLemonJSON serialises a contest the way LemonLime does.
func buildLemonJSON(contest *Contest) ([]byte, error) {
	tasks := make([]interface{}, 0, len(contest.Problems))
	for _, problem := range contest.Problems {
		tasks = append(tasks, taskToJSON(problem))
	}

	root := map[string]interface{}{
		"version":      lemonContestVersion,
		"contestTitle": contest.Title,
		"tasks":        tasks,
		// Lemon discovers the contestants by reading the source directory, so
		// the list stays empty here.
		"contestants": []interface{}{},
	}

	return json.MarshalIndent(root, "", "  ")
}

func taskToJSON(problem *Problem) map[string]interface{} {
	testCases := make([]interface{}, 0, len(problem.TestCases))
	for _, testCase := range problem.TestCases {
		testCases = append(testCases, map[string]interface{}{
			"fullScore":   testCase.FullScore,
			"timeLimit":   testCase.TimeLimit,
			"memoryLimit": testCase.MemoryLimit,
			"inputFiles":  toSlash(testCase.InputFiles),
			"outputFiles": toSlash(testCase.OutputFiles),
		})
	}

	compilerConfiguration := map[string]string{}
	for name, configuration := range problem.CompilerConfiguration {
		compilerConfiguration[name] = configuration
	}

	return map[string]interface{}{
		"problemTitle":         problem.Title,
		"sourceFileName":       problem.SourceFileName,
		"inputFileName":        problem.SourceFileName + ".in",
		"outputFileName":       problem.SourceFileName + ".out",
		"standardInputCheck":   true,
		"standardOutputCheck":  true,
		"taskType":             taskTypeValue(problem.TaskType),
		"subFolderCheck":       false,
		"comparisonMode":       comparisonModeValue(problem.ComparisonMode),
		"diffArguments":        problem.DiffArguments,
		"realPrecision":        problem.RealPrecision,
		"specialJudge":         filepath.ToSlash(problem.SpecialJudge),
		"compilerConfiguration": compilerConfiguration,
		"answerFileExtension":  problem.AnswerFileExtension,
		"testCases":            testCases,
	}
}

// WriteLemonFile writes the contest in the JSON format of LemonLime.
func WriteLemonFile(contest *Contest, path string) error {
	data, err := buildLemonJSON(contest)
	if err != nil {
		return fmt.Errorf("cannot build the contest: %w", err)
	}
	return os.WriteFile(path, data, 0o644)
}