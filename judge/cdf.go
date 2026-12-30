package main

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"os"
	"path/filepath"
	"sort"
	"unicode/utf16"
)

// This file writes a contest file in the classic binary format of Project
// Lemon (vendor/Lemon/lemon.cpp, Lemon::saveContest).
//
// The classic format is only kept for completeness: the Lemon GUI of
// LemonLime 0.3 and newer stores the contest as JSON and recognises the
// format by the first character of the file, so lemonjson.go is the format
// that is actually used. See the "export" command in main.go.
//
// The layout of the file is:
//
//   uint32  magic number (0x20111127)
//   uint32  qChecksum of the compressed data
//   uint32  length of the compressed data
//   bytes   qCompress(contest stream)
//
// Note that the classic Lemon writes the checksum as a 32 bit value but reads
// it back as a 16 bit value (vendor/Lemon/lemon.cpp and
// vendor/LemonLime/src/lemon.cpp), which shifts every following field. The
// file written here follows the writer of the upstream code, so the legacy
// format has the same problem upstream.
//
// The contest stream is a QDataStream in big endian byte order holding the
// contest title, the tasks with their test cases and the contestant list.

const magicNumber = 0x20111127

// qDataStream writes the subset of the QDataStream format that Lemon uses.
type qDataStream struct {
	buffer bytes.Buffer
}

func (s *qDataStream) writeUint32(value uint32) {
	var scratch [4]byte
	binary.BigEndian.PutUint32(scratch[:], value)
	s.buffer.Write(scratch[:])
}

func (s *qDataStream) writeInt32(value int32) {
	s.writeUint32(uint32(value))
}

func (s *qDataStream) writeBool(value bool) {
	if value {
		s.buffer.WriteByte(1)
		return
	}
	s.buffer.WriteByte(0)
}

// writeString writes a QString. Qt stores the length of the string in bytes
// followed by the UTF-16 code units in big endian order.
func (s *qDataStream) writeString(value string) {
	units := utf16.Encode([]rune(value))
	s.writeUint32(uint32(len(units) * 2))
	for _, unit := range units {
		var scratch [2]byte
		binary.BigEndian.PutUint16(scratch[:], unit)
		s.buffer.Write(scratch[:])
	}
}

// writeStringList writes a QStringList.
func (s *qDataStream) writeStringList(values []string) {
	s.writeUint32(uint32(len(values)))
	for _, value := range values {
		s.writeString(value)
	}
}

// writeStringMap writes a QMap<QString, QString>. Qt stores the entries in
// the order of the map, which is sorted by key.
func (s *qDataStream) writeStringMap(values map[string]string) {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool {
		return compareQString(keys[i], keys[j]) < 0
	})

	s.writeUint32(uint32(len(keys)))
	for _, key := range keys {
		s.writeString(key)
		s.writeString(values[key])
	}
}

// compareQString compares two strings the way QString does, which is by
// UTF-16 code unit.
func compareQString(left, right string) int {
	leftUnits := utf16.Encode([]rune(left))
	rightUnits := utf16.Encode([]rune(right))
	for i := 0; i < len(leftUnits) && i < len(rightUnits); i++ {
		if leftUnits[i] != rightUnits[i] {
			return int(leftUnits[i]) - int(rightUnits[i])
		}
	}
	return len(leftUnits) - len(rightUnits)
}

// qtCompress is the equivalent of Qt's qCompress: a four byte big endian
// header with the size of the uncompressed data followed by the zlib
// compressed data.
func qtCompress(data []byte) []byte {
	var output bytes.Buffer
	if len(data) == 0 {
		binary.Write(&output, binary.BigEndian, uint32(0))
		return output.Bytes()
	}

	compressor, err := zlib.NewWriterLevel(&output, zlib.DefaultCompression)
	if err != nil {
		return nil
	}
	if _, err := compressor.Write(data); err != nil {
		return nil
	}
	if err := compressor.Close(); err != nil {
		return nil
	}

	var header bytes.Buffer
	binary.Write(&header, binary.BigEndian, uint32(len(data)))
	return append(header.Bytes(), output.Bytes()...)
}

// qtChecksum is the equivalent of Qt's qChecksum, which is the standard
// CRC-32 (IEEE 802.3).
func qtChecksum(data []byte) uint32 {
	return crc32.ChecksumIEEE(data)
}

// buildContestStream serialises a contest the way Lemon's
// Contest::writeToStream does.
func buildContestStream(contest *Contest) []byte {
	stream := &qDataStream{}

	stream.writeString(contest.Title)
	stream.writeInt32(int32(len(contest.Problems)))

	for _, problem := range contest.Problems {
		stream.writeString(problem.Title)
		stream.writeString(problem.SourceFileName)
		stream.writeString(problem.SourceFileName + ".in")
		stream.writeString(problem.SourceFileName + ".out")
		stream.writeBool(true)
		stream.writeBool(true)
		stream.writeInt32(int32(taskTypeValue(problem.TaskType)))
		stream.writeInt32(int32(comparisonModeValue(problem.ComparisonMode)))
		stream.writeString(problem.DiffArguments)
		stream.writeInt32(int32(problem.RealPrecision))
		stream.writeString(filepath.ToSlash(problem.SpecialJudge))
		stream.writeStringMap(problem.CompilerConfiguration)
		stream.writeString(problem.AnswerFileExtension)
		stream.writeInt32(int32(len(problem.TestCases)))

		for _, testCase := range problem.TestCases {
			stream.writeInt32(int32(testCase.FullScore))
			stream.writeInt32(int32(testCase.TimeLimit))
			stream.writeInt32(int32(testCase.MemoryLimit))
			stream.writeStringList(toSlash(testCase.InputFiles))
			stream.writeStringList(toSlash(testCase.OutputFiles))
		}
	}

	// The contestant list is left empty on purpose. Lemon discovers the
	// contestants by reading the "source" directory when it opens a contest.
	stream.writeInt32(0)

	return stream.buffer.Bytes()
}

func toSlash(values []string) []string {
	converted := make([]string, 0, len(values))
	for _, value := range values {
		converted = append(converted, filepath.ToSlash(value))
	}
	return converted
}

// WriteContestFile writes the test.cdf file of a contest.
func WriteContestFile(contest *Contest, path string) error {
	compressed := qtCompress(buildContestStream(contest))
	if compressed == nil {
		return fmt.Errorf("cannot compress the contest")
	}

	var output bytes.Buffer
	binary.Write(&output, binary.BigEndian, uint32(magicNumber))
	binary.Write(&output, binary.BigEndian, qtChecksum(compressed))
	binary.Write(&output, binary.BigEndian, uint32(len(compressed)))
	output.Write(compressed)

	return os.WriteFile(path, output.Bytes(), 0o644)
}
