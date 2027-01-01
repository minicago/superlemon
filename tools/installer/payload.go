package main

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// The payload of the release is a zip file that is appended to the binary.
// The installer finds it by looking for the end of the central directory of
// the zip. That record holds the size and the place of the directory, so
// the place of the zip itself is known as well.

// zipEndSignature is the signature of the end of the central directory of a
// zip file.
const zipEndSignature = 0x06054b50

// metadataName is the file of the payload that holds the information about
// the release.
const metadataName = "install.json"

// pack writes a self extracting installer.
//
// The payload is the directory that holds the files of the release. The
// result is a copy of this binary with the payload appended to it.
func pack(args []string) error {
	if len(args) != 2 {
		return fmt.Errorf("usage: %s pack <payload directory> <output file>", name)
	}
	source, output := args[0], args[1]

	self, err := os.Executable()
	if err != nil {
		return fmt.Errorf("cannot find the installer: %w", err)
	}

	archive, err := zipDirectory(source)
	if err != nil {
		return err
	}

	stub, err := os.ReadFile(self)
	if err != nil {
		return fmt.Errorf("cannot read the installer: %w", err)
	}

	if directory := filepath.Dir(output); directory != "" {
		if err := os.MkdirAll(directory, 0o755); err != nil {
			return err
		}
	}

	file, err := os.OpenFile(output, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	defer file.Close()

	if _, err := file.Write(stub); err != nil {
		return err
	}
	if _, err := file.Write(archive); err != nil {
		return err
	}

	fmt.Printf("wrote %s (%.1f MiB)\n", output, float64(len(stub)+len(archive))/1024/1024)
	return nil
}

// zipArchive writes a directory into a zip file.
//
// The names of the files in the zip use the slash of Unix, so that the zip
// can be unpacked on every system.
func zipArchive(args []string) error {
	if len(args) != 2 {
		return fmt.Errorf("usage: %s zip <payload directory> <output file>", name)
	}
	source, output := args[0], args[1]

	data, err := zipDirectory(source)
	if err != nil {
		return err
	}

	if directory := filepath.Dir(output); directory != "" {
		if err := os.MkdirAll(directory, 0o755); err != nil {
			return err
		}
	}

	if err := os.WriteFile(output, data, 0o644); err != nil {
		return err
	}

	fmt.Printf("wrote %s (%.1f MiB)\n", output, float64(len(data))/1024/1024)
	return nil
}

// zipDirectory puts a directory into a zip file.
func zipDirectory(directory string) ([]byte, error) {
	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)

	err := filepath.Walk(directory, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			return nil
		}

		relative, err := filepath.Rel(directory, path)
		if err != nil {
			return err
		}
		relative = filepath.ToSlash(relative)

		entry, err := writer.Create(relative)
		if err != nil {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		_, err = entry.Write(data)
		return err
	})
	if err != nil {
		return nil, err
	}

	if err := writer.Close(); err != nil {
		return nil, err
	}

	return buffer.Bytes(), nil
}

// payload returns the files of the release that are appended to the binary.
//
// The reader of the zip reads the files when they are asked for, so the file
// of the installer has to stay open. The caller closes it.
func payload() (*zip.Reader, *os.File, error) {
	self, err := os.Executable()
	if err != nil {
		return nil, nil, fmt.Errorf("cannot find the installer: %w", err)
	}

	file, err := os.Open(self)
	if err != nil {
		return nil, nil, fmt.Errorf("cannot read the installer: %w", err)
	}

	info, err := file.Stat()
	if err != nil {
		file.Close()
		return nil, nil, err
	}

	start, err := findPayload(file, info.Size())
	if err != nil {
		file.Close()
		return nil, nil, err
	}

	reader, err := zip.NewReader(io.NewSectionReader(file, start, info.Size()-start), info.Size()-start)
	if err != nil {
		file.Close()
		return nil, nil, fmt.Errorf("cannot read the payload: %w", err)
	}

	return reader, file, nil
}

// findPayload returns the place where the payload starts inside the file.
//
// The end of the central directory of the zip holds the size and the place
// of the directory, and the directory ends where the record starts. The
// difference is the place where the zip begins.
func findPayload(file *os.File, size int64) (int64, error) {
	// The record is 22 bytes long and the comment of the zip may be
	// 65535 bytes long.
	const window = 22 + 0xffff

	from := size - window
	if from < 0 {
		from = 0
	}

	buffer := make([]byte, size-from)
	if _, err := file.ReadAt(buffer, from); err != nil && err != io.EOF {
		return 0, err
	}

	for index := len(buffer) - 22; index >= 0; index-- {
		if binary.LittleEndian.Uint32(buffer[index:]) != zipEndSignature {
			continue
		}

		centralSize := int64(binary.LittleEndian.Uint32(buffer[index+12:]))
		centralOffset := int64(binary.LittleEndian.Uint32(buffer[index+16:]))
		start := from + int64(index) - centralSize - centralOffset
		if start >= 0 {
			return start, nil
		}
	}

	return 0, fmt.Errorf("the installer does not hold a release")
}

// metadata is the information about the release that the build writes into
// the payload.
type metadata struct {
	Name      string `json:"name"`
	Version   string `json:"version"`
	Publisher string `json:"publisher"`
	Homepage  string `json:"homepage"`
	Command   string `json:"command"`
}

// readMetadata reads the information about the release from the payload.
func readMetadata(reader *zip.Reader) (metadata, error) {
	info := metadata{}

	for _, file := range reader.File {
		if file.Name != metadataName {
			continue
		}

		stream, err := file.Open()
		if err != nil {
			return info, err
		}
		defer stream.Close()

		data, err := io.ReadAll(stream)
		if err != nil {
			return info, err
		}
		if err := json.Unmarshal(data, &info); err != nil {
			return info, err
		}
		return info, nil
	}

	return info, fmt.Errorf("the payload does not hold %s", metadataName)
}

// extract writes the payload into a directory.
func extract(reader *zip.Reader, directory string) error {
	for _, file := range reader.File {
		if strings.HasSuffix(file.Name, "/") {
			continue
		}

		target := filepath.Join(directory, filepath.FromSlash(file.Name))
		if !strings.HasPrefix(target, filepath.Clean(directory)+string(os.PathSeparator)) {
			return fmt.Errorf("the payload holds a file outside of the directory: %s", file.Name)
		}

		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}

		stream, err := file.Open()
		if err != nil {
			return err
		}

		out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
		if err != nil {
			stream.Close()
			return err
		}

		_, err = io.Copy(out, stream)
		stream.Close()
		out.Close()
		if err != nil {
			return err
		}
	}

	return nil
}
