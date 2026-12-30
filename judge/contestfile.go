package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// This file reads a contest from a Lemon contest file.
//
// LemonLime 0.3 and newer store a contest as JSON and recognise the format by
// the first character of the file (vendor/LemonLime/src/lemon.cpp), the
// classic Project Lemon stores it as a compressed binary stream
// (vendor/Lemon/lemon.cpp). Both formats are understood here.
//
// The tasks, the test cases and the limits of the contest come from the file,
// the compilers and the remaining settings come from a separate settings file
// because Lemon keeps them in the user settings and not in the contest.

// lemonContestFile is the JSON representation of a LemonLime contest.
type lemonContestFile struct {
	Version      string            `json:"version"`
	ContestTitle string            `json:"contestTitle"`
	Tasks        []lemonTask       `json:"tasks"`
	Contestants  []json.RawMessage `json:"contestants"`
}

// lemonTask is the JSON representation of a task of a LemonLime contest.
type lemonTask struct {
	ProblemTitle         string            `json:"problemTitle"`
	SourceFileName       string            `json:"sourceFileName"`
	InputFileName        string            `json:"inputFileName"`
	OutputFileName       string            `json:"outputFileName"`
	StandardInputCheck   bool              `json:"standardInputCheck"`
	StandardOutputCheck  bool              `json:"standardOutputCheck"`
	TaskType             int               `json:"taskType"`
	SubFolderCheck       bool              `json:"subFolderCheck"`
	ComparisonMode       int               `json:"comparisonMode"`
	DiffArguments        string            `json:"diffArguments"`
	RealPrecision        int               `json:"realPrecision"`
	SpecialJudge         string            `json:"specialJudge"`
	CompilerConfiguration map[string]string `json:"compilerConfiguration"`
	AnswerFileExtension  string            `json:"answerFileExtension"`
	TestCases            []lemonTestCase   `json:"testCases"`
}

// lemonTestCase is the JSON representation of a test case of a task.
type lemonTestCase struct {
	FullScore   int      `json:"fullScore"`
	TimeLimit   int      `json:"timeLimit"`
	MemoryLimit int      `json:"memoryLimit"`
	InputFiles  []string `json:"inputFiles"`
	OutputFiles []string `json:"outputFiles"`
}

// IsJSONContestFile reports whether the file holds a JSON contest. LemonLime
// decides the same way, by looking at the first character of the file.
func IsJSONContestFile(path string) (bool, error) {
	file, err := os.Open(path)
	if err != nil {
		return false, err
	}
	defer file.Close()

	var first [1]byte
	if _, err := file.Read(first[:]); err != nil {
		return false, err
	}
	return first[0] == '{' || first[0] == '[', nil
}

// LoadContestFile reads a contest from a Lemon contest file. The directory of
// the contest is the directory of the file, which is where Lemon looks for the
// "source", "data" and "temp" directories as well.
func LoadContestFile(path string) (*Contest, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("cannot read %s: %w", path, err)
	}
	if len(data) == 0 {
		return nil, fmt.Errorf("%s is empty", path)
	}

	// The directory of the contest has to be absolute, because the path of
	// the program that is judged is relative to the directory of the contest
	// and Windows resolves a relative path against the working directory of
	// the judge and not against the working directory of the program.
	dir, err := filepath.Abs(filepath.Dir(path))
	if err != nil {
		return nil, err
	}

	if data[0] == '{' || data[0] == '[' {
		contest, err := contestFromJSON(data)
		if err != nil {
			return nil, fmt.Errorf("cannot read %s: %w", path, err)
		}
		contest.Dir = dir
		return finishContest(contest), nil
	}

	contest, err := contestFromBinary(data)
	if err != nil {
		return nil, fmt.Errorf("cannot read %s: %w", path, err)
	}
	contest.Dir = dir
	return finishContest(contest), nil
}

// contestFromJSON builds a contest from the JSON of a LemonLime contest file.
func contestFromJSON(data []byte) (*Contest, error) {
	var file lemonContestFile
	if err := json.Unmarshal(data, &file); err != nil {
		return nil, err
	}
	if file.Version != "" && file.Version != "1.0" {
		return nil, fmt.Errorf("unsupported contest version %q", file.Version)
	}

	contest := &Contest{Title: file.ContestTitle}

	for _, task := range file.Tasks {
		problem := &Problem{
			ID:                    task.SourceFileName,
			Title:                 task.ProblemTitle,
			SourceFileName:        task.SourceFileName,
			TaskType:              taskTypeName(task.TaskType),
			ComparisonMode:        comparisonModeName(task.ComparisonMode),
			DiffArguments:         task.DiffArguments,
			RealPrecision:         task.RealPrecision,
			SpecialJudge:          task.SpecialJudge,
			AnswerFileExtension:   task.AnswerFileExtension,
			CompilerConfiguration: task.CompilerConfiguration,
		}
		if problem.ID == "" {
			problem.ID = task.ProblemTitle
			problem.SourceFileName = task.ProblemTitle
		}

		for _, testCase := range task.TestCases {
			problem.TestCases = append(problem.TestCases, &TestCase{
				FullScore:   testCase.FullScore,
				TimeLimit:   testCase.TimeLimit,
				MemoryLimit: testCase.MemoryLimit,
				InputFiles:  testCase.InputFiles,
				OutputFiles: testCase.OutputFiles,
			})
		}

		contest.Problems = append(contest.Problems, problem)
	}

	return contest, nil
}

// contestFromBinary builds a contest from the classic binary format of
// Project Lemon.
func contestFromBinary(data []byte) (*Contest, error) {
	stream, err := newBinaryReader(data)
	if err != nil {
		return nil, err
	}

	contest := &Contest{}
	contest.Title, err = stream.readString()
	if err != nil {
		return nil, err
	}

	count, err := stream.readInt32()
	if err != nil {
		return nil, err
	}
	for index := 0; index < int(count); index++ {
		problem, err := readBinaryTask(stream)
		if err != nil {
			return nil, err
		}
		contest.Problems = append(contest.Problems, problem)
	}

	return contest, nil
}

// readBinaryTask reads one task of the classic binary format.
func readBinaryTask(stream *binaryReader) (*Problem, error) {
	problem := &Problem{}

	fields := []*string{
		&problem.Title,
		&problem.SourceFileName,
	}
	for _, field := range fields {
		value, err := stream.readString()
		if err != nil {
			return nil, err
		}
		*field = value
	}

	// The names of the input and the output file are not needed, they are
	// derived from the name of the source file.
	for i := 0; i < 2; i++ {
		if _, err := stream.readString(); err != nil {
			return nil, err
		}
	}
	for i := 0; i < 2; i++ {
		if _, err := stream.readBool(); err != nil {
			return nil, err
		}
	}

	taskType, err := stream.readInt32()
	if err != nil {
		return nil, err
	}
	problem.TaskType = taskTypeName(int(taskType))

	comparisonMode, err := stream.readInt32()
	if err != nil {
		return nil, err
	}
	problem.ComparisonMode = comparisonModeName(int(comparisonMode))

	problem.DiffArguments, err = stream.readString()
	if err != nil {
		return nil, err
	}

	problem.RealPrecision, err = stream.readInt()
	if err != nil {
		return nil, err
	}

	problem.SpecialJudge, err = stream.readString()
	if err != nil {
		return nil, err
	}

	configuration, err := stream.readStringMap()
	if err != nil {
		return nil, err
	}
	problem.CompilerConfiguration = configuration

	problem.AnswerFileExtension, err = stream.readString()
	if err != nil {
		return nil, err
	}

	count, err := stream.readInt32()
	if err != nil {
		return nil, err
	}
	for index := 0; index < int(count); index++ {
		testCase := &TestCase{}
		if testCase.FullScore, err = stream.readInt(); err != nil {
			return nil, err
		}
		if testCase.TimeLimit, err = stream.readInt(); err != nil {
			return nil, err
		}
		if testCase.MemoryLimit, err = stream.readInt(); err != nil {
			return nil, err
		}
		if testCase.InputFiles, err = stream.readStringList(); err != nil {
			return nil, err
		}
		if testCase.OutputFiles, err = stream.readStringList(); err != nil {
			return nil, err
		}
		problem.TestCases = append(problem.TestCases, testCase)
	}

	return problem, nil
}

// finishContest applies the defaults of Lemon to a contest that was read from
// a contest file.
func finishContest(contest *Contest) *Contest {
	if contest.CompileTimeLimit <= 0 {
		contest.CompileTimeLimit = 10000
	}
	if contest.SpecialJudgeTimeLimit <= 0 {
		contest.SpecialJudgeTimeLimit = 10000
	}
	if contest.FileSizeLimit <= 0 {
		contest.FileSizeLimit = 50
	}
	if contest.NumberOfThreads <= 0 {
		contest.NumberOfThreads = 1
	}
	if contest.DiffPath == "" {
		contest.DiffPath = defaultDiffPath()
	}
	if len(contest.Compilers) == 0 {
		contest.Compilers = []*Compiler{defaultCompiler()}
	}

	for _, compiler := range contest.Compilers {
		if compiler.Type == "" {
			compiler.Type = compilerTypeTypical
		}
		if compiler.TimeLimitRatio <= 0 {
			compiler.TimeLimitRatio = 1
		}
		if compiler.MemoryLimitRatio <= 0 {
			compiler.MemoryLimitRatio = 1
		}
		if len(compiler.SourceExtensions) == 0 {
			compiler.SourceExtensions = []string{"cpp", "cc", "cxx"}
		}
		if compiler.Configurations == nil {
			compiler.Configurations = map[string]CompilerConfiguration{}
		}
		if _, ok := compiler.Configurations["default"]; !ok {
			compiler.Configurations["default"] = CompilerConfiguration{
				Arguments: defaultCompilerArguments(),
			}
		}
	}

	for _, problem := range contest.Problems {
		if problem.SourceFileName == "" {
			problem.SourceFileName = problem.ID
		}
		if problem.Title == "" {
			problem.Title = problem.ID
		}
		if problem.TaskType == "" {
			problem.TaskType = taskTypeTraditional
		}
		if problem.ComparisonMode == "" {
			problem.ComparisonMode = comparisonLineByLine
		}
		if problem.AnswerFileExtension == "" {
			problem.AnswerFileExtension = "out"
		}
		if problem.RealPrecision <= 0 {
			problem.RealPrecision = 6
		}
	}

	return contest
}

// taskTypeName turns the task type of Lemon into the name that the settings
// file uses.
func taskTypeName(value int) string {
	switch value {
	case 1:
		return taskTypeAnswersOnly
	case 2:
		return "interaction"
	case 3:
		return "communication"
	case 4:
		return "communication-exec"
	default:
		return taskTypeTraditional
	}
}

// comparisonModeName turns the comparison mode of Lemon into the name that the
// settings file uses.
func comparisonModeName(value int) string {
	switch value {
	case 1:
		return comparisonIgnoreSpaces
	case 2:
		return comparisonExternalTool
	case 3:
		return comparisonRealNumber
	case 4:
		return comparisonSpecialJudge
	default:
		return comparisonLineByLine
	}
}

// applySettings takes the compilers and the limits of a settings file and
// puts them into the contest. The tasks of the contest file are kept.
func applySettings(contest *Contest, settings *Contest) {
	if len(settings.Compilers) > 0 {
		contest.Compilers = settings.Compilers
	}
	if settings.CompileTimeLimit > 0 {
		contest.CompileTimeLimit = settings.CompileTimeLimit
	}
	if settings.SpecialJudgeTimeLimit > 0 {
		contest.SpecialJudgeTimeLimit = settings.SpecialJudgeTimeLimit
	}
	if settings.FileSizeLimit > 0 {
		contest.FileSizeLimit = settings.FileSizeLimit
	}
	if settings.NumberOfThreads > 0 {
		contest.NumberOfThreads = settings.NumberOfThreads
	}
	if settings.DiffPath != "" {
		contest.DiffPath = settings.DiffPath
	}
}

// LoadSettings reads the settings file of a contest. The file holds the
// compilers and the limits of the server, the tasks of the contest come from
// the contest file.
func LoadSettings(path string) (*Contest, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("cannot read %s: %w", path, err)
	}

	settings := &Contest{}
	if err := json.Unmarshal(data, settings); err != nil {
		return nil, fmt.Errorf("cannot parse %s: %w", path, err)
	}

	settings.Compilers = normalizeCompilers(settings.Compilers)
	return settings, nil
}

// normalizeCompilers applies the defaults of Lemon to the compilers.
func normalizeCompilers(compilers []*Compiler) []*Compiler {
	if len(compilers) == 0 {
		return nil
	}
	for _, compiler := range compilers {
		if compiler.Type == "" {
			compiler.Type = compilerTypeTypical
		}
		if compiler.TimeLimitRatio <= 0 {
			compiler.TimeLimitRatio = 1
		}
		if compiler.MemoryLimitRatio <= 0 {
			compiler.MemoryLimitRatio = 1
		}
		if len(compiler.SourceExtensions) == 0 {
			compiler.SourceExtensions = []string{"cpp", "cc", "cxx"}
		}
		if compiler.Configurations == nil {
			compiler.Configurations = map[string]CompilerConfiguration{}
		}
		if _, ok := compiler.Configurations["default"]; !ok {
			compiler.Configurations["default"] = CompilerConfiguration{
				Arguments: defaultCompilerArguments(),
			}
		}
	}
	return compilers
}

// binaryReader reads the QDataStream of the classic binary format.
type binaryReader struct {
	data   []byte
	offset int
}

// newBinaryReader skips the header of a classic contest file and prepares a
// reader for the uncompressed contest stream.
func newBinaryReader(data []byte) (*binaryReader, error) {
	if len(data) < 12 {
		return nil, fmt.Errorf("the file is too short")
	}
	if magic := readUint32(data, 0); magic != magicNumber {
		return nil, fmt.Errorf("wrong magic number 0x%08x", magic)
	}
	length := int(int32(readUint32(data, 8)))
	if length < 0 || 12+length > len(data) {
		return nil, fmt.Errorf("the file is broken")
	}
	return &binaryReader{data: data[12 : 12+length]}, nil
}

// readUint32 reads a big endian 32 bit number.
func readUint32(data []byte, offset int) uint32 {
	return uint32(data[offset])<<24 | uint32(data[offset+1])<<16 |
		uint32(data[offset+2])<<8 | uint32(data[offset+3])
}

// readBytes reads the given number of bytes.
func (r *binaryReader) readBytes(count int) ([]byte, error) {
	if r.offset+count > len(r.data) {
		return nil, fmt.Errorf("the contest stream ends too early")
	}
	value := r.data[r.offset : r.offset+count]
	r.offset += count
	return value, nil
}

// readInt32 reads a 32 bit number.
func (r *binaryReader) readInt32() (int32, error) {
	value, err := r.readBytes(4)
	if err != nil {
		return 0, err
	}
	return int32(readUint32(value, 0)), nil
}

// readInt reads a 32 bit number as an int.
func (r *binaryReader) readInt() (int, error) {
	value, err := r.readInt32()
	return int(value), err
}

// readBool reads a boolean.
func (r *binaryReader) readBool() (bool, error) {
	value, err := r.readBytes(1)
	if err != nil {
		return false, err
	}
	return value[0] != 0, nil
}

// readString reads a QString. The length of the string is stored in bytes,
// the characters are stored as UTF-16 code units in big endian order.
func (r *binaryReader) readString() (string, error) {
	length, err := r.readInt32()
	if err != nil {
		return "", err
	}
	if length < 0 || length%2 != 0 {
		return "", fmt.Errorf("the contest stream is broken")
	}
	value, err := r.readBytes(int(length))
	if err != nil {
		return "", err
	}
	units := make([]uint16, 0, len(value)/2)
	for i := 0; i+1 < len(value); i += 2 {
		units = append(units, uint16(value[i])<<8|uint16(value[i+1]))
	}
	return string(utf16Decode(units)), nil
}

// readStringList reads a QStringList.
func (r *binaryReader) readStringList() ([]string, error) {
	count, err := r.readInt32()
	if err != nil {
		return nil, err
	}
	if count < 0 {
		return nil, fmt.Errorf("the contest stream is broken")
	}
	values := make([]string, 0, count)
	for i := int32(0); i < count; i++ {
		value, err := r.readString()
		if err != nil {
			return nil, err
		}
		values = append(values, value)
	}
	return values, nil
}

// readStringMap reads a QMap of strings.
func (r *binaryReader) readStringMap() (map[string]string, error) {
	count, err := r.readInt32()
	if err != nil {
		return nil, err
	}
	if count < 0 {
		return nil, fmt.Errorf("the contest stream is broken")
	}
	values := make(map[string]string, count)
	for i := int32(0); i < count; i++ {
		key, err := r.readString()
		if err != nil {
			return nil, err
		}
		value, err := r.readString()
		if err != nil {
			return nil, err
		}
		values[key] = value
	}
	return values, nil
}

// utf16Decode turns UTF-16 code units into a string.
func utf16Decode(units []uint16) []rune {
	runes := make([]rune, 0, len(units))
	for i := 0; i < len(units); i++ {
		unit := units[i]
		switch {
		case unit >= 0xD800 && unit < 0xDC00 && i+1 < len(units):
			next := units[i+1]
			if next >= 0xDC00 && next < 0xE000 {
				runes = append(runes, rune(0x10000+int(unit-0xD800)<<10+int(next-0xDC00)))
				i++
				continue
			}
			runes = append(runes, 0xFFFD)
		case unit >= 0xD800 && unit < 0xE000:
			runes = append(runes, 0xFFFD)
		default:
			runes = append(runes, rune(unit))
		}
	}
	return runes
}

// LooksLemonContestFile reports whether the file looks like a Lemon contest
// file.
func LooksLemonContestFile(path string) bool {
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return false
	}
	name := strings.ToLower(filepath.Base(path))
	return strings.HasSuffix(name, ".cdf") || strings.HasSuffix(name, ".json")
}

// trimJSON is a small helper that removes the trailing newline of a file.
func trimJSON(data []byte) []byte {
	return bytes.TrimSpace(data)
}
