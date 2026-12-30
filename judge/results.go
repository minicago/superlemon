package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"
)

// This file writes the result of a judgement back into a Lemon contest file,
// so that the results of the server are the results of the contest that the
// Lemon GUI shows.
//
// The JSON format of LemonLime is the one that is written, because LemonLime
// 0.3 and newer store the contest that way and recognise the format by the
// first character of the file. The name of the file does not matter, so a
// file with the extension ".cdf" holds the JSON as well.
//
// The layout of a contestant is the one of
// vendor/LemonLime/src/core/contestant.cpp, Contestant::writeToJson.

// The names of the fields of a contestant. The name "compileMesaage" is
// misspelled in the upstream code and has to be kept, otherwise the Lemon GUI
// cannot read the file.
const (
	fieldContestantName = "contestantName"
	fieldCheckJudged    = "checkJudged"
	fieldSourceFile     = "sourceFile"
	fieldCompileMessage = "compileMesaage"
	fieldInputFiles     = "inputFiles"
	fieldMessage        = "message"
	fieldScore          = "score"
	fieldTimeUsed       = "timeUsed"
	fieldMemoryUsed     = "memoryUsed"
	fieldJudgingDate    = "judgingTime_date"
	fieldJudgingTime    = "judgingTime_time"
	fieldJudgingSpec    = "judgingTime_timespec"
	fieldCompileState   = "compileState"
	fieldResult         = "result"
)

// qtLocalTime is the value of Qt::TimeSpec for the local time zone.
const qtLocalTime = 0

// ApplyResultToContestFile merges the result of one task into a Lemon contest
// file.
//
// The contest has to be the contest that was read from the file, the task
// index is the position of the task in the task list of the file.
func ApplyResultToContestFile(path string, contest *Contest, contestant string,
	taskIndex int, outcome *JudgeOutcome) error {

	if taskIndex < 0 || taskIndex >= len(contest.Problems) {
		return fmt.Errorf("the task index %d is out of range", taskIndex)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("cannot read %s: %w", path, err)
	}
	if len(data) == 0 || (data[0] != '{' && data[0] != '[') {
		return fmt.Errorf("%s is not a LemonLime contest file, the result cannot be written back", path)
	}

	var root map[string]interface{}
	if err := json.Unmarshal(data, &root); err != nil {
		return fmt.Errorf("cannot parse %s: %w", path, err)
	}

	taskCount := len(contest.Problems)
	contestants := contestantsOf(root)

	// Lemon finds the contestants by looking at the source directory, so every
	// directory in it is a contestant.
	for _, name := range sourceContestants(contest) {
		if _, ok := contestants[name]; !ok {
			contestants[name] = newContestantEntry(name, taskCount)
		}
	}

	entry, ok := contestants[contestant]
	if !ok {
		entry = newContestantEntry(contestant, taskCount)
		contestants[contestant] = entry
	}
	normalizeContestantEntry(entry, taskCount)

	applyOutcomeToEntry(entry, taskIndex, outcome)
	finalizeUnsubmittedTasks(entry, contest, contestant, taskIndex)

	root[fieldContestants] = contestantsToList(contestants)

	encoded, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(encoded, '\n'), 0o644)
}

// finalizeUnsubmittedTasks stores the tasks that the contestant did not
// submit as judged tasks with 0 points.
//
// Lemon keeps the score of a task that was not judged at -1, and the total
// score of a contestant with an unjudged task is -1 as well. A contestant who
// did not submit a task would therefore show up as "N/A" in the ranking of the
// Lemon GUI instead of being ranked with 0 points for that task.
//
// A task without a source file is stored the way Lemon stores it after a
// judgement without a source file: the task counts as judged, the compile
// state is NoValidSourceFile and the score of the task is 0.
func finalizeUnsubmittedTasks(entry map[string]interface{}, contest *Contest,
	contestant string, judgedTask int) {

	judged := entry[fieldCheckJudged].([]bool)
	states := entry[fieldCompileState].([]int)
	sources := entry[fieldSourceFile].([]string)
	messages := entry[fieldCompileMessage].([]string)

	for index, problem := range contest.Problems {
		if index == judgedTask || judged[index] {
			continue
		}
		if hasSubmittedSource(contest, contestant, problem) {
			// The contestant submitted the task and it is still waiting for
			// its judgement, so the task stays unjudged.
			continue
		}

		judged[index] = true
		states[index] = int(NoValidSourceFile)
		sources[index] = ""
		messages[index] = ""

		setTaskEntry(entry, fieldInputFiles, index, []interface{}{})
		setTaskEntry(entry, fieldResult, index, []interface{}{})
		setTaskEntry(entry, fieldMessage, index, []interface{}{})
		setTaskEntry(entry, fieldScore, index, []interface{}{})
		setTaskEntry(entry, fieldTimeUsed, index, []interface{}{})
		setTaskEntry(entry, fieldMemoryUsed, index, []interface{}{})
	}

	entry[fieldCheckJudged] = judged
	entry[fieldCompileState] = states
	entry[fieldSourceFile] = sources
	entry[fieldCompileMessage] = messages
}

// hasSubmittedSource reports whether the contestant has a source file for the
// task. Lemon looks for the source file in the same way.
func hasSubmittedSource(contest *Contest, contestant string, problem *Problem) bool {
	directory := contest.ContestantDir(contestant)

	for _, extension := range contest.SourceExtensionsFor(problem) {
		name := filepath.Join(directory, problem.SourceFileName+"."+extension)
		if info, err := os.Stat(name); err == nil && !info.IsDir() {
			return true
		}
	}

	// Lemon also accepts a directory with the name of the task.
	sub := filepath.Join(directory, problem.SourceFileName)
	if info, err := os.Stat(sub); err == nil && info.IsDir() {
		return true
	}

	return false
}

// fieldContestants is the name of the list of the contestants in the file.
const fieldContestants = "contestants"

// RemoveContestantsFromContestFile removes contestants from a Lemon contest
// file and returns the number of removed contestants.
//
// The file is written back in the same way as the result of a judgement, so
// that the file stays a file that the Lemon GUI accepts.
func RemoveContestantsFromContestFile(path string, names []string) (int, error) {
	wanted := make(map[string]bool, len(names))
	for _, name := range names {
		if name != "" {
			wanted[name] = true
		}
	}
	if len(wanted) == 0 {
		return 0, nil
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return 0, fmt.Errorf("cannot read %s: %w", path, err)
	}
	if len(data) == 0 || (data[0] != '{' && data[0] != '[') {
		return 0, fmt.Errorf("%s is not a LemonLime contest file", path)
	}

	var root map[string]interface{}
	if err := json.Unmarshal(data, &root); err != nil {
		return 0, fmt.Errorf("cannot parse %s: %w", path, err)
	}

	contestants := contestantsOf(root)
	removed := 0
	for name := range wanted {
		if _, ok := contestants[name]; ok {
			delete(contestants, name)
			removed++
		}
	}
	if removed == 0 {
		return 0, nil
	}

	root[fieldContestants] = contestantsToList(contestants)

	encoded, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		return 0, err
	}
	if err := os.WriteFile(path, append(encoded, '\n'), 0o644); err != nil {
		return 0, err
	}
	return removed, nil
}

// NormalizeContestFile stores the tasks that the contestants did not submit
// as judged tasks with 0 points.
//
// It is used to bring a contest file that was written by an older version of
// the server into the format of the current one. The file is only written
// when something changed, the function reports whether it did.
func NormalizeContestFile(path string, contest *Contest) (bool, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return false, fmt.Errorf("cannot read %s: %w", path, err)
	}
	if len(data) == 0 || (data[0] != '{' && data[0] != '[') {
		return false, fmt.Errorf("%s is not a LemonLime contest file", path)
	}

	var root map[string]interface{}
	if err := json.Unmarshal(data, &root); err != nil {
		return false, fmt.Errorf("cannot parse %s: %w", path, err)
	}

	taskCount := len(contest.Problems)
	contestants := contestantsOf(root)

	changed := false
	for name, entry := range contestants {
		normalizeContestantEntry(entry, taskCount)
		before, _ := json.Marshal(entry)
		finalizeUnsubmittedTasks(entry, contest, name, -1)
		after, _ := json.Marshal(entry)
		if string(before) != string(after) {
			changed = true
		}
	}

	if !changed {
		return false, nil
	}

	root[fieldContestants] = contestantsToList(contestants)

	encoded, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		return false, err
	}
	if err := os.WriteFile(path, append(encoded, '\n'), 0o644); err != nil {
		return false, err
	}
	return true, nil
}

// contestantsOf returns the contestants of a contest file.
func contestantsOf(root map[string]interface{}) map[string]map[string]interface{} {
	contestants := map[string]map[string]interface{}{}

	list, ok := root[fieldContestants].([]interface{})
	if !ok {
		return contestants
	}

	for _, item := range list {
		entry, ok := item.(map[string]interface{})
		if !ok {
			continue
		}
		name, ok := entry[fieldContestantName].(string)
		if !ok || name == "" {
			continue
		}
		contestants[name] = entry
	}

	return contestants
}

// contestantsToList turns the contestants back into the list of the file. The
// list is sorted by name, the same way Lemon keeps its contestants in a map.
func contestantsToList(contestants map[string]map[string]interface{}) []interface{} {
	names := make([]string, 0, len(contestants))
	for name := range contestants {
		names = append(names, name)
	}
	sort.Strings(names)

	list := make([]interface{}, 0, len(names))
	for _, name := range names {
		list = append(list, contestants[name])
	}
	return list
}

// sourceContestants returns the names of the contestants, which are the
// directories of the source directory of the contest.
func sourceContestants(contest *Contest) []string {
	entries, err := os.ReadDir(contest.SourcePath())
	if err != nil {
		return nil
	}

	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			names = append(names, entry.Name())
		}
	}
	sort.Strings(names)
	return names
}

// newContestantEntry builds the entry of a contestant that was not judged yet,
// the same way Lemon does it in Contestant::addTask.
func newContestantEntry(name string, taskCount int) map[string]interface{} {
	entry := map[string]interface{}{
		fieldContestantName: name,
		fieldCheckJudged:    make([]bool, taskCount),
		fieldSourceFile:     make([]string, taskCount),
		fieldCompileMessage: make([]string, taskCount),
		fieldCompileState:   make([]int, taskCount),
		fieldInputFiles:     emptyTaskLists(taskCount),
		fieldMessage:        emptyTaskLists(taskCount),
		fieldScore:          emptyTaskLists(taskCount),
		fieldTimeUsed:       emptyTaskLists(taskCount),
		fieldMemoryUsed:     emptyTaskLists(taskCount),
		fieldResult:         emptyTaskLists(taskCount),
	}

	// A task that was not judged has no valid source file.
	states := entry[fieldCompileState].([]int)
	for index := range states {
		states[index] = int(NoValidSourceFile)
	}

	entry[fieldJudgingDate] = 0
	entry[fieldJudgingTime] = 0
	entry[fieldJudgingSpec] = qtLocalTime

	return entry
}

// emptyTaskLists builds a list of empty lists, one for every task.
func emptyTaskLists(taskCount int) [][]interface{} {
	lists := make([][]interface{}, taskCount)
	for index := range lists {
		lists[index] = []interface{}{}
	}
	return lists
}

// normalizeContestantEntry makes sure that every list of a contestant has one
// entry per task.
func normalizeContestantEntry(entry map[string]interface{}, taskCount int) {
	entry[fieldContestantName] = entry[fieldContestantName]
	if _, ok := entry[fieldContestantName].(string); !ok {
		entry[fieldContestantName] = ""
	}

	entry[fieldCheckJudged] = resizeBoolList(entry[fieldCheckJudged], taskCount)
	entry[fieldSourceFile] = resizeStringList(entry[fieldSourceFile], taskCount)
	entry[fieldCompileMessage] = resizeStringList(entry[fieldCompileMessage], taskCount)
	entry[fieldCompileState] = resizeIntList(entry[fieldCompileState], taskCount)
	entry[fieldInputFiles] = resizeTaskLists(entry[fieldInputFiles], taskCount)
	entry[fieldMessage] = resizeTaskLists(entry[fieldMessage], taskCount)
	entry[fieldScore] = resizeTaskLists(entry[fieldScore], taskCount)
	entry[fieldTimeUsed] = resizeTaskLists(entry[fieldTimeUsed], taskCount)
	entry[fieldMemoryUsed] = resizeTaskLists(entry[fieldMemoryUsed], taskCount)
	entry[fieldResult] = resizeTaskLists(entry[fieldResult], taskCount)

	if _, ok := entry[fieldJudgingDate]; !ok {
		entry[fieldJudgingDate] = 0
	}
	if _, ok := entry[fieldJudgingTime]; !ok {
		entry[fieldJudgingTime] = 0
	}
	if _, ok := entry[fieldJudgingSpec]; !ok {
		entry[fieldJudgingSpec] = qtLocalTime
	}
}

// resizeBoolList makes a list of booleans with the given number of entries.
func resizeBoolList(value interface{}, count int) []bool {
	result := make([]bool, count)
	switch list := value.(type) {
	case []bool:
		// A contestant that was created by this program already has the
		// right type, the values have to be kept.
		copy(result, list)
	case []interface{}:
		for index := 0; index < count && index < len(list); index++ {
			result[index], _ = list[index].(bool)
		}
	}
	return result
}

// resizeStringList makes a list of strings with the given number of entries.
func resizeStringList(value interface{}, count int) []string {
	result := make([]string, count)
	switch list := value.(type) {
	case []string:
		copy(result, list)
	case []interface{}:
		for index := 0; index < count && index < len(list); index++ {
			result[index], _ = list[index].(string)
		}
	}
	return result
}

// resizeIntList makes a list of numbers with the given number of entries.
func resizeIntList(value interface{}, count int) []int {
	result := make([]int, count)
	switch list := value.(type) {
	case []int:
		copy(result, list)
	case []interface{}:
		for index := 0; index < count && index < len(list); index++ {
			result[index] = toInt(list[index])
		}
	}
	return result
}

// resizeTaskLists makes a list of lists with the given number of entries.
func resizeTaskLists(value interface{}, count int) [][]interface{} {
	result := make([][]interface{}, count)
	switch list := value.(type) {
	case [][]interface{}:
		// A contestant that was created by this program already has the
		// right type, the values have to be kept.
		for index := 0; index < count && index < len(list); index++ {
			result[index] = list[index]
		}
	case []interface{}:
		for index := 0; index < count; index++ {
			if index < len(list) {
				if inner, ok := list[index].([]interface{}); ok {
					result[index] = inner
					continue
				}
			}
			result[index] = []interface{}{}
		}
	}
	return result
}

// toInt turns a number of the JSON file into an int.
func toInt(value interface{}) int {
	switch number := value.(type) {
	case float64:
		return int(number)
	case int:
		return number
	case json.Number:
		if parsed, err := number.Int64(); err == nil {
			return int(parsed)
		}
	}
	return 0
}

// applyOutcomeToEntry puts the result of a judgement into the entry of a
// contestant.
func applyOutcomeToEntry(entry map[string]interface{}, taskIndex int, outcome *JudgeOutcome) {
	judged := entry[fieldCheckJudged].([]bool)
	judged[taskIndex] = true
	entry[fieldCheckJudged] = judged

	sourceFiles := entry[fieldSourceFile].([]string)
	sourceFiles[taskIndex] = outcome.SourceFile
	entry[fieldSourceFile] = sourceFiles

	messages := entry[fieldCompileMessage].([]string)
	messages[taskIndex] = outcome.CompileMessage
	entry[fieldCompileMessage] = messages

	states := entry[fieldCompileState].([]int)
	states[taskIndex] = int(outcome.CompileState)
	entry[fieldCompileState] = states

	// The results of the test cases are grouped the way Lemon groups them:
	// one list for every test case, one entry for every input file. Every
	// list has one entry per task, so the entry of the task is replaced and
	// the entries of the other tasks are kept.
	groups := map[int][]CaseOutcome{}
	order := []int{}
	for _, item := range outcome.Cases {
		if _, ok := groups[item.TestCaseIndex]; !ok {
			order = append(order, item.TestCaseIndex)
		}
		groups[item.TestCaseIndex] = append(groups[item.TestCaseIndex], item)
	}
	sort.Ints(order)

	inputFiles := make([]interface{}, 0, len(order))
	results := make([]interface{}, 0, len(order))
	caseMessages := make([]interface{}, 0, len(order))
	scores := make([]interface{}, 0, len(order))
	times := make([]interface{}, 0, len(order))
	memories := make([]interface{}, 0, len(order))

	for _, group := range order {
		cases := groups[group]

		names := make([]interface{}, 0, len(cases))
		statesOfCase := make([]interface{}, 0, len(cases))
		messagesOfCase := make([]interface{}, 0, len(cases))
		scoresOfCase := make([]interface{}, 0, len(cases))
		timesOfCase := make([]interface{}, 0, len(cases))
		memoriesOfCase := make([]interface{}, 0, len(cases))

		for _, item := range cases {
			names = append(names, filepath.Base(item.InputFile))
			statesOfCase = append(statesOfCase, int(item.Result))
			messagesOfCase = append(messagesOfCase, item.Message)
			scoresOfCase = append(scoresOfCase, item.Score)
			timesOfCase = append(timesOfCase, item.TimeUsed)
			memoriesOfCase = append(memoriesOfCase, item.MemoryUsed)
		}

		inputFiles = append(inputFiles, names)
		results = append(results, statesOfCase)
		caseMessages = append(caseMessages, messagesOfCase)
		scores = append(scores, scoresOfCase)
		times = append(times, timesOfCase)
		memories = append(memories, memoriesOfCase)
	}

	setTaskEntry(entry, fieldInputFiles, taskIndex, inputFiles)
	setTaskEntry(entry, fieldResult, taskIndex, results)
	setTaskEntry(entry, fieldMessage, taskIndex, caseMessages)
	setTaskEntry(entry, fieldScore, taskIndex, scores)
	setTaskEntry(entry, fieldTimeUsed, taskIndex, times)
	setTaskEntry(entry, fieldMemoryUsed, taskIndex, memories)

	now := time.Now()
	entry[fieldJudgingDate] = julianDay(now)
	entry[fieldJudgingTime] = millisecondsSinceMidnight(now)
	entry[fieldJudgingSpec] = qtLocalTime
}

// setTaskEntry puts the result of a task into the list of the results of a
// contestant.
func setTaskEntry(entry map[string]interface{}, field string, taskIndex int, value []interface{}) {
	list := entry[field].([][]interface{})
	if taskIndex < 0 || taskIndex >= len(list) {
		return
	}
	list[taskIndex] = value
	entry[field] = list
}

// julianDay returns the day of the date as a number, the same way
// QDate::toJulianDay does.
func julianDay(moment time.Time) int {
	return daysFromCivil(moment.Year(), int(moment.Month()), moment.Day()) + 2440588
}

// millisecondsSinceMidnight returns the time of the day in milliseconds, the
// same way QTime::msecsSinceStartOfDay does.
func millisecondsSinceMidnight(moment time.Time) int {
	hour, minute, second := moment.Clock()
	return hour*3600000 + minute*60000 + second*1000 + moment.Nanosecond()/1e6
}

// daysFromCivil returns the number of days between the 1st of January 1970
// and the given date.
func daysFromCivil(year, month, day int) int {
	if month <= 2 {
		year--
	}
	era := year / 400
	if year < 0 {
		era = (year - 399) / 400
	}
	yearOfEra := year - era*400
	shifted := month - 3
	if month <= 2 {
		shifted = month + 9
	}
	dayOfYear := (153*shifted+2)/5 + day - 1
	dayOfEra := yearOfEra*365 + yearOfEra/4 - yearOfEra/100 + dayOfYear
	return era*146097 + dayOfEra - 719468
}
