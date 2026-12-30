package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// contestFileTemplate is a LemonLime contest file with one task, exactly in
// the layout that vendor/LemonLime/src/core/contestant.cpp writes.
const contestFileTemplate = `{
  "version": "1.0",
  "contestTitle": "Test Contest",
  "tasks": [
    {
      "problemTitle": "A + B",
      "sourceFileName": "A",
      "inputFileName": "A.in",
      "outputFileName": "A.out",
      "taskType": 0,
      "comparisonMode": 0,
      "realPrecision": 6,
      "answerFileExtension": "out",
      "compilerConfiguration": { "g++": "default" },
      "testCases": [
        {
          "fullScore": 100,
          "timeLimit": 1000,
          "memoryLimit": 128,
          "inputFiles": [ "A/1.in" ],
          "outputFiles": [ "A/1.out" ]
        }
      ]
    }
  ],
  "contestants": [
    {
      "contestantName": "alice",
      "checkJudged": [ false ],
      "compileMesaage": [ "" ],
      "compileState": [ 0 ],
      "sourceFile": [ "" ],
      "inputFiles": [ [ [] ] ],
      "message": [ [ [] ] ],
      "score": [ [ [] ] ],
      "timeUsed": [ [ [] ] ],
      "memoryUsed": [ [ [] ] ],
      "result": [ [ [] ] ],
      "judgingTime_date": 0,
      "judgingTime_time": 0,
      "judgingTime_timespec": 0
    }
  ]
}
`

// readContestFile reads a contest file back into a map.
func readContestFile(t *testing.T, path string) map[string]interface{} {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("cannot read %s: %v", path, err)
	}
	var root map[string]interface{}
	if err := json.Unmarshal(data, &root); err != nil {
		t.Fatalf("cannot parse %s: %v", path, err)
	}
	return root
}

// contestantOf returns the entry of a contestant of a contest file.
func contestantOf(t *testing.T, root map[string]interface{}, name string) map[string]interface{} {
	t.Helper()
	list, ok := root["contestants"].([]interface{})
	if !ok {
		t.Fatalf("the contest file has no contestants")
	}
	for _, item := range list {
		entry, ok := item.(map[string]interface{})
		if !ok {
			continue
		}
		if entry["contestantName"] == name {
			return entry
		}
	}
	return nil
}

// writeContestFile creates a contest file in a new directory and returns the
// directory and the path of the file.
func writeContestFile(t *testing.T) (string, string) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "lemon-contest.cdf")
	if err := os.WriteFile(path, []byte(contestFileTemplate), 0o644); err != nil {
		t.Fatalf("cannot write %s: %v", path, err)
	}
	return dir, path
}

// writeSource writes the source file of a contestant into the source
// directory of the contest.
func writeSource(t *testing.T, dir, name, file string) {
	t.Helper()
	directory := filepath.Join(dir, "source", name)
	if err := os.MkdirAll(directory, 0o755); err != nil {
		t.Fatalf("cannot create %s: %v", directory, err)
	}
	if err := os.WriteFile(filepath.Join(directory, file), []byte("int main(){}"), 0o644); err != nil {
		t.Fatalf("cannot write the source file of %s: %v", name, err)
	}
}

func TestApplyResultToContestFile(t *testing.T) {
	dir, path := writeContestFile(t)

	contest := &Contest{
		Dir: dir,
		Problems: []*Problem{{
			ID:             "A",
			SourceFileName: "A",
		}},
	}

	outcome := &JudgeOutcome{
		Contestant:     "alice",
		Problem:        "A",
		CompileState:   CompileSuccessfully,
		SourceFile:     "A.cpp",
		Score:          100,
		Result:         CorrectAnswer,
		Cases: []CaseOutcome{{
			TestCaseIndex: 0,
			CaseIndex:     0,
			InputFile:     "A/1.in",
			OutputFile:    "A/1.out",
			Result:        CorrectAnswer,
			Score:         100,
			TimeUsed:      15,
			MemoryUsed:    4684,
		}},
	}

	if err := ApplyResultToContestFile(path, contest, "alice", 0, outcome); err != nil {
		t.Fatalf("ApplyResultToContestFile returned %v, want no error", err)
	}

	root := readContestFile(t, path)
	entry := contestantOf(t, root, "alice")
	if entry == nil {
		t.Fatalf("the contestant alice is not in the contest file")
	}

	judged, ok := entry["checkJudged"].([]interface{})
	if !ok || len(judged) != 1 || judged[0] != true {
		t.Errorf("checkJudged = %v, want [true]", entry["checkJudged"])
	}

	sources, ok := entry["sourceFile"].([]interface{})
	if !ok || len(sources) != 1 || sources[0] != "A.cpp" {
		t.Errorf("sourceFile = %v, want [A.cpp]", entry["sourceFile"])
	}

	states, ok := entry["compileState"].([]interface{})
	if !ok || len(states) != 1 || states[0] != float64(CompileSuccessfully) {
		t.Errorf("compileState = %v, want [0]", entry["compileState"])
	}

	results, ok := entry["result"].([]interface{})
	if !ok || len(results) != 1 {
		t.Fatalf("result = %v, want one entry per task", entry["result"])
	}
	cases, ok := results[0].([]interface{})
	if !ok || len(cases) != 1 {
		t.Fatalf("result[0] = %v, want one test case", results[0])
	}
	files, ok := cases[0].([]interface{})
	if !ok || len(files) != 1 || files[0] != float64(CorrectAnswer) {
		t.Errorf("result[0][0] = %v, want [0]", cases[0])
	}

	inputs, ok := entry["inputFiles"].([]interface{})
	if !ok || len(inputs) != 1 {
		t.Fatalf("inputFiles = %v, want one entry per task", entry["inputFiles"])
	}
	// Lemon nests the results as task -> test case -> input file.
	groups, ok := inputs[0].([]interface{})
	if !ok || len(groups) != 1 {
		t.Fatalf("inputFiles[0] = %v, want one test case", inputs[0])
	}
	names, ok := groups[0].([]interface{})
	if !ok || len(names) != 1 || names[0] != "1.in" {
		t.Errorf("inputFiles[0][0] = %v, want [1.in]", inputs[0])
	}

	if date, ok := entry["judgingTime_date"].(float64); !ok || date <= 2440588 {
		t.Errorf("judgingTime_date = %v, want a Julian day", entry["judgingTime_date"])
	}
	if spec, ok := entry["judgingTime_timespec"].(float64); !ok || spec != 0 {
		t.Errorf("judgingTime_timespec = %v, want 0", entry["judgingTime_timespec"])
	}
}

func TestApplyResultKeepsTheOtherTasks(t *testing.T) {
	dir, path := writeContestFile(t)

	contest := &Contest{
		Dir: dir,
		Problems: []*Problem{
			{ID: "A", SourceFileName: "A"},
			{ID: "B", SourceFileName: "B"},
		},
	}
	// The contestant submitted the source file of the first task, so the
	// task is not finished and it keeps its old result.
	writeSource(t, dir, "alice", "A.cpp")

	outcome := &JudgeOutcome{
		Contestant: "alice",
		Problem:    "B",
		SourceFile: "B.cpp",
		Result:     WrongAnswer,
	}

	if err := ApplyResultToContestFile(path, contest, "alice", 1, outcome); err != nil {
		t.Fatalf("ApplyResultToContestFile returned %v, want no error", err)
	}

	root := readContestFile(t, path)
	entry := contestantOf(t, root, "alice")
	if entry == nil {
		t.Fatalf("the contestant alice is not in the contest file")
	}

	results, ok := entry["result"].([]interface{})
	if !ok || len(results) != 2 {
		t.Fatalf("result = %v, want one entry per task", entry["result"])
	}
	if states, ok := results[0].([]interface{}); !ok || len(states) != 1 {
		t.Errorf("result[0] = %v, want the result of the first task", results[0])
	}
	if states, ok := results[1].([]interface{}); !ok || len(states) != 0 {
		t.Errorf("result[1] = %v, want an empty result", results[1])
	}
}

func TestApplyResultStoresUnsubmittedTasksAsZeroPoints(t *testing.T) {
	dir, path := writeContestFile(t)

	contest := &Contest{
		Dir: dir,
		Problems: []*Problem{
			{ID: "A", SourceFileName: "A"},
			{ID: "B", SourceFileName: "B"},
		},
	}

	outcome := &JudgeOutcome{
		Contestant: "alice",
		Problem:    "A",
		SourceFile: "A.cpp",
		Result:     CorrectAnswer,
		Score:      100,
	}

	if err := ApplyResultToContestFile(path, contest, "alice", 0, outcome); err != nil {
		t.Fatalf("ApplyResultToContestFile returned %v, want no error", err)
	}

	root := readContestFile(t, path)
	entry := contestantOf(t, root, "alice")
	if entry == nil {
		t.Fatalf("the contestant alice is not in the contest file")
	}

	// The task the contestant did not submit counts as judged, with the
	// compile state of a task without a source file and with 0 points.
	judged, ok := entry["checkJudged"].([]interface{})
	if !ok || len(judged) != 2 {
		t.Fatalf("checkJudged = %v, want one entry per task", entry["checkJudged"])
	}
	if judged[1] != true {
	t.Errorf("checkJudged[1] = %v, want true", judged[1])
	}

	states, ok := entry["compileState"].([]interface{})
	if !ok || len(states) != 2 {
		t.Fatalf("compileState = %v, want one entry per task", entry["compileState"])
	}
	if states[1] != float64(NoValidSourceFile) {
	t.Errorf("compileState[1] = %v, want %v", states[1], NoValidSourceFile)
	}

	scores, ok := entry["score"].([]interface{})
	if !ok || len(scores) != 2 {
		t.Fatalf("score = %v, want one entry per task", entry["score"])
	}
	if groups, ok := scores[1].([]interface{}); !ok || len(groups) != 0 {
		t.Errorf("score[1] = %v, want no test case, so that the task counts as 0 points", scores[1])
	}
}

func TestApplyResultKeepsTheResultsOfTheOtherWriteBacks(t *testing.T) {
	dir, path := writeContestFile(t)

	contest := &Contest{
		Dir: dir,
		Problems: []*Problem{
			{ID: "A", SourceFileName: "A"},
			{ID: "B", SourceFileName: "B"},
		},
	}

	// The contestant submits the second task first.
	first := &JudgeOutcome{
		Contestant: "alice",
		Problem:    "B",
		SourceFile: "B.cpp",
		Result:     WrongAnswer,
		Cases: []CaseOutcome{{
			TestCaseIndex: 0,
			CaseIndex:     0,
			InputFile:     "B/1.in",
			Result:        WrongAnswer,
			Score:         0,
		}},
	}
	if err := ApplyResultToContestFile(path, contest, "alice", 1, first); err != nil {
		t.Fatalf("ApplyResultToContestFile returned %v, want no error", err)
	}

	// And the first task afterwards.
	second := &JudgeOutcome{
		Contestant: "alice",
		Problem:    "A",
		SourceFile: "A.cpp",
		Result:     CorrectAnswer,
		Score:      100,
		Cases: []CaseOutcome{{
			TestCaseIndex: 0,
			CaseIndex:     0,
			InputFile:     "A/1.in",
			Result:        CorrectAnswer,
			Score:         100,
		}},
	}
	if err := ApplyResultToContestFile(path, contest, "alice", 0, second); err != nil {
		t.Fatalf("ApplyResultToContestFile returned %v, want no error", err)
	}

	root := readContestFile(t, path)
	entry := contestantOf(t, root, "alice")
	if entry == nil {
		t.Fatalf("the contestant alice is not in the contest file")
	}

	judged, ok := entry["checkJudged"].([]interface{})
	if !ok || len(judged) != 2 {
		t.Fatalf("checkJudged = %v, want one entry per task", entry["checkJudged"])
	}
	if judged[0] != true || judged[1] != true {
		t.Errorf("checkJudged = %v, want [true, true]", judged)
	}

	results, ok := entry["result"].([]interface{})
	if !ok || len(results) != 2 {
		t.Fatalf("result = %v, want one entry per task", entry["result"])
	}
	firstCase, ok := results[0].([]interface{})
	if !ok || len(firstCase) != 1 {
	t.Fatalf("result[0] = %v, want one test case", results[0])
	}
	if states, ok := firstCase[0].([]interface{}); !ok || len(states) != 1 ||
		states[0] != float64(CorrectAnswer) {
		t.Errorf("result[0][0] = %v, want [0]", firstCase[0])
	}
	secondCase, ok := results[1].([]interface{})
	if !ok || len(secondCase) != 1 {
		t.Fatalf("result[1] = %v, want one test case", results[1])
	}
	if states, ok := secondCase[0].([]interface{}); !ok || len(states) != 1 ||
		states[0] != float64(WrongAnswer) {
		t.Errorf("result[1][0] = %v, want [1]", secondCase[0])
	}

	// The task that was not submitted has no valid source file.
	states, ok := entry["compileState"].([]interface{})
	if !ok || len(states) != 2 {
		t.Fatalf("compileState = %v, want one entry per task", entry["compileState"])
	}
	if states[0] != float64(CompileSuccessfully) || states[1] != float64(CompileSuccessfully) {
		t.Errorf("compileState = %v, want [0, 0]", states)
	}
}

func TestNewContestantHasNoValidSourceFile(t *testing.T) {
	entry := newContestantEntry("alice", 2)

	states, ok := entry[fieldCompileState].([]int)
	if !ok {
		t.Fatalf("compileState = %v, want a list of numbers", entry[fieldCompileState])
	}
	for index, state := range states {
		if state != int(NoValidSourceFile) {
			t.Errorf("compileState[%d] = %d, want %d", index, state, NoValidSourceFile)
		}
	}

	judged, ok := entry[fieldCheckJudged].([]bool)
	if !ok {
		t.Fatalf("checkJudged = %v, want a list of booleans", entry[fieldCheckJudged])
	}
	for index, value := range judged {
		if value {
			t.Errorf("checkJudged[%d] = true, want false", index)
		}
	}
}

func TestApplyResultAddsUnknownContestants(t *testing.T) {
	dir, path := writeContestFile(t)

	contest := &Contest{
		Dir: dir,
		Problems: []*Problem{
			{ID: "A", SourceFileName: "A"},
			{ID: "B", SourceFileName: "B"},
		},
	}

	outcome := &JudgeOutcome{Contestant: "bob", Problem: "A", SourceFile: "A.cpp", Result: CorrectAnswer}
	if err := ApplyResultToContestFile(path, contest, "bob", 0, outcome); err != nil {
		t.Fatalf("ApplyResultToContestFile returned %v, want no error", err)
	}

	root := readContestFile(t, path)
	entry := contestantOf(t, root, "bob")
	if entry == nil {
		t.Fatalf("the contestant bob is not in the contest file")
	}
	for _, field := range []string{
		fieldCheckJudged, fieldSourceFile, fieldCompileMessage, fieldCompileState,
		fieldInputFiles, fieldMessage, fieldScore, fieldTimeUsed, fieldMemoryUsed, fieldResult,
	} {
		list, ok := entry[field].([]interface{})
		if !ok || len(list) != 2 {
			t.Errorf("%s = %v, want one entry per task", field, entry[field])
		}
	}
}

func TestRemoveContestantsFromContestFile(t *testing.T) {
	_, path := writeContestFile(t)

	removed, err := RemoveContestantsFromContestFile(path, []string{"alice"})
	if err != nil {
		t.Fatalf("RemoveContestantsFromContestFile returned %v, want no error", err)
	}
	if removed != 1 {
		t.Errorf("removed %d contestants, want 1", removed)
	}

	root := readContestFile(t, path)
	if entry := contestantOf(t, root, "alice"); entry != nil {
		t.Errorf("the contestant alice is still in the contest file")
	}
}

func TestRemoveContestantsKeepsTheOtherContestants(t *testing.T) {
	dir, path := writeContestFile(t)

	contest := &Contest{
		Dir:      dir,
		Problems: []*Problem{{ID: "A", SourceFileName: "A"}},
	}
	outcome := &JudgeOutcome{Contestant: "bob", Problem: "A", SourceFile: "A.cpp", Result: CorrectAnswer}
	if err := ApplyResultToContestFile(path, contest, "bob", 0, outcome); err != nil {
		t.Fatalf("ApplyResultToContestFile returned %v, want no error", err)
	}

	removed, err := RemoveContestantsFromContestFile(path, []string{"alice", "nobody"})
	if err != nil {
		t.Fatalf("RemoveContestantsFromContestFile returned %v, want no error", err)
	}
	if removed != 1 {
		t.Errorf("removed %d contestants, want 1", removed)
	}

	root := readContestFile(t, path)
	if entry := contestantOf(t, root, "alice"); entry != nil {
		t.Errorf("the contestant alice is still in the contest file")
	}
	if entry := contestantOf(t, root, "bob"); entry == nil {
		t.Errorf("the contestant bob is not in the contest file any more")
	}
}
