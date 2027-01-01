package main

import (
	"archive/zip"
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
)

func TestParseOptions(t *testing.T) {
	settings, err := parseOptions([]string{
		"--dir", "C:\\contests",
		"--no-path",
		"--no-shortcut",
		"--no-uninstall-entry",
		"--silent",
	})
	if err != nil {
		t.Fatalf("parseOptions: %v", err)
	}

	if settings.directory != "C:\\contests" {
		t.Errorf("directory = %q", settings.directory)
	}
	if settings.addPath || settings.shortcut || settings.uninstallEntry {
		t.Errorf("the switches of the options were not read: %+v", settings)
	}
	if !settings.silent {
		t.Error("silent was not read")
	}
	if settings.uninstall {
		t.Error("uninstall was set")
	}
}

func TestParseOptionsWithEquals(t *testing.T) {
	settings, err := parseOptions([]string{"--dir=C:\\contests", "--extract=D:\\out"})
	if err != nil {
		t.Fatalf("parseOptions: %v", err)
	}
	if settings.directory != "C:\\contests" {
		t.Errorf("directory = %q", settings.directory)
	}
	if settings.extract != "D:\\out" {
		t.Errorf("extract = %q", settings.extract)
	}
}

func TestParseOptionsHelp(t *testing.T) {
	_, err := parseOptions([]string{"--help"})
	if !errors.Is(err, errHelp) {
		t.Errorf("the help was not asked for: %v", err)
	}
}

func TestParseOptionsUnknown(t *testing.T) {
	if _, err := parseOptions([]string{"--nonsense"}); err == nil {
		t.Error("an unknown option was accepted")
	}
}

func TestParseOptionsMissingValue(t *testing.T) {
	if _, err := parseOptions([]string{"--dir"}); err == nil {
		t.Error("a missing value was accepted")
	}
}

// TestZipAndExtract puts a directory into a zip and takes it out again.
func TestZipAndExtract(t *testing.T) {
	source := t.TempDir()
	target := t.TempDir()

	write := func(name string, content string) {
		path := filepath.Join(source, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	write("install.json", `{"name":"superlemon"}`)
	write("bin/lemon-judge.exe", "binary")
	write("server/lib/config.js", "module.exports = {};")

	data, err := zipDirectory(source)
	if err != nil {
		t.Fatalf("zipDirectory: %v", err)
	}

	reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("zip.NewReader: %v", err)
	}

	names := []string{}
	for _, file := range reader.File {
		names = append(names, file.Name)
	}
	sort.Strings(names)
	expected := []string{"bin/lemon-judge.exe", "install.json", "server/lib/config.js"}
	if !reflect.DeepEqual(names, expected) {
		t.Errorf("the names in the zip are %v, expected %v", names, expected)
	}

	if err := extract(reader, target); err != nil {
		t.Fatalf("extract: %v", err)
	}

	content, err := os.ReadFile(filepath.Join(target, "server", "lib", "config.js"))
	if err != nil {
		t.Fatal(err)
	}
	if string(content) != "module.exports = {};" {
		t.Errorf("the file holds %q", string(content))
	}
}

// TestExtractOutsideOfTheDirectory makes sure that a file of the payload
// cannot write outside of the directory of the installation.
func TestExtractOutsideOfTheDirectory(t *testing.T) {
	source := t.TempDir()
	target := t.TempDir()

	path := filepath.Join(source, "escape.txt")
	if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	data, err := zipDirectory(source)
	if err != nil {
		t.Fatal(err)
	}

	reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}

	// The name of the file is changed to the way out of the directory.
	reader.File[0].Name = "../escape.txt"
	if err := extract(reader, target); err == nil {
		t.Error("a file outside of the directory was written")
	}
}

// TestCopyTree copies a directory and does not overwrite the files that are
// already there.
func TestCopyTree(t *testing.T) {
	source := t.TempDir()
	target := t.TempDir()

	if err := os.MkdirAll(filepath.Join(source, "data", "A"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "data", "A", "1.in"), []byte("1 2"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(target, "data", "A"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(target, "data", "A", "1.in"), []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := copyTree(source, target); err != nil {
		t.Fatalf("copyTree: %v", err)
	}

	content, err := os.ReadFile(filepath.Join(target, "data", "A", "1.in"))
	if err != nil {
		t.Fatal(err)
	}
	if string(content) != "keep" {
		t.Errorf("the file was overwritten: %q", string(content))
	}
}

// TestFindPayload finds the place of the payload inside of the installer.
func TestFindPayload(t *testing.T) {
	source := t.TempDir()
	if err := os.WriteFile(filepath.Join(source, "install.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}

	archive, err := zipDirectory(source)
	if err != nil {
		t.Fatal(err)
	}

	stub := []byte("this is the program that installs the release")
	full := append(append([]byte{}, stub...), archive...)

	path := filepath.Join(t.TempDir(), "superlemon-release.exe")
	if err := os.WriteFile(path, full, 0o755); err != nil {
		t.Fatal(err)
	}

	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil {
		t.Fatal(err)
	}

	start, err := findPayload(file, info.Size())
	if err != nil {
		t.Fatalf("findPayload: %v", err)
	}
	if start != int64(len(stub)) {
		t.Errorf("the payload starts at %d, expected %d", start, len(stub))
	}
}

// TestFindPayloadWithoutPayload makes sure that a program without a release
// inside of it is told so.
func TestFindPayloadWithoutPayload(t *testing.T) {
	path := filepath.Join(t.TempDir(), "superlemon-release.exe")
	if err := os.WriteFile(path, []byte(strings.Repeat("x", 100)), 0o755); err != nil {
		t.Fatal(err)
	}

	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil {
		t.Fatal(err)
	}

	if _, err := findPayload(file, info.Size()); err == nil {
		t.Error("a program without a release was taken for an installer")
	}
}
