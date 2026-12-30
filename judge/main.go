package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const version = "1.0.0"

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}

	var err error
	switch os.Args[1] {
	case "judge":
		err = runJudge(os.Args[2:])
	case "problems":
		err = runProblems(os.Args[2:])
	case "remove-contestant":
		err = runRemoveContestant(os.Args[2:])
	case "board":
		err = runBoard(os.Args[2:])
	case "board-html":
		err = runBoardHTML(os.Args[2:])
	case "normalize":
		err = runNormalize(os.Args[2:])
	case "cdf":
		err = runExport(os.Args[2:], "cdf")
	case "export":
		err = runExport(os.Args[2:], "")
	case "version":
		fmt.Println("lemon-judge " + version)
	case "help", "-h", "--help":
		usage()
	default:
		err = fmt.Errorf("unknown command %q", os.Args[1])
	}

	if err != nil {
		fmt.Fprintln(os.Stderr, "error: "+err.Error())
		os.Exit(1)
	}
}

// contestFlags are the flags that say where the contest comes from.
type contestFlags struct {
	dir    string
	file   string
	config string
}

// add registers the flags of the contest.
func (c *contestFlags) add(flags *flag.FlagSet) {
	flags.StringVar(&c.dir, "contest", "", "directory of the contest")
	flags.StringVar(&c.file, "contest-file", "", "Lemon contest file (.cdf or .json)")
	flags.StringVar(&c.config, "config", "", "file with the compilers and the limits of the server")
}

// load reads the contest that the flags point to.
//
// A contest file holds the tasks, the test cases and the limits of the
// contest. The compilers and the remaining settings are not part of the
// contest file, because Lemon keeps them in the user settings. They are read
// from the settings file, which is looked up next to the contest file when it
// is not given.
func (c *contestFlags) load() (*Contest, error) {
	if c.file != "" && c.dir != "" {
		return nil, fmt.Errorf("--contest and --contest-file cannot be used together")
	}
	if c.file != "" {
		absolute, err := filepath.Abs(c.file)
		if err != nil {
			return nil, err
		}
		c.file = absolute
	}

	if c.file == "" {
		if c.dir == "" {
			return nil, fmt.Errorf("--contest or --contest-file is required")
		}
		contest, err := LoadContest(c.dir)
		if err != nil {
			return nil, err
		}
		if len(contest.Problems) == 0 {
			return nil, fmt.Errorf("%s has no problems, use --contest-file to read a Lemon contest file", c.dir)
		}
		return contest, nil
	}

	contest, err := LoadContestFile(c.file)
	if err != nil {
		return nil, err
	}

	settingsPath := c.config
	if settingsPath == "" {
		candidate := filepath.Join(filepath.Dir(c.file), "settings.json")
		if _, err := os.Stat(candidate); err == nil {
			settingsPath = candidate
		}
	}
	if settingsPath != "" {
		settings, err := LoadSettings(settingsPath)
		if err != nil {
			return nil, err
		}
		applySettings(contest, settings)
	}

	return contest, nil
}

// runExport writes the contest file of a contest, which can be opened with
// the Lemon GUI.
//
// The default format "both" writes the JSON file and the CDF file at once,
// so the two files can never get out of sync.
func runExport(args []string, forcedFormat string) error {
	flags := flag.NewFlagSet("export", flag.ExitOnError)
	contestDir := flags.String("contest", "", "directory of the contest")
	out := flags.String("out", "", "path of the file to write")
	format := flags.String("format", "cdf", "cdf, json, both or binary")
	force := flags.Bool("force", false, "overwrite an existing contest file")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if forcedFormat != "" {
		*format = forcedFormat
	}
	if *contestDir == "" {
		return fmt.Errorf("--contest is required")
	}

	contest, err := LoadContest(*contestDir)
	if err != nil {
		return err
	}

	switch *format {
	case "both":
		if *out != "" {
			return fmt.Errorf("--out cannot be used with the format %q", *format)
		}
		data, err := buildLemonJSON(contest)
		if err != nil {
			return err
		}
		for _, name := range []string{"lemon-contest.json", "lemon-contest.cdf"} {
			target := filepath.Join(*contestDir, name)
			if !*force {
				if _, err := os.Stat(target); err == nil {
					return fmt.Errorf("%s exists, use --force to overwrite it", target)
				}
			}
			if err := os.WriteFile(target, data, 0o644); err != nil {
				return err
			}
		}
		fmt.Println(filepath.Join(*contestDir, "lemon-contest.json"))
		fmt.Println(filepath.Join(*contestDir, "lemon-contest.cdf"))
		return nil

	case "json", "cdf":
		path := *out
		if path == "" {
			name := "lemon-contest.cdf"
			if *format == "json" {
				name = "lemon-contest.json"
			}
			path = filepath.Join(*contestDir, name)
		}
		if !*force {
			if _, err := os.Stat(path); err == nil {
				return fmt.Errorf("%s exists, use --force to overwrite it", path)
			}
		}
		if err := WriteLemonFile(contest, path); err != nil {
			return err
		}
		fmt.Println(path)
		return nil

	case "binary":
		path := *out
		if path == "" {
			path = filepath.Join(*contestDir, "lemon-contest.binary.cdf")
		}
		if !*force {
			if _, err := os.Stat(path); err == nil {
				return fmt.Errorf("%s exists, use --force to overwrite it", path)
			}
		}
		if err := WriteContestFile(contest, path); err != nil {
			return err
		}
		fmt.Println(path)
		return nil

	default:
		return fmt.Errorf("unknown format %q, use both, json, cdf or binary", *format)
	}
}

func usage() {
	fmt.Fprint(os.Stderr, `lemon-judge - headless judging core of lemon-server

Usage:
  lemon-judge judge    --contest-file FILE --contestant NAME --problem ID [--write-back]
  lemon-judge judge    --contest DIR --contestant NAME --problem ID [--workspace DIR] [--keep]
  lemon-judge problems --contest-file FILE
  lemon-judge problems --contest DIR
  lemon-judge board     --contest-file FILE
  lemon-judge board-html --contest-file FILE [--out FILE]
  lemon-judge normalize --contest-file FILE
  lemon-judge remove-contestant --contest-file FILE --name NAME[,NAME ...]
  lemon-judge export   --contest DIR [--out FILE] [--format cdf|json|both|binary] [--force]
  lemon-judge cdf      --contest DIR [--out FILE]
  lemon-judge version

The judge command prints the verdict as JSON on standard output. With
--write-back the result of the judgement is written into the contest file, the
way the Lemon GUI stores it.

The board command prints the leaderboard of the contest as JSON and the
board-html command prints it as HTML, in the format of the results that the
Lemon GUI exports.
`)
}

// runNormalize stores the tasks that the contestants did not submit as judged
// tasks with 0 points.
func runNormalize(args []string) error {
	flags := flag.NewFlagSet("normalize", flag.ExitOnError)
	var contest contestFlags
	contest.add(flags)
	if err := flags.Parse(args); err != nil {
		return err
	}

	if contest.file == "" {
		return fmt.Errorf("--contest-file is required")
	}
	absolute, err := filepath.Abs(contest.file)
	if err != nil {
		return err
	}
	contest.file = absolute

	contestData, err := LoadContestFile(contest.file)
	if err != nil {
		return err
	}

	changed, err := NormalizeContestFile(contest.file, contestData)
	if err != nil {
		return err
	}
	if changed {
	fmt.Printf("normalized %s\n", contest.file)
} else {
		fmt.Printf("%s is already up to date\n", contest.file)
	}
	return nil
}

// runBoard prints the leaderboard of the contest as JSON.
func runBoard(args []string) error {
	flags := flag.NewFlagSet("board", flag.ExitOnError)
	var contest contestFlags
	contest.add(flags)
	if err := flags.Parse(args); err != nil {
		return err
	}

	if contest.file == "" {
		return fmt.Errorf("--contest-file is required")
	}
	absolute, err := filepath.Abs(contest.file)
	if err != nil {
		return err
	}
	contest.file = absolute

	contestData, err := LoadContestFile(contest.file)
	if err != nil {
		return err
	}

	board, err := BuildBoard(contestData, contest.file)
	if err != nil {
		return err
	}

	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")
	return encoder.Encode(board)
}

// runBoardHTML prints the leaderboard of the contest as HTML.
//
// The HTML is the format of the results that the Lemon GUI exports, so the
// board of the server and the exported file of Lemon look the same.
func runBoardHTML(args []string) error {
	flags := flag.NewFlagSet("board-html", flag.ExitOnError)
	var contest contestFlags
	contest.add(flags)
	output := flags.String("out", "", "file for the HTML, standard output when it is empty")
	if err := flags.Parse(args); err != nil {
		return err
	}

	if contest.file == "" {
		return fmt.Errorf("--contest-file is required")
	}
	absolute, err := filepath.Abs(contest.file)
	if err != nil {
		return err
	}
	contest.file = absolute

	contestData, err := LoadContestFile(contest.file)
	if err != nil {
		return err
	}

	html, err := BoardHTML(contestData, contest.file)
	if err != nil {
		return err
	}

	if *output == "" {
		fmt.Print(html)
		return nil
	}

	return os.WriteFile(*output, []byte(html), 0o644)
}

// runRemoveContestant removes contestants from a Lemon contest file.
func runRemoveContestant(args []string) error {
	flags := flag.NewFlagSet("remove-contestant", flag.ExitOnError)
	var contest contestFlags
	contest.add(flags)
	names := flags.String("name", "", "name of the contestant, may be given more than once")
	if err := flags.Parse(args); err != nil {
		return err
	}

	if contest.file == "" {
		return fmt.Errorf("--contest-file is required")
	}
	absolute, err := filepath.Abs(contest.file)
	if err != nil {
		return err
	}
	contest.file = absolute

	wanted := []string{}
	for _, name := range strings.Split(*names, ",") {
		if name = strings.TrimSpace(name); name != "" {
			wanted = append(wanted, name)
		}
	}
	if len(wanted) == 0 {
		return fmt.Errorf("--name is required")
	}

	removed, err := RemoveContestantsFromContestFile(contest.file, wanted)
	if err != nil {
		return err
	}
	fmt.Printf("removed %d contestant(s) from %s\n", removed, contest.file)
	return nil
}

// runJudge judges one submission and prints the verdict as JSON.
func runJudge(args []string) error {
	flags := flag.NewFlagSet("judge", flag.ExitOnError)
	var contest contestFlags
	contest.add(flags)
	contestant := flags.String("contestant", "", "name of the contestant")
	problem := flags.String("problem", "", "identifier of the problem")
	workspace := flags.String("workspace", "", "directory for temporary files")
	keep := flags.Bool("keep", false, "keep the temporary files after judging")
	writeBack := flags.Bool("write-back", false, "write the result into the contest file")
	if err := flags.Parse(args); err != nil {
		return err
	}

	if *contestant == "" || *problem == "" {
		return fmt.Errorf("--contestant and --problem are required")
	}

	contestData, err := contest.load()
	if err != nil {
		return err
	}

	task := contestData.ProblemByID(*problem)
	if task == nil {
		return fmt.Errorf("unknown problem %q", *problem)
	}

	name, err := SanitizeName(*contestant)
	if err != nil {
		return err
	}

	directory := *workspace
	if directory == "" {
		directory = filepath.Join(contestData.TemporaryPath(), "jobs",
			fmt.Sprintf("%s-%s", name, task.ID))
	}
	if err := os.RemoveAll(directory); err != nil {
		return err
	}
	if err := os.MkdirAll(directory, 0o755); err != nil {
		return err
	}
	if !*keep {
		defer os.RemoveAll(directory)
	}

	outcome := JudgeProblem(contestData, name, task, directory)

	if *writeBack {
		if contest.file == "" {
			return fmt.Errorf("--write-back needs a contest file, use --contest-file")
		}
		index := contestData.ProblemIndexByID(*problem)
		if err := ApplyResultToContestFile(contest.file, contestData, name, index, &outcome); err != nil {
			return err
		}
	}

	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")
	return encoder.Encode(outcome)
}

// runProblems prints the problems of a contest as JSON.
func runProblems(args []string) error {
	flags := flag.NewFlagSet("problems", flag.ExitOnError)
	var contest contestFlags
	contest.add(flags)
	if err := flags.Parse(args); err != nil {
		return err
	}

	contestData, err := contest.load()
	if err != nil {
		return err
	}

	type problemSummary struct {
		ID                  string `json:"id"`
		Title               string `json:"title"`
		SourceFileName      string `json:"sourceFileName"`
		SourceExtension     string `json:"sourceExtension"`
		TimeLimit           int    `json:"timeLimit"`
		MemoryLimit         int    `json:"memoryLimit"`
		TestCases           int    `json:"testCases"`
		ComparisonMode      string `json:"comparisonMode"`
		TaskType            string `json:"taskType"`
		AnswerFileExtension string `json:"answerFileExtension"`
	}

	summaries := make([]problemSummary, 0, len(contestData.Problems))
	for _, problem := range contestData.Problems {
		timeLimit, memoryLimit := 0, 0
		if len(problem.TestCases) > 0 {
			timeLimit = problem.TestCases[0].TimeLimit
			memoryLimit = problem.TestCases[0].MemoryLimit
		}
		summaries = append(summaries, problemSummary{
			ID:                  problem.ID,
			Title:               problem.Title,
			SourceFileName:      problem.SourceFileName,
			SourceExtension:     contestData.SourceExtensionFor(problem),
			TimeLimit:           timeLimit,
			MemoryLimit:         memoryLimit,
			TestCases:           len(problem.TestCases),
			ComparisonMode:      problem.ComparisonMode,
			TaskType:            problem.TaskType,
			AnswerFileExtension: problem.AnswerFileExtension,
		})
	}

	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")
	return encoder.Encode(map[string]interface{}{
		"title":            contestData.Title,
		"dir":              contestData.Dir,
		"file":             contest.file,
		"fileSizeLimit":    contestData.FileSizeLimit,
		"compileTimeLimit": contestData.CompileTimeLimit,
		"problems":         summaries,
	})
}
