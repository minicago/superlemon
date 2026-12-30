package main

import (
	"fmt"
	"strings"
)

// This file renders the leaderboard of a contest in the HTML format of the
// results that Lemon exports.
//
// vendor/LemonLime/src/component/exportutil/exportutil.cpp is the
// reference. The structure of the HTML and the texts are the same, so the
// board of the server and the file that Lemon exports look the same.
//
// The script at the end of the exported file adds the classes and the styles
// of the details to the tables. Here the same classes and styles are written
// into the HTML directly, so that the result does not depend on a script.

// BoardHTML renders the leaderboard of the contest as a whole HTML document,
// the same way the export utility of Lemon does.
func BoardHTML(contest *Contest, path string) (string, error) {
	board, err := BuildBoard(contest, path)
	if err != nil {
		return "", err
	}
	return boardHTMLDocument(contest, board), nil
}

// BoardHTMLBody renders the leaderboard of the contest as the body of the
// exported results, without the head of the document.
func BoardHTMLBody(contest *Contest, path string) (string, error) {
	board, err := BuildBoard(contest, path)
	if err != nil {
		return "", err
	}
	return boardHTMLHead(contest, board) + boardHTMLDetails(contest, board), nil
}

// boardHTMLDocument puts the leaderboard into an HTML document.
func boardHTMLDocument(contest *Contest, board *Board) string {
	var b strings.Builder

	b.WriteString("<html><head>")
	b.WriteString("<meta http-equiv=\"Content-Type\" content=\"text/html; charset=utf-8\" />")
	b.WriteString("<style type=\"text/css\">")
	b.WriteString(lemonStyles())
	b.WriteString("</style>")
	b.WriteString("<title>" + escapeHTML(contest.Title) + " : Contest Result</title>")
	b.WriteString("</head><body>")
	b.WriteString(boardHTMLHead(contest, board))
	b.WriteString(boardHTMLDetails(contest, board))
	b.WriteString("</body></html>")

	return b.String()
}

// lemonStyles is the style sheet of the exported results.
func lemonStyles() string {
	var b strings.Builder

	b.WriteString("th, td {padding-left: 1em; padding-right: 1em; white-space: nowrap; ")
	b.WriteString("text-align: center; verticle-align: middle;}")
	b.WriteString(".td-0 {border-style: none solid solid none; border-width: 1px 3px; border-color: #ccc;}")
	b.WriteString(".th-0 {border-style: none solid solid none; border-width: 3px 3px; border-color: #000;}")
	b.WriteString(".th-1 {border-style: none solid solid none; border-width: 3px 2px; border-color: #000;}")
	b.WriteString(".a-0 {color: black; text-decoration: none;} .c {font-weight: bold; font-size: large;}")
	b.WriteString(".td-2 {border-radius: 5px; font-weight: bold;}")
	b.WriteString(".td-3 {border-radius: 5px;}")
	b.WriteString(".full-score {background: rgb(192, 255, 192)}")
	b.WriteString(".partial-score {background: rgb(192, 255, 255)}")
	b.WriteString(".zero-score {background: rgb(255, 192, 192)}")

	for state := CorrectAnswer; state <= OutputLimitExceeded; state++ {
		style := state.Style()
		b.WriteString(fmt.Sprintf(".result%d {color: %s;background: %s;}", int(state), style.ForeColor, style.BackColor))
	}

	return b.String()
}

// boardHTMLHead renders the table of the ranking.
func boardHTMLHead(contest *Contest, board *Board) string {
	var b strings.Builder

	b.WriteString("<p><span class=\"d\">")
	b.WriteString("<a name=\"top\"></a>")
	b.WriteString(escapeHTML(contest.Title) + " : Rank List")
	b.WriteString("</span></p>")
	b.WriteString("<p>Click names or task scores to jump to details. Judged By LemonLime</p>")
	b.WriteString("<p><table cellpadding=\"1\" style=\"border-style: solid;\"><tr>")
	b.WriteString("<th class=\"th-0\" scope=\"col\">Rank</th>")
	b.WriteString("<th class=\"th-0\" scope=\"col\">Name</th>")
	b.WriteString("<th class=\"th-1\" scope=\"col\">Total Score</th>")
	for _, problem := range board.Problems {
		b.WriteString("<th class=\"th-1\" scope=\"col\">" + escapeHTML(problem.Title) + "</th>")
	}
	b.WriteString("</tr>")

	for _, contestant := range board.Contestants {
		b.WriteString("<tr>")
		b.WriteString(fmt.Sprintf("<td class=\"td-0\">%d</td>", contestant.Rank))
		b.WriteString(fmt.Sprintf("<td class=\"td-0\"><a href=\"#c%d\" class=\"a-0\">%s</a></td>",
			contestant.Index, escapeHTML(contestant.Name)))

		if contestant.Score >= 0 {
			color := colorGrand(ratioOf(contestant.Score, board.FullScore))
			b.WriteString(fmt.Sprintf(
				"<td class=\"td-2\" style=\"background: hsl(%s); border: 2px solid hsl(%s);\">%d</td>",
				color.String(), color.Darker(20), contestant.Score))
		} else {
			b.WriteString("<td class=\"td-2\">Invalid</td>")
		}

		for index, task := range contestant.Tasks {
			if task.Score != -1 {
				color := colorPer(ratioOf(task.Score, task.FullScore))
				if task.TaskType != taskTypeAnswersOnly && task.CompileState != int(CompileSuccessfully) {
					if task.CompileState == int(NoValidSourceFile) {
						color = lemonTheme.NoFile
					} else {
						color = lemonTheme.CompileErr
					}
				}
				b.WriteString(fmt.Sprintf(
					"<td class=\"td-3\" style=\"background: hsl(%s);\"><a href=\"#c%dp%d\" class=\"a-0\">%d</a></td>",
					color.String(), contestant.Index, index, task.Score))
			} else {
				b.WriteString(fmt.Sprintf(
					"<td class=\"td-3\"><a href=\"#c%dp%d\" class=\"a-0\">Invalid</a></td>",
					contestant.Index, index))
			}
		}

		b.WriteString("</tr>")
	}

	b.WriteString("</table></p>")

	return b.String()
}

// boardHTMLDetails renders the details of every contestant.
//
// The details are in the order of the contestants of the file, the same way
// Lemon writes them, so that the anchors of the table of the ranking point
// to the right block.
func boardHTMLDetails(contest *Contest, board *Board) string {
	var b strings.Builder

	contestants := make([]BoardContestant, len(board.Contestants))
	copy(contestants, board.Contestants)
	for index := 1; index < len(contestants); index++ {
		current := contestants[index]
		position := index
		for position > 0 && contestants[position-1].Index > current.Index {
			contestants[position] = contestants[position-1]
			position--
		}
		contestants[position] = current
	}

	for _, contestant := range contestants {
		b.WriteString(fmt.Sprintf("<a name=\"c%d\"><hr></a>", contestant.Index))
		b.WriteString("<span class=\"d\">")
		b.WriteString("Contestant: " + escapeHTML(contestant.Name))
		b.WriteString("</span>")
		b.WriteString(contestantHTML(contestant))
	}

	return b.String()
}

// contestantHTML renders the details of one contestant, the same way
// getContestantHtmlCode() of Lemon does.
func contestantHTML(contestant BoardContestant) string {
	var b strings.Builder

	for index, task := range contestant.Tasks {
		b.WriteString(fmt.Sprintf("<div id=\"c%dp%d\"><p><span style=\"font-weight: bold; font-size: large;\">",
			contestant.Index, index))
		b.WriteString("Task " + escapeHTML(task.Title))
		b.WriteString("</span><br>")

		if !task.Judged {
			b.WriteString("&nbsp;&nbsp;Not judged</p></div>")
			continue
		}

		if task.TaskType != taskTypeAnswersOnly {
			if task.CompileState != int(CompileSuccessfully) {
				switch CompileState(task.CompileState) {
				case NoValidGraderFile, NoValidSourceFile, CompileTimeLimitExceeded,
					InvalidCompiler, CompileError:
					if task.CompileState == int(CompileTimeLimitExceeded) ||
						task.CompileState == int(CompileError) {
						b.WriteString("&nbsp;&nbsp;Source file: " + escapeHTML(task.SourceFile) + "<br>")
					}
					b.WriteString("&nbsp;&nbsp;" + escapeHTML(CompileState(task.CompileState).DisplayText()))
					if task.CompileState == int(CompileError) && task.CompileMessage != "" {
						b.WriteString(compileMessageHTML(task.CompileMessage))
					}
					b.WriteString("</p></div>")
				}
				continue
			}

			b.WriteString("&nbsp;&nbsp;Source file: " + escapeHTML(task.SourceFile))
		}

		b.WriteString(taskTableHTML(task))
		b.WriteString("</table><br></p></div>")
	}

	b.WriteString("<p><a href=\"#top\">Return to top</a></p>")

	return b.String()
}

// compileMessageHTML renders the message of a program that did not compile.
func compileMessageHTML(message string) string {
	text := escapeHTML(message)
	text = strings.ReplaceAll(text, "\r\n", "<br>")
	text = strings.ReplaceAll(text, "\n", "<br>")
	text = strings.ReplaceAll(text, "\r", "<br>")
	text = strings.TrimSuffix(text, "<br>")

	var b strings.Builder
	b.WriteString("<table border=\"1\"  cellpadding=\"1\" style=\"border: solid;\">")
	b.WriteString("<tr><td class=\"td-0\" style=\"padding: 0.5em; text-align: left;\"><code>")
	b.WriteString(text)
	b.WriteString("</code></td></tr></table>")
	return b.String()
}

// taskTableHTML renders the table of the test points of one task.
func taskTableHTML(task BoardTask) string {
	var b strings.Builder

	b.WriteString("<table style=\"border: solid;\"><tr>")
	b.WriteString("<th class=\"td-0\" scope=\"col\">Test Case</th>")
	b.WriteString("<th class=\"td-0\" scope=\"col\">Input File</th>")
	b.WriteString("<th class=\"td-0\" scope=\"col\">Result</th>")
	b.WriteString("<th class=\"td-0\" scope=\"col\">Time Used</th>")
	b.WriteString("<th class=\"td-0\" scope=\"col\">Memory Used</th>")
	b.WriteString("<th class=\"td-0\" scope=\"col\">Score</th>")
	b.WriteString("</tr>")

	for groupIndex, group := range task.TestCases {
		for position, testCase := range group.Cases {
			b.WriteString("<tr>")

			if position == 0 {
				if group.Dependency == "" {
					b.WriteString(fmt.Sprintf("<td class=\"td-0\" rowspan=\"%d\">#%d</td>",
						len(group.Cases), groupIndex+1))
				} else {
					b.WriteString(fmt.Sprintf(
						"<td class=\"td-0\" rowspan=\"%d\">#%d<br>Subtask Dependence Status:%s</td>",
						len(group.Cases), groupIndex+1, escapeHTML(group.Dependency)))
				}
			}

			b.WriteString("<td class=\"td-0\">" + escapeHTML(testCase.InputFile) + "</td>")

			style := ResultState(testCase.Result).Style()
			b.WriteString(fmt.Sprintf("<td class=\"result%d td-0\">%s", testCase.Result, style.Text))
			if testCase.Message != "" {
				b.WriteString(fmt.Sprintf(
					"<a href=\"#\" data-message=\"%s\" onclick=\"alert(this.dataset.message); return false;\"> (...)</a>",
					escapeHTML(testCase.Message)))
			}
			b.WriteString("</td>")

			b.WriteString("<td class=\"td-0\">")
			if testCase.TimeUsed != -1 {
				b.WriteString(fmt.Sprintf("%.3f s", float64(testCase.TimeUsed)/1000))
			} else {
				b.WriteString("Invalid")
			}
			b.WriteString("</td>")

			b.WriteString("<td class=\"td-0\">")
			if testCase.MemoryUsed != -1 {
				b.WriteString(fmt.Sprintf("%.3f MiB", float64(testCase.MemoryUsed)/1024/1024))
			} else {
				b.WriteString("Invalid")
			}
			b.WriteString("</td>")

			if position == 0 {
				b.WriteString(fmt.Sprintf("<td class=\"%s td-0\" rowspan=\"%d\"><span class=\"c\">%d</span> / %d</td>",
					group.ScoreClass, len(group.Cases), group.Score, group.FullScore))
			}

			b.WriteString("</tr>")
		}
	}

	return b.String()
}

// ratioOf is the share of a score, the same way ColorTheme::getColorPer()
// computes it.
func ratioOf(score, fullScore int) float64 {
	if fullScore == 0 {
		return 0
	}
	return float64(score) / float64(fullScore)
}
