package main

import (
	"os"
	"path/filepath"
	"testing"
)

// writeTemp creates a file with the given content and returns its path.
func writeTemp(t *testing.T, name, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("cannot write %s: %v", path, err)
	}
	return path
}

func TestCompareLineByLine(t *testing.T) {
	cases := []struct {
		name       string
		contestant string
		standard   string
		result     ResultState
		message    string
	}{
		{"identical", "3\n", "3\n", CorrectAnswer, ""},
		{"identical without newline", "3", "3", CorrectAnswer, ""},
		{"different value", "4\n", "3\n", WrongAnswer, "Read 4 but expect 3"},
		{"a missing newline is accepted", "3", "3\n", CorrectAnswer, ""},
		{"missing content", "3", "3 4\n", WrongAnswer, ""},
		{"extra output", "3\n4\n", "3\n", WrongAnswer, ""},
		{"different line structure", "3\n4\n", "3 4\n", WrongAnswer, "Presentation error"},
		{"trailing spaces are ignored", "3   \n", "3\n", CorrectAnswer, ""},
		{"leading spaces are ignored", "   3\n", "3\n", CorrectAnswer, ""},
	}

	for _, item := range cases {
		t.Run(item.name, func(t *testing.T) {
			contestant := writeTemp(t, "contestant.out", item.contestant)
			standard := writeTemp(t, "standard.out", item.standard)

			outcome := compareLineByLine(contestant, standard, 100)
			if outcome.Result != item.result {
				t.Fatalf("got result %v, want %v (message %q)", outcome.Result, item.result, outcome.Message)
			}
			if item.message != "" && outcome.Message != item.message {
				t.Fatalf("got message %q, want %q", outcome.Message, item.message)
			}
			if outcome.Result == CorrectAnswer && outcome.Score != 100 {
				t.Fatalf("got score %d, want 100", outcome.Score)
			}
		})
	}
}

func TestCompareIgnoreSpaces(t *testing.T) {
	cases := []struct {
		name       string
		contestant string
		standard   string
		result     ResultState
	}{
		{"identical", "3\n", "3\n", CorrectAnswer},
		{"windows line endings", "3\r\n4\r\n", "3\n4\n", CorrectAnswer},
		{"different value", "4\n", "3\n", WrongAnswer},
		{"shorter output", "3\n", "3\n4\n", WrongAnswer},
		{"longer output", "3\n4\n", "3\n", WrongAnswer},
	}

	for _, item := range cases {
		t.Run(item.name, func(t *testing.T) {
			contestant := writeTemp(t, "contestant.out", item.contestant)
			standard := writeTemp(t, "standard.out", item.standard)

			outcome := compareIgnoreSpaces(contestant, standard, 100)
			if outcome.Result != item.result {
				t.Fatalf("got result %v, want %v (message %q)", outcome.Result, item.result, outcome.Message)
			}
		})
	}
}

func TestCompareRealNumbers(t *testing.T) {
	cases := []struct {
		name       string
		contestant string
		standard   string
		precision  int
		result     ResultState
		message    string
	}{
		{"identical", "1.0 2.0\n", "1.0 2.0\n", 6, CorrectAnswer, ""},
		{"within the precision", "1.0000001\n", "1.0\n", 6, CorrectAnswer, ""},
		{"outside the precision", "1.01\n", "1.0\n", 6, WrongAnswer, "Read 1.0100000000 but expect 1.0000000000"},
		{"whole numbers", "3 4\n", "3 4\n", 6, CorrectAnswer, ""},
		{"invalid characters", "abc\n", "1\n", 6, WrongAnswer, "Invalid characters found"},
		{"shorter output", "1\n", "1 2\n", 6, WrongAnswer, "Shorter than standard output"},
		{"longer output", "1 2\n", "1\n", 6, WrongAnswer, "Longer than standard output"},
		{"scientific notation", "1e3\n", "1000\n", 6, CorrectAnswer, ""},
	}

	for _, item := range cases {
		t.Run(item.name, func(t *testing.T) {
			contestant := writeTemp(t, "contestant.out", item.contestant)
			standard := writeTemp(t, "standard.out", item.standard)

			outcome := compareRealNumbers(contestant, standard, 100, item.precision)
			if outcome.Result != item.result {
				t.Fatalf("got result %v, want %v (message %q)", outcome.Result, item.result, outcome.Message)
			}
			if item.message != "" && outcome.Message != item.message {
				t.Fatalf("got message %q, want %q", outcome.Message, item.message)
			}
		})
	}
}

func TestSplitArguments(t *testing.T) {
	cases := []struct {
		input string
		want  []string
	}{
		{"-o %s %s.* -O2", []string{"-o", "%s", "%s.*", "-O2"}},
		{`"-o" "%s"`, []string{"-o", "%s"}},
		{"", nil},
		{"   ", nil},
	}

	for _, item := range cases {
		got := splitArguments(item.input)
		if len(got) != len(item.want) {
			t.Fatalf("splitArguments(%q) = %v, want %v", item.input, got, item.want)
		}
		for i := range got {
			if got[i] != item.want[i] {
				t.Fatalf("splitArguments(%q) = %v, want %v", item.input, got, item.want)
			}
		}
	}
}

func TestAggregateScore(t *testing.T) {
	cases := []struct {
		name  string
		cases []CaseOutcome
		want  int
	}{
		{"no cases", nil, 0},
		{"one test case", []CaseOutcome{
			{TestCaseIndex: 0, Score: 100},
		}, 100},
		{"the lowest score of a test case counts", []CaseOutcome{
			{TestCaseIndex: 0, CaseIndex: 0, Score: 100},
			{TestCaseIndex: 0, CaseIndex: 1, Score: 40},
		}, 40},
		{"the test cases are added up", []CaseOutcome{
			{TestCaseIndex: 0, CaseIndex: 0, Score: 100},
			{TestCaseIndex: 1, CaseIndex: 0, Score: 50},
		}, 150},
	}

	for _, item := range cases {
		t.Run(item.name, func(t *testing.T) {
			if got := aggregateScore(item.cases); got != item.want {
				t.Fatalf("aggregateScore = %d, want %d", got, item.want)
			}
		})
	}
}

func TestSanitizeName(t *testing.T) {
	valid := []string{"alice", "bob_1", "a-b.c", "A1"}
	for _, name := range valid {
		if _, err := SanitizeName(name); err != nil {
			t.Fatalf("SanitizeName(%q) returned %v, want no error", name, err)
		}
	}

	invalid := []string{"", "  ", "..", ".hidden", "a/b", "a\\b", "a b", "a*b", "a;b"}
	for _, name := range invalid {
		if _, err := SanitizeName(name); err == nil {
			t.Fatalf("SanitizeName(%q) returned no error, want an error", name)
		}
	}
}
