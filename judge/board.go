package main

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strconv"
)

// This file builds the leaderboard of a contest out of the Lemon contest
// file.
//
// The scores are computed with the same rules that the Lemon GUI uses, so
// that the ranking of the server and the ranking of the Lemon GUI are the
// same:
//   - the score of a task is the sum of the lowest score of every test case
//   - the total score of a contestant is -1 while one of the tasks is not
//     judged, otherwise it is the sum of the scores of the tasks
//   - the time of a contestant is the sum of the times of all test cases
//
// The contestants are ranked by the total score and by the name, and the
// contestants with the same score share a rank. This is the ranking of
// rankContestants() of the export utility of Lemon.

// BoardProblem describes one task of the leaderboard.
type BoardProblem struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	FullScore int    `json:"fullScore"`
	TaskType  string `json:"taskType"`
	// FullScores holds the score of every test case of the task. A test
	// case can hold more than one input file and every input file is a
	// test point.
	FullScores []int `json:"fullScores"`
}

// BoardTestCase is the result of one test point of a task.
type BoardTestCase struct {
	Index      int    `json:"index"`
	InputFile  string `json:"inputFile"`
	Result     int    `json:"result"`
	ResultName string `json:"resultName"`
	Message    string `json:"message"`
	Score      int    `json:"score"`
	TimeUsed   int    `json:"timeUsed"`
	MemoryUsed int    `json:"memoryUsed"`
}

// BoardTestCaseGroup is a test case of a task with all of its test points.
type BoardTestCaseGroup struct {
	Index     int `json:"index"`
	FullScore int `json:"fullScore"`
	// Score is the lowest score of the test points of the test case.
	Score int `json:"score"`
	// ScoreClass is the class of the score cell of the exported results.
	ScoreClass string `json:"scoreClass"`
	// Dependency is the state of the subtask dependence of the test case.
	// It is empty when the test case does not depend on the other ones.
	Dependency string          `json:"dependency"`
	Cases      []BoardTestCase `json:"cases"`
}

// BoardTask is the result of a contestant for one task.
type BoardTask struct {
	ID               string               `json:"id"`
	Title            string               `json:"title"`
	TaskType         string               `json:"taskType"`
	Score            int                  `json:"score"`
	FullScore        int                  `json:"fullScore"`
	Judged           bool                 `json:"judged"`
	Submitted        bool                 `json:"submitted"`
	State            string               `json:"state"`
	CompileState     int                  `json:"compileState"`
	CompileStateName string               `json:"compileStateName"`
	Result           int                  `json:"result"`
	ResultName       string               `json:"resultName"`
	Message          string               `json:"message"`
	TimeUsed         int                  `json:"timeUsed"`
	MemoryUsed       int                  `json:"memoryUsed"`
	SourceFile       string               `json:"sourceFile"`
	CompileMessage   string               `json:"compileMessage"`
	TestCases        []BoardTestCaseGroup `json:"testCases"`
}

// BoardContestant is one row of the leaderboard.
type BoardContestant struct {
	Name string `json:"name"`
	// Index is the position of the contestant in the list of Lemon, which
	// is sorted by the name. The anchors of the exported results use it.
	Index    int         `json:"index"`
	Rank     int         `json:"rank"`
	Score    int         `json:"score"`
	TimeUsed int         `json:"timeUsed"`
	Tasks    []BoardTask `json:"tasks"`
}

// Board is the whole leaderboard.
type Board struct {
	Title       string            `json:"title"`
	File        string            `json:"file"`
	FullScore   int               `json:"fullScore"`
	Problems    []BoardProblem    `json:"problems"`
	Contestants []BoardContestant `json:"contestants"`
}

// BuildBoard reads the contestants of a Lemon contest file and builds the
// leaderboard of the contest.
func BuildBoard(contest *Contest, path string) (*Board, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("cannot read %s: %w", path, err)
	}
	if len(data) == 0 || (data[0] != '{' && data[0] != '[') {
		return nil, fmt.Errorf("%s is not a LemonLime contest file", path)
	}

	var root map[string]interface{}
	if err := json.Unmarshal(data, &root); err != nil {
		return nil, fmt.Errorf("cannot parse %s: %w", path, err)
	}

	board := &Board{
		Title:       contest.Title,
		File:        path,
		Problems:    make([]BoardProblem, 0, len(contest.Problems)),
		Contestants: []BoardContestant{},
	}

	for _, problem := range contest.Problems {
		fullScores := make([]int, 0, len(problem.TestCases))
		for _, testCase := range problem.TestCases {
			fullScores = append(fullScores, testCase.FullScore)
		}

		board.Problems = append(board.Problems, BoardProblem{
			ID:         problem.ID,
			Title:      problem.Title,
			FullScore:  fullScoreOf(problem),
			TaskType:   problem.TaskType,
			FullScores: fullScores,
		})
		board.FullScore += fullScoreOf(problem)
	}

	contestants := contestantsOf(root)
	names := make([]string, 0, len(contestants))
	for name := range contestants {
		names = append(names, name)
	}
	// Lemon keeps its contestants in a map that is sorted by the name, so
	// the position of a contestant is the position of its name.
	sort.Strings(names)

	for index, name := range names {
		contestant := boardContestantOf(contestants[name], board.Problems)
		contestant.Index = index
		board.Contestants = append(board.Contestants, contestant)
	}

	// The ranking is by the score and by the name, the same way
	// rankContestants() of Lemon does it.
	ranking := make([]BoardContestant, len(board.Contestants))
	copy(ranking, board.Contestants)
	sort.SliceStable(ranking, func(i, j int) bool {
		left, right := ranking[i], ranking[j]
		if left.Score != right.Score {
			return left.Score > right.Score
		}
		return left.Name < right.Name
	})

	for index := range ranking {
		ranking[index].Rank = index + 1
		if index > 0 && ranking[index].Score == ranking[index-1].Score {
			ranking[index].Rank = ranking[index-1].Rank
		}
	}

	board.Contestants = ranking

	return board, nil
}

// boardContestantOf builds the row of the leaderboard for one contestant.
func boardContestantOf(entry map[string]interface{}, problems []BoardProblem) BoardContestant {
	contestant := BoardContestant{
		Name:  stringOf(entry, fieldContestantName),
		Score: 0,
		Tasks: make([]BoardTask, 0, len(problems)),
	}

	allJudged := true
	for index, problem := range problems {
		task := boardTaskOf(entry, index, problem)
		contestant.Tasks = append(contestant.Tasks, task)

		if task.Judged {
			contestant.Score += task.Score
		} else {
			allJudged = false
		}
		contestant.TimeUsed += task.TimeUsed
	}

	if !allJudged {
		// Lemon shows the total score of a contestant with an unjudged task
		// as -1.
		contestant.Score = -1
		// The total time is -1 as well, the same way
		// Contestant::getTotalUsedTime() does it.
		contestant.TimeUsed = -1
	}

	return contestant
}

// boardTaskOf builds the result of a contestant for one task.
func boardTaskOf(entry map[string]interface{}, index int, problem BoardProblem) BoardTask {
	judged, _ := taskValue(entry, fieldCheckJudged, index).(bool)
	compileState := toInt(taskValue(entry, fieldCompileState, index))
	sourceFile, _ := taskValue(entry, fieldSourceFile, index).(string)

	task := BoardTask{
		ID:               problem.ID,
		Title:            problem.Title,
		TaskType:         problem.TaskType,
		FullScore:        problem.FullScore,
		Judged:           judged,
		Submitted:        sourceFile != "",
		State:            "pending",
		CompileState:     compileState,
		CompileStateName: CompileState(compileState).String(),
		Result:           -1,
		SourceFile:       sourceFile,
		TestCases:        []BoardTestCaseGroup{},
	}

	if !judged {
		task.Score = -1
		return task
	}

	scoreGroups := groupsOf(taskValue(entry, fieldScore, index))
	task.Score = taskScoreOf(scoreGroups, judged)
	task.TimeUsed = timeOf(groupsOf(taskValue(entry, fieldTimeUsed, index)))
	task.MemoryUsed = memoryOf(groupsOf(taskValue(entry, fieldMemoryUsed, index)))
	task.TestCases = testCaseGroupsOf(entry, index, problem)

	if !task.Submitted && compileState == int(NoValidSourceFile) {
		// The contestant did not submit the task, it counts as 0 points.
		task.State = "not-submitted"
		task.ResultName = ""
		return task
	}

	if compileState != int(CompileSuccessfully) {
		// The program did not compile, so there is no result of a test case.
		task.State = "compile-error"
		task.Result = -1
		task.ResultName = task.CompileStateName
		compileMessage, _ := taskValue(entry, fieldCompileMessage, index).(string)
		task.CompileMessage = compileMessage
		task.Message = compileMessage
		return task
	}

	result, message := resultOf(groupsOf(taskValue(entry, fieldResult, index)),
		groupsOf(taskValue(entry, fieldMessage, index)))
	task.Result = result
	if result >= 0 {
		task.ResultName = ResultState(result).DisplayName()
	}
	task.Message = message
	task.State = "judged"

	return task
}

// testCaseGroupsOf reads the test cases of one task of a contestant.
//
// The results of a task are stored as a list of test cases and every test
// case holds one entry per test point, so the nesting is task, test case,
// test point.
func testCaseGroupsOf(entry map[string]interface{}, index int, problem BoardProblem) []BoardTestCaseGroup {
	inputGroups := groupsOf(taskValue(entry, fieldInputFiles, index))
	resultGroups := groupsOf(taskValue(entry, fieldResult, index))
	messageGroups := groupsOf(taskValue(entry, fieldMessage, index))
	scoreGroups := groupsOf(taskValue(entry, fieldScore, index))
	timeGroups := groupsOf(taskValue(entry, fieldTimeUsed, index))
	memoryGroups := groupsOf(taskValue(entry, fieldMemoryUsed, index))

	groups := make([]BoardTestCaseGroup, 0, len(inputGroups))
	for groupIndex, group := range inputGroups {
		files := stringListOf(group)
		scores := intListOf(scoreGroups, groupIndex)

		fullScore := 0
		if groupIndex < len(problem.FullScores) {
			fullScore = problem.FullScores[groupIndex]
		}

		item := BoardTestCaseGroup{
			Index:     groupIndex + 1,
			FullScore: fullScore,
			Cases:     make([]BoardTestCase, 0, len(files)),
		}

		for position, file := range files {
			state := intAt(resultGroups, groupIndex, position)
			caseItem := BoardTestCase{
				Index:      position + 1,
				InputFile:  file,
				Result:     state,
				ResultName: ResultState(state).DisplayName(),
				Message:    stringAt(messageGroups, groupIndex, position),
				Score:      intAt(scoreGroups, groupIndex, position),
				TimeUsed:   intAt(timeGroups, groupIndex, position),
				MemoryUsed: intAt(memoryGroups, groupIndex, position),
			}
			item.Cases = append(item.Cases, caseItem)
		}

		// The score of a test case is the lowest score of its test points.
		lowest := 0
		count := len(scores)
		if count > len(files) {
			count = len(files)
		}
		if count > 0 {
			lowest = scores[0]
			for _, score := range scores[1:count] {
				if score < lowest {
					lowest = score
				}
			}
		}
		item.Score = lowest

		item.ScoreClass = "zero-score"
		if lowest >= fullScore {
			item.ScoreClass = "full-score"
		} else if lowest > 0 {
			item.ScoreClass = "partial-score"
		}

		if len(scores) != len(files) && len(scores) > 0 {
			// The last score of a test case that depends on the other test
			// cases holds the state of the dependence.
			item.Dependency = statusRankingText(scores[len(scores)-1])
		}

		groups = append(groups, item)
	}

	return groups
}

// maxDependValue is the value that Lemon uses for a test case that does not
// depend on the other test cases.
const maxDependValue = 1000000

// statusRankingText is the text that Lemon shows for the state of the
// subtask dependence of a test case.
func statusRankingText(ratio int) string {
	if ratio >= maxDependValue {
		return "Pure"
	}
	if ratio < 0 {
		return "Lost"
	}
	return strconv.FormatFloat(100.0*float64(ratio)/maxDependValue, 'f', 3, 64) + "%"
}

// taskScoreOf computes the score of a task, the same way
// Contestant::getTaskScore does.
func taskScoreOf(groups []interface{}, judged bool) int {
	if !judged {
		return -1
	}

	total := 0
	for _, group := range groups {
		values, ok := group.([]interface{})
		if !ok {
			continue
		}

		lowest := 1000000000
		for _, value := range values {
			number := toInt(value)
			if number >= 0 && number < lowest {
				lowest = number
			}
		}
		if lowest == 1000000000 {
			lowest = 0
		}
		total += lowest
	}

	return total
}

// timeOf sums the times of the test cases of a task.
func timeOf(groups []interface{}) int {
	total := 0
	for _, group := range groups {
		values, ok := group.([]interface{})
		if !ok {
			continue
		}
		for _, value := range values {
			if number := toInt(value); number >= 0 {
				total += number
			}
		}
	}
	return total
}

// memoryOf returns the largest memory that the test cases of a task used.
func memoryOf(groups []interface{}) int {
	largest := 0
	for _, group := range groups {
		values, ok := group.([]interface{})
		if !ok {
			continue
		}
		for _, value := range values {
			if number := toInt(value); number > largest {
				largest = number
			}
		}
	}
	return largest
}

// resultOf returns the result of a task and its message. The result of the
// task is the first result that is not a correct answer.
func resultOf(groups []interface{}, messages []interface{}) (int, string) {
	result := int(CorrectAnswer)
	found := false
	message := ""

	for index, group := range groups {
		values, ok := group.([]interface{})
		if !ok {
			continue
		}
		for position, value := range values {
			state := toInt(value)
			if !found {
				result = state
				found = true
			} else if result == int(CorrectAnswer) && state != int(CorrectAnswer) {
				result = state
			}
			if text := messageOf(messages, index, position); text != "" && message == "" {
				message = text
			}
		}
	}

	return result, message
}

// messageOf returns the message of one test case of a task.
func messageOf(groups []interface{}, group, position int) string {
	if group < 0 || group >= len(groups) {
		return ""
	}
	values, ok := groups[group].([]interface{})
	if !ok || position < 0 || position >= len(values) {
		return ""
	}
	text, _ := values[position].(string)
	return text
}

// fullScoreOf returns the score of a task, the sum of the scores of its test
// cases, the same way Task::getTotalScore does.
func fullScoreOf(problem *Problem) int {
	total := 0
	for _, testCase := range problem.TestCases {
		total += testCase.FullScore
	}
	return total
}

// taskValue returns the value of a field of one task of a contestant.
func taskValue(entry map[string]interface{}, field string, index int) interface{} {
	list, ok := entry[field].([]interface{})
	if !ok || index < 0 || index >= len(list) {
		return nil
	}
	return list[index]
}

// groupsOf returns the test cases of a task.
func groupsOf(value interface{}) []interface{} {
	groups, _ := value.([]interface{})
	return groups
}

// stringListOf returns the entries of one test case of a task.
func stringListOf(group interface{}) []string {
	values, ok := group.([]interface{})
	if !ok {
		return nil
	}
	list := make([]string, 0, len(values))
	for _, value := range values {
		text, _ := value.(string)
		list = append(list, text)
	}
	return list
}

// intListOf returns the entries of one test case of a task.
func intListOf(groups []interface{}, group int) []int {
	if group < 0 || group >= len(groups) {
		return nil
	}
	values, ok := groups[group].([]interface{})
	if !ok {
		return nil
	}
	list := make([]int, 0, len(values))
	for _, value := range values {
		list = append(list, toInt(value))
	}
	return list
}

// intAt returns one entry of one test case of a task. A missing entry is -1,
// the value that Lemon uses for a test point that was not judged.
func intAt(groups []interface{}, group, position int) int {
	if group < 0 || group >= len(groups) {
		return -1
	}
	values, ok := groups[group].([]interface{})
	if !ok || position < 0 || position >= len(values) {
		return -1
	}
	return toInt(values[position])
}

// stringAt returns one entry of one test case of a task.
func stringAt(groups []interface{}, group, position int) string {
	if group < 0 || group >= len(groups) {
		return ""
	}
	values, ok := groups[group].([]interface{})
	if !ok || position < 0 || position >= len(values) {
		return ""
	}
	text, _ := values[position].(string)
	return text
}

// stringOf returns a string field of a contestant.
func stringOf(entry map[string]interface{}, field string) string {
	value, _ := entry[field].(string)
	return value
}
