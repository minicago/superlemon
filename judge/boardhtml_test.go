package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// boardContestFile is a LemonLime contest file with two tasks, two test
// points per task and four contestants, one for every state that the board
// has to show.
const boardContestFile = `{
  "version": "1.0",
  "contestTitle": "Board Contest",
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
          "inputFiles": [ "A/1.in", "A/2.in" ],
          "outputFiles": [ "A/1.out", "A/2.out" ]
        }
      ]
    },
    {
      "problemTitle": "Sum of digits",
      "sourceFileName": "B",
      "inputFileName": "B.in",
      "outputFileName": "B.out",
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
          "inputFiles": [ "B/1.in" ],
          "outputFiles": [ "B/1.out" ]
        }
      ]
    }
  ],
  "contestants": [
    {
      "contestantName": "alice",
      "checkJudged": [ true, true ],
      "compileMesaage": [ "", "" ],
      "compileState": [ 0, 1 ],
      "sourceFile": [ "A.cpp", "" ],
      "inputFiles": [ [ [ "A/1.in", "A/2.in" ] ], [] ],
      "message": [ [ [ "", "" ] ], [] ],
      "score": [ [ [ 100, 100 ] ], [] ],
      "timeUsed": [ [ [ 15, 30 ] ], [] ],
      "memoryUsed": [ [ [ 5164, 5156 ] ], [] ],
      "result": [ [ [ 0, 0 ] ], [] ],
      "judgingTime_date": 0,
      "judgingTime_time": 0,
      "judgingTime_timespec": 0
    },
    {
      "contestantName": "bob",
      "checkJudged": [ true, true ],
      "compileMesaage": [ "", "" ],
      "compileState": [ 0, 1 ],
      "sourceFile": [ "A.cpp", "" ],
      "inputFiles": [ [ [ "A/1.in", "A/2.in" ] ], [] ],
      "message": [ [ [ "Read -1 but expect 3", "" ] ], [] ],
      "score": [ [ [ 0, 100 ] ], [] ],
      "timeUsed": [ [ [ 15, 30 ] ], [] ],
      "memoryUsed": [ [ [ 5164, 5156 ] ], [] ],
      "result": [ [ [ 1, 0 ] ], [] ],
      "judgingTime_date": 0,
      "judgingTime_time": 0,
      "judgingTime_timespec": 0
    },
    {
      "contestantName": "carol",
      "checkJudged": [ false, false ],
      "compileMesaage": [ "", "" ],
      "compileState": [ 0, 0 ],
      "sourceFile": [ "", "" ],
      "inputFiles": [ [], [] ],
      "message": [ [], [] ],
      "score": [ [], [] ],
      "timeUsed": [ [], [] ],
      "memoryUsed": [ [], [] ],
      "result": [ [], [] ],
      "judgingTime_date": 0,
      "judgingTime_time": 0,
      "judgingTime_timespec": 0
    },
    {
      "contestantName": "dave",
      "checkJudged": [ true, true ],
      "compileMesaage": [ "error: expected ';'", "" ],
      "compileState": [ 2, 1 ],
      "sourceFile": [ "A.cpp", "" ],
      "inputFiles": [ [], [] ],
      "message": [ [], [] ],
      "score": [ [], [] ],
      "timeUsed": [ [], [] ],
      "memoryUsed": [ [], [] ],
      "result": [ [], [] ],
      "judgingTime_date": 0,
      "judgingTime_time": 0,
      "judgingTime_timespec": 0
    }
  ]
}
`

// writeBoardContestFile writes the contest file of the tests into a
// temporary directory and returns its path.
func writeBoardContestFile(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "contest.cdf")
	if err := os.WriteFile(path, []byte(boardContestFile), 0o644); err != nil {
		t.Fatalf("cannot write the contest file: %v", err)
	}
	return path
}

// boardHTMLOf builds the board of the contest file of the tests.
func boardHTMLOf(t *testing.T) string {
	t.Helper()
	path := writeBoardContestFile(t)
	contest, err := LoadContestFile(path)
	if err != nil {
		t.Fatalf("cannot read the contest file: %v", err)
	}
	html, err := BoardHTML(contest, path)
	if err != nil {
		t.Fatalf("cannot build the board: %v", err)
	}
	return html
}

// TestBoardHTMLShowsEveryTestPoint checks that the board shows the result of
// every test point of every task, the way the exported results of Lemon do.
func TestBoardHTMLShowsEveryTestPoint(t *testing.T) {
	html := boardHTMLOf(t)

	wanted := []string{
		// The header of the table of the test points.
		"<th class=\"td-0\" scope=\"col\">Test Case</th>",
		"<th class=\"td-0\" scope=\"col\">Input File</th>",
		"<th class=\"td-0\" scope=\"col\">Result</th>",
		"<th class=\"td-0\" scope=\"col\">Time Used</th>",
		"<th class=\"td-0\" scope=\"col\">Memory Used</th>",
		"<th class=\"td-0\" scope=\"col\">Score</th>",
		// The test points of alice.
		"<td class=\"td-0\">A/1.in</td>",
		"<td class=\"td-0\">A/2.in</td>",
		"<td class=\"result0 td-0\">Correct Answer</td>",
		"<td class=\"td-0\">0.015 s</td>",
		"<td class=\"td-0\">0.005 MiB</td>",
		"<td class=\"full-score td-0\" rowspan=\"2\"><span class=\"c\">100</span> / 100</td>",
		// The wrong answer of bob.
		"<td class=\"result1 td-0\">Wrong Answer",
		"data-message=\"Read -1 but expect 3\"",
		"<td class=\"zero-score td-0\" rowspan=\"2\"><span class=\"c\">0</span> / 100</td>",
		// The test case column of the table.
		"<td class=\"td-0\" rowspan=\"2\">#1</td>",
	}

	for _, text := range wanted {
		if !strings.Contains(html, text) {
			t.Errorf("the board does not contain %q", text)
		}
	}
}

// TestBoardHTMLRanksLikeLemon checks that the ranking and the anchors of the
// board are the ones of the exported results of Lemon.
func TestBoardHTMLRanksLikeLemon(t *testing.T) {
	html := boardHTMLOf(t)

	// Lemon sorts the contestants by the name, so alice is the first one and
	// dave is the last one.
	wanted := []string{
		"<td class=\"td-0\"><a href=\"#c0\" class=\"a-0\">alice</a></td>",
		"<td class=\"td-0\"><a href=\"#c1\" class=\"a-0\">bob</a></td>",
		"<td class=\"td-0\"><a href=\"#c2\" class=\"a-0\">carol</a></td>",
		"<td class=\"td-0\"><a href=\"#c3\" class=\"a-0\">dave</a></td>",
		// The details of the contestants are in the order of the file.
		"<a name=\"c0\"><hr></a><span class=\"d\">Contestant: alice</span>",
		"<a name=\"c1\"><hr></a><span class=\"d\">Contestant: bob</span>",
		"<a name=\"c2\"><hr></a><span class=\"d\">Contestant: carol</span>",
		"<a name=\"c3\"><hr></a><span class=\"d\">Contestant: dave</span>",
		// The task of the details has its own anchor.
		"<div id=\"c0p0\">",
		"<div id=\"c0p1\">",
		"<a href=\"#c0p0\" class=\"a-0\">100</a>",
	}

	for _, text := range wanted {
		if !strings.Contains(html, text) {
			t.Errorf("the board does not contain %q", text)
		}
	}
}

// TestBoardHTMLRanksByScore checks that the contestants with the same score
// share a rank and that the ranks follow the score.
func TestBoardHTMLRanksByScore(t *testing.T) {
	html := boardHTMLOf(t)

	wanted := []string{
		// alice has 100 points, bob and dave have 0 points and carol has
		// none, because her tasks were not judged at all. Bob and dave
		// share the second rank and carol is the last one.
		"<td class=\"td-0\">1</td><td class=\"td-0\"><a href=\"#c0\" class=\"a-0\">alice</a></td>",
		"<td class=\"td-0\">2</td><td class=\"td-0\"><a href=\"#c1\" class=\"a-0\">bob</a></td>",
		"<td class=\"td-0\">2</td><td class=\"td-0\"><a href=\"#c3\" class=\"a-0\">dave</a></td>",
		"<td class=\"td-0\">4</td><td class=\"td-0\"><a href=\"#c2\" class=\"a-0\">carol</a></td>",
	}

	for _, text := range wanted {
		if !strings.Contains(html, text) {
			t.Errorf("the board does not contain %q", text)
		}
	}
}

// TestBoardHTMLShowsTheStatesOfTheTasks checks the texts that Lemon shows
// for a task that was not judged, that was not submitted and that did not
// compile.
func TestBoardHTMLShowsTheStatesOfTheTasks(t *testing.T) {
	html := boardHTMLOf(t)

	wanted := []string{
		// The task that was not submitted counts as 0 points.
		"&nbsp;&nbsp;Cannot find valid source file",
		// The task that was not judged at all.
		"&nbsp;&nbsp;Not judged",
		// The program that did not compile.
		"&nbsp;&nbsp;Source file: A.cpp<br>&nbsp;&nbsp;Compile error",
		"<code>error: expected &#39;;&#39;</code>",
	}

	for _, text := range wanted {
		if !strings.Contains(html, text) {
			t.Errorf("the board does not contain %q", text)
		}
	}
}

// TestBoardHTMLShowsTheScoreOfTheTasks checks that the score of a task that
// was not submitted is 0 points and not "Invalid".
func TestBoardHTMLShowsTheScoreOfTheTasks(t *testing.T) {
	path := writeBoardContestFile(t)
	contest, err := LoadContestFile(path)
	if err != nil {
		t.Fatalf("cannot read the contest file: %v", err)
	}

	// The tasks that the contestants did not submit are stored as judged
	// tasks with 0 points.
	if _, err := NormalizeContestFile(path, contest); err != nil {
		t.Fatalf("cannot normalize the contest file: %v", err)
	}

	html, err := BoardHTML(contest, path)
	if err != nil {
		t.Fatalf("cannot build the board: %v", err)
	}

	// alice submitted the first task only, so the second one is worth 0
	// points and the total is 100 points.
	wanted := []string{
		"<td class=\"td-3\" style=\"background: hsl(0,0%,75%);\"><a href=\"#c0p1\" class=\"a-0\">0</a></td>",
		"<td class=\"td-2\" style=\"background: hsl(120,30%,79.2372%); border: 2px solid hsl(120,30%,59.2372%);\">100</td>",
	}

	for _, text := range wanted {
		if !strings.Contains(html, text) {
			t.Errorf("the board does not contain %q", text)
		}
	}
}

// TestBoardHTMLEscapesTheText checks that the text of the board cannot break
// the page.
func TestBoardHTMLEscapesTheText(t *testing.T) {
	path := filepath.Join(t.TempDir(), "contest.cdf")
	source := strings.Replace(boardContestFile, "A + B", "<img src=x onerror=alert(1)>", 1)
	if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
		t.Fatalf("cannot write the contest file: %v", err)
	}

	contest, err := LoadContestFile(path)
	if err != nil {
		t.Fatalf("cannot read the contest file: %v", err)
	}
	html, err := BoardHTML(contest, path)
	if err != nil {
		t.Fatalf("cannot build the board: %v", err)
	}

	if strings.Contains(html, "<img") {
		t.Error("the board contains an image tag")
	}
	if !strings.Contains(html, "&lt;img src=x onerror=alert(1)&gt;") {
		t.Error("the board does not escape the title of the task")
	}
}
