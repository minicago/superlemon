package main

import (
	"bufio"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"strconv"
	"strings"
)

// This file is a port of the output comparison routines of Project Lemon
// (vendor/Lemon/judgingthread.cpp). The algorithms are kept as close to the
// original as possible so that a verdict produced here is the same verdict
// the Lemon GUI would produce.

// comparisonOutcome is the result of comparing one contestant output with
// one standard output.
type comparisonOutcome struct {
	Result  ResultState
	Message string
	Score   int
}

const eof = -1

// byteReader mimics the fgetc() semantics of the original code.
type byteReader struct {
	file   *os.File
	reader *bufio.Reader
}

func newByteReader(path string) (*byteReader, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	return &byteReader{file: file, reader: bufio.NewReader(file)}, nil
}

func (r *byteReader) getChar() int {
	ch, err := r.reader.ReadByte()
	if err != nil {
		return eof
	}
	return int(ch)
}

func (r *byteReader) close() {
	if r.file != nil {
		r.file.Close()
	}
}

// compareLineByLine is a port of JudgingThread::compareLineByLine.
//
// The original walks both files with a small state machine that keeps track
// of the whitespace layout (flag 0: inside a token, flag 1: a token separator
// was seen, flag 2: a line boundary was seen) and then compares the tokens in
// chunks of at most ten characters.
func compareLineByLine(contestantOutput, standardOutput string, fullScore int) comparisonOutcome {
	contestantFile, err := newByteReader(contestantOutput)
	if err != nil {
		return comparisonOutcome{Result: FileError, Message: "Cannot open contestant's output file"}
	}
	defer contestantFile.close()

	standardFile, err := newByteReader(standardOutput)
	if err != nil {
		return comparisonOutcome{Result: FileError, Message: "Cannot open standard output file"}
	}
	defer standardFile.close()

	ch1, ch2 := int('\n'), int('\n')
	for {
		var flag1, flag2 int
		flag1, ch1 = nextFlag(contestantFile, ch1)
		flag2, ch2 = nextFlag(standardFile, ch2)

		if flag1 != flag2 {
			return comparisonOutcome{Result: WrongAnswer, Message: "Presentation error"}
		}

		var str1, str2 string
		str1, ch1 = readChunk(contestantFile, ch1)
		str2, ch2 = readChunk(standardFile, ch2)

		if str1 != str2 {
			return comparisonOutcome{
				Result:  WrongAnswer,
				Message: fmt.Sprintf("Read %s but expect %s", str1, str2),
			}
		}

		if ch1 == eof && ch2 == eof {
			break
		}
	}

	return comparisonOutcome{Result: CorrectAnswer, Score: fullScore}
}

// nextFlag advances ch past the whitespace described by the current state and
// returns the flag of the character that is now current.
func nextFlag(file *byteReader, ch int) (int, int) {
	if ch == '\n' || ch == '\r' || ch == eof {
		ch = skipLineBreak(file, ch)
		ch = skipBlanks(file, ch)
		return 2, ch
	}
	if ch == ' ' || ch == '\t' {
		ch = skipBlanks(file, ch)
		if ch == '\n' || ch == '\r' || ch == eof {
			ch = skipLineBreak(file, ch)
			ch = skipBlanks(file, ch)
			return 2, ch
		}
		return 1, ch
	}
	return 0, ch
}

// skipLineBreak consumes a "\r\n", "\r" or "\n" sequence.
func skipLineBreak(file *byteReader, ch int) int {
	if ch == '\r' {
		ch = file.getChar()
		if ch == '\n' {
			ch = file.getChar()
		}
		return ch
	}
	return file.getChar()
}

// skipBlanks consumes spaces and tabs.
func skipBlanks(file *byteReader, ch int) int {
	for ch == ' ' || ch == '\t' {
		ch = file.getChar()
	}
	return ch
}

// readChunk reads at most ten non-blank characters, exactly like the
// str1/str2 buffers of the original implementation.
func readChunk(file *byteReader, ch int) (string, int) {
	var chunk strings.Builder
	for chunk.Len() < 10 {
		if ch == ' ' || ch == '\t' || ch == '\n' || ch == '\r' || ch == eof {
			break
		}
		chunk.WriteByte(byte(ch))
		ch = file.getChar()
	}
	return chunk.String(), ch
}

// compareIgnoreSpaces is a port of JudgingThread::compareIgnoreSpaces.
//
// The original compares the files in chunks of at most ten characters and
// stops at every line break, which makes CRLF and LF files compare equal.
func compareIgnoreSpaces(contestantOutput, standardOutput string, fullScore int) comparisonOutcome {
	contestantFile, err := newByteReader(contestantOutput)
	if err != nil {
		return comparisonOutcome{Result: FileError, Message: "Cannot open contestant's output file"}
	}
	defer contestantFile.close()

	standardFile, err := newByteReader(standardOutput)
	if err != nil {
		return comparisonOutcome{Result: FileError, Message: "Cannot open standard output file"}
	}
	defer standardFile.close()

	pendingCR1, pendingCR2 := false, false
	for {
		str1, eof1 := readLineChunk(contestantFile, &pendingCR1)
		str2, eof2 := readLineChunk(standardFile, &pendingCR2)

		if eof1 && !eof2 {
			return comparisonOutcome{Result: WrongAnswer, Message: "Shorter than standard output"}
		}
		if !eof1 && eof2 {
			return comparisonOutcome{Result: WrongAnswer, Message: "Longer than standard output"}
		}
		if str1 != str2 {
			return comparisonOutcome{
				Result:  WrongAnswer,
				Message: fmt.Sprintf("Read %s but expect %s", str1, str2),
			}
		}
		if eof1 && eof2 {
			break
		}
	}

	return comparisonOutcome{Result: CorrectAnswer, Score: fullScore}
}

// readLineChunk reads up to ten characters and stops at a line break.
func readLineChunk(file *byteReader, pendingCR *bool) (string, bool) {
	var chunk strings.Builder
	reachedEOF := false
	for chunk.Len() < 10 {
		ch := file.getChar()
		if ch == eof {
			reachedEOF = true
			break
		}
		if !*pendingCR && ch == '\n' {
			break
		}
		if *pendingCR && ch == '\n' {
			*pendingCR = false
			continue
		}
		if ch == '\r' {
			*pendingCR = true
			break
		}
		if *pendingCR {
			*pendingCR = false
		}
		chunk.WriteByte(byte(ch))
	}
	return chunk.String(), reachedEOF
}

// compareRealNumbers is a port of JudgingThread::compareRealNumbers and of
// the standalone realjudge program shipped with Lemon
// (vendor/Lemon/realjudge.c).
func compareRealNumbers(contestantOutput, standardOutput string, fullScore, precision int) comparisonOutcome {
	contestantFile, err := newByteReader(contestantOutput)
	if err != nil {
		return comparisonOutcome{Result: FileError, Message: "Cannot open contestant's output file"}
	}
	defer contestantFile.close()

	standardFile, err := newByteReader(standardOutput)
	if err != nil {
		return comparisonOutcome{Result: FileError, Message: "Cannot open standard output file"}
	}
	defer standardFile.close()

	eps := 1.0
	for i := 0; i < precision; i++ {
		eps *= 0.1
	}

	contestantNumbers := newNumberScanner(contestantFile)
	standardNumbers := newNumberScanner(standardFile)

	for {
		a, statusA := contestantNumbers.next()
		b, statusB := standardNumbers.next()

		switch {
		case statusA == scanInvalid:
			return comparisonOutcome{Result: WrongAnswer, Message: "Invalid characters found"}
		case statusB == scanInvalid:
			return comparisonOutcome{Result: FileError, Message: "Invalid characters in standard output file"}
		case statusA == scanEOF && statusB == scanEOF:
			return comparisonOutcome{Result: CorrectAnswer, Score: fullScore}
		case statusA == scanEOF && statusB == scanOK:
			return comparisonOutcome{Result: WrongAnswer, Message: "Shorter than standard output"}
		case statusA == scanOK && statusB == scanEOF:
			return comparisonOutcome{Result: WrongAnswer, Message: "Longer than standard output"}
		}

		if math.Abs(a-b) > eps {
			return comparisonOutcome{
				Result:  WrongAnswer,
				Message: fmt.Sprintf("Read %.10f but expect %.10f", a, b),
			}
		}
	}
}

type scanStatus int

const (
	scanOK scanStatus = iota
	scanEOF
	scanInvalid
)

// numberScanner reads floating point numbers with the semantics of
// fscanf("%lf"): leading whitespace is skipped, a number that cannot be
// parsed is an error and end of file is reported separately.
type numberScanner struct {
	file    *byteReader
	pending []byte
}

func newNumberScanner(file *byteReader) *numberScanner {
	return &numberScanner{file: file}
}

func (s *numberScanner) readByte() int {
	if len(s.pending) > 0 {
		ch := int(s.pending[0])
		s.pending = s.pending[1:]
		return ch
}
	return s.file.getChar()
}

func (s *numberScanner) unread(bytes []byte) {
	if len(bytes) == 0 {
		return
	}
	s.pending = append(append([]byte{}, bytes...), s.pending...)
}

func (s *numberScanner) next() (float64, scanStatus) {
	ch := s.readByte()
	for isSpaceByte(ch) {
		ch = s.readByte()
	}
	if ch == eof {
		return 0, scanEOF
	}

	var token []byte
	for ch != eof && !isSpaceByte(ch) {
		token = append(token, byte(ch))
		ch = s.readByte()
	}

	value, consumed, ok := parseCNumber(string(token))
	if !ok {
		return 0, scanInvalid
	}
	s.unread(token[consumed:])
	return value, scanOK
}

// parseCNumber parses the longest numeric prefix of token the way strtod
// would and reports how many bytes it used.
func parseCNumber(token string) (float64, int, bool) {
	if token == "" {
		return 0, 0, false
	}

	lower := strings.ToLower(token)
	if strings.HasPrefix(lower, "inf") {
		if strings.HasPrefix(lower, "infinity") {
			return math.Inf(1), 8, true
		}
		return math.Inf(1), 3, true
	}
	if strings.HasPrefix(lower, "nan") {
		return math.NaN(), 3, true
	}

	index := 0
	if index < len(token) && (token[index] == '+' || token[index] == '-') {
		index++
	}

	digitsBefore := 0
	for index < len(token) && isDigit(token[index]) {
	index++
		digitsBefore++
	}
	digitsAfter := 0
hasPoint := false
	if index < len(token) && token[index] == '.' {
		hasPoint = true
		index++
		for index < len(token) && isDigit(token[index]) {
			index++
			digitsAfter++
		}
	}
	if digitsBefore == 0 && digitsAfter == 0 {
		return 0, 0, false
	}
	_ = hasPoint

	if index < len(token) && (token[index] == 'e' || token[index] == 'E') {
		exponent := index + 1
		if exponent < len(token) && (token[exponent] == '+' || token[exponent] == '-') {
			exponent++
		}
		exponentDigits := 0
		for exponent < len(token) && isDigit(token[exponent]) {
			exponent++
			exponentDigits++
		}
		if exponentDigits > 0 {
			index = exponent
		}
	}

	value, err := strconv.ParseFloat(token[:index], 64)
	if err != nil {
		return 0, 0, false
	}
	return value, index, true
}

func isDigit(ch byte) bool { return ch >= '0' && ch <= '9' }

func isSpaceByte(ch int) bool {
	return ch == ' ' || ch == '\t' || ch == '\n' || ch == '\r' || ch == '\v' || ch == '\f'
}

// compareWithDiff is a port of JudgingThread::compareWithDiff.
func compareWithDiff(diffPath, diffArguments, standardOutput, contestantOutput string, fullScore int) comparisonOutcome {
	arguments := splitArguments(diffArguments)
	arguments = append(arguments, standardOutput, contestantOutput)

	cmd := exec.Command(diffPath, arguments...)
	if err := cmd.Run(); err != nil {
		return comparisonOutcome{Result: WrongAnswer}
	}
	return comparisonOutcome{Result: CorrectAnswer, Score: fullScore}
}

// splitArguments splits a command line into arguments, honouring double
// quotes. It is used for the external comparison tool and the compiler.
func splitArguments(text string) []string {
	var (
		arguments []string
		current   strings.Builder
		inQuotes  bool
		started   bool
	)
	for _, ch := range text {
		switch {
		case ch == '"':
			inQuotes = !inQuotes
			started = true
		case (ch == ' ' || ch == '\t') && !inQuotes:
			if started {
				arguments = append(arguments, current.String())
				current.Reset()
				started = false
			}
		default:
			current.WriteRune(ch)
			started = true
		}
	}
	if started {
		arguments = append(arguments, current.String())
	}
	return arguments
}

var _ = io.EOF
