package main

import (
	"archive/zip"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// options are the things the user can ask the installer to do.
type options struct {
	directory      string
	uninstall      bool
	extract        string
	addPath        bool
	shortcut       bool
	uninstallEntry bool
	silent         bool
}

// errHelp says that the user asked for the text of the help.
var errHelp = errors.New("help")

// run does what the user asked the installer to do.
func run(args []string) error {
	settings, err := parseOptions(args)
	if err != nil {
		if errors.Is(err, errHelp) {
			usage()
			return nil
		}
		return err
	}

	if settings.uninstall {
		return uninstall(settings)
	}

	reader, file, err := payload()
	if err != nil {
		return err
	}
	defer file.Close()

	info, err := readMetadata(reader)
	if err != nil {
		return err
	}

	if settings.extract != "" {
		directory, err := filepath.Abs(settings.extract)
		if err != nil {
			return err
		}
		if err := extract(reader, directory); err != nil {
			return err
		}
		fmt.Printf("the release was unpacked into %s\n", directory)
		return nil
	}

	directory, err := installDirectory(settings.directory)
	if err != nil {
		return err
	}

	return install(reader, info, directory, settings)
}

// parseOptions reads the arguments of the installer.
func parseOptions(args []string) (options, error) {
	settings := options{
		addPath:        true,
		shortcut:       true,
		uninstallEntry: true,
	}

	for index := 0; index < len(args); index++ {
		argument := args[index]

		switch {
		case argument == "--help" || argument == "-h" || argument == "-?":
			return settings, errHelp
		case argument == "--uninstall":
			settings.uninstall = true
		case argument == "--no-path":
			settings.addPath = false
		case argument == "--no-shortcut":
			settings.shortcut = false
		case argument == "--no-uninstall-entry":
			settings.uninstallEntry = false
		case argument == "--silent":
			settings.silent = true
		case argument == "--dir" || argument == "--extract":
			if index+1 >= len(args) {
				return settings, fmt.Errorf("%s needs a directory", argument)
			}
			index++
			if argument == "--dir" {
				settings.directory = args[index]
			} else {
				settings.extract = args[index]
			}
		case strings.HasPrefix(argument, "--dir="):
			settings.directory = strings.TrimPrefix(argument, "--dir=")
		case strings.HasPrefix(argument, "--extract="):
			settings.extract = strings.TrimPrefix(argument, "--extract=")
		default:
			return settings, fmt.Errorf("unknown option %q", argument)
		}
	}

	return settings, nil
}

// install puts the release in place and makes the command available.
func install(reader *zip.Reader, info metadata, directory string, settings options) error {
	if err := os.MkdirAll(directory, 0o755); err != nil {
		return err
	}

	if err := extract(reader, directory); err != nil {
		return err
	}

	// The copy of the installer is the program that removes the release
	// later, so the entry in the list of the installed programs works.
	if err := copyUninstaller(directory); err != nil {
		return err
	}

	// The demo contest gives the new command something to start with, so
	// that the first start of the server works right away.
	if err := createDemoContest(directory); err != nil {
		return err
	}

	problems := []string{}

	if settings.addPath {
		if err := addToPath(filepath.Join(directory, "bin")); err != nil {
			problems = append(problems, "cannot add the command to the PATH: "+err.Error())
		}
	}

	if settings.shortcut {
		if err := createShortcut(directory); err != nil {
			problems = append(problems, "cannot add the entry to the start menu: "+err.Error())
		}
	}

	if settings.uninstallEntry {
		if err := writeUninstallEntry(directory, info); err != nil {
			problems = append(problems, "cannot add the entry to the list of the programs: "+err.Error())
		}
	}

	fmt.Printf("%s %s was installed into %s\n", info.Name, info.Version, directory)
	fmt.Println()
	fmt.Println("Open a command line, go into the directory of your contest and")
	fmt.Println("run \"superlemon\". The server starts and reads the contest file of")
	fmt.Println("that directory. A new contest is created when there is none.")
	fmt.Println()

	for _, problem := range problems {
		fmt.Println("warning: " + problem)
	}

	waitForEnter(settings.silent)
	return nil
}

// uninstall removes the installation.
func uninstall(settings options) error {
	directory, err := uninstallDirectory(settings.directory)
	if err != nil {
		return err
	}

	if _, err := os.Stat(directory); err != nil {
		return fmt.Errorf("%s is not installed", directory)
	}

	problems := []string{}

	if err := removeFromPath(filepath.Join(directory, "bin")); err != nil {
		problems = append(problems, "cannot remove the command from the PATH: "+err.Error())
	}
	if err := removeShortcut(directory); err != nil {
		problems = append(problems, "cannot remove the entry of the start menu: "+err.Error())
	}
	if err := removeUninstallEntry(); err != nil {
		problems = append(problems, "cannot remove the entry of the list of the programs: "+err.Error())
	}

	for _, problem := range problems {
		fmt.Println("warning: " + problem)
	}

	if err := removeDirectory(directory); err != nil {
		return err
	}

	fmt.Printf("superlemon was removed from %s\n", directory)
	waitForEnter(settings.silent)
	return nil
}

// uninstallDirectory returns the directory that is removed.
//
// The copy of the installer inside of an installation removes the
// installation it lies in. Every other program removes the directory of the
// default installation.
func uninstallDirectory(given string) (string, error) {
	if given != "" {
		return filepath.Abs(given)
	}

	self, err := os.Executable()
	if err == nil {
		base := strings.ToLower(filepath.Base(self))
		if base == "remove" || base == "remove.exe" {
			return filepath.Dir(self), nil
		}
	}

	return installDirectory(given)
}

// waitForEnter keeps the window of the installer open.
//
// The installer is started by double clicking it, so the window would
// close right away and the user would not read what happened.
func waitForEnter(silent bool) {
	if silent {
		return
	}

	fmt.Print("press enter to close...")
	buffer := make([]byte, 1)
	_, _ = os.Stdin.Read(buffer)
}

// createDemoContest copies the demo contest into the installation.
//
// The demo is the contest that the entry of the start menu starts.
func createDemoContest(directory string) error {
	template := filepath.Join(directory, "samples", "contest")
	if _, err := os.Stat(template); err != nil {
		// The release does not hold a demo contest, that is not an error.
		return nil
	}

	target := filepath.Join(directory, "contest")
	if _, err := os.Stat(target); err == nil {
		// The contest is already there, it is not overwritten.
		return nil
	}

	return copyTree(template, target)
}

// copyTree copies a directory with all the files in it.
//
// The files that are already there are kept, so that the data of a contest
// is never lost.
func copyTree(source string, target string) error {
	return filepath.Walk(source, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		relative, err := filepath.Rel(source, path)
		if err != nil {
			return err
		}
		destination := filepath.Join(target, relative)

		if info.IsDir() {
			return os.MkdirAll(destination, 0o755)
		}

		if _, err := os.Stat(destination); err == nil {
			// The file is already there, it is not overwritten.
			return nil
		}

		if err := os.MkdirAll(filepath.Dir(destination), 0o755); err != nil {
			return err
		}

		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(destination, data, 0o644)
	})
}
