//go:build !windows

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// installDirectory returns the directory the release is put into.
//
// The release is installed for the user that starts the installer, so no
// administrator is needed and the files do not touch the other users.
func installDirectory(given string) (string, error) {
	if given != "" {
		return filepath.Abs(given)
	}

	base, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}

	return filepath.Join(base, ".local", "share", "superlemon"), nil
}

// commandDirectory returns the directory that holds the commands of the
// user, it is in the PATH of most systems.
func commandDirectory() (string, error) {
	base, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, ".local", "bin"), nil
}

// addToPath puts the command into the directory of the commands of the
// user.
//
// The directory is in the PATH of most systems already. When it is not,
// the path of the shell profile is changed.
func addToPath(bin string) error {
	directory, err := commandDirectory()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(directory, 0o755); err != nil {
		return err
	}

	link := filepath.Join(directory, "superlemon")
	if err := replaceLink(link, filepath.Join(bin, "superlemon")); err != nil {
		return err
	}

	if pathHasDirectory(os.Getenv("PATH"), directory) {
		return nil
	}
	return appendToProfile(directory)
}

// removeFromPath takes the command out of the directory of the commands
// of the user.
func removeFromPath(bin string) error {
	directory, err := commandDirectory()
	if err != nil {
		return err
	}

	link := filepath.Join(directory, "superlemon")
	if _, err := os.Lstat(link); err == nil {
		if err := os.Remove(link); err != nil {
			return err
		}
	}

	return nil
}

// replaceLink points a link at a file.
func replaceLink(link string, target string) error {
	if _, err := os.Lstat(link); err == nil {
		if err := os.Remove(link); err != nil {
			return err
		}
	}
	return os.Symlink(target, link)
}

// pathHasDirectory tells whether the PATH holds a directory.
func pathHasDirectory(value string, directory string) bool {
	for _, entry := range strings.Split(value, ":") {
		if entry == directory {
			return true
		}
	}
	return false
}

// appendToProfile adds the directory of the commands to the profile of
// the shell.
func appendToProfile(directory string) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}

	for _, name := range []string{".profile", ".bashrc"} {
		file := filepath.Join(home, name)
		content, err := os.ReadFile(file)
		if err != nil {
			continue
		}
		if strings.Contains(string(content), directory) {
			return nil
		}

		line := fmt.Sprintf("\nexport PATH=\"$PATH:%s\"\n", directory)
		file, err = os.OpenFile(file, os.O_APPEND|os.O_WRONLY, 0o644)
		if err != nil {
			continue
		}
		_, err = file.WriteString(line)
		file.Close()
		return err
	}

	return nil
}

// applicationsDirectory returns the directory of the entries of the
// desktop of the user.
func applicationsDirectory() (string, error) {
	base, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, ".local", "share", "applications"), nil
}

// createShortcut adds the entry to the menu of the programs.
func createShortcut(directory string) error {
	folder, err := applicationsDirectory()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(folder, 0o755); err != nil {
		return err
	}

	contest := filepath.Join(directory, "contest")
	content := fmt.Sprintf(`[Desktop Entry]
Type=Application
Name=superlemon
Comment=Start a contest with superlemon
Exec=%s --dir %s
Path=%s
Terminal=true
Categories=Development;
`, filepath.Join(directory, "bin", "superlemon"), contest, contest)

	return os.WriteFile(filepath.Join(folder, "superlemon.desktop"), []byte(content), 0o644)
}

// removeShortcut takes the entry out of the menu of the programs.
func removeShortcut(directory string) error {
	folder, err := applicationsDirectory()
	if err != nil {
		return err
	}

	file := filepath.Join(folder, "superlemon.desktop")
	if _, err := os.Stat(file); err != nil {
		return nil
	}
	return os.Remove(file)
}

// writeUninstallEntry adds the release to the list of the installed
// programs of the desktop.
func writeUninstallEntry(directory string, info metadata) error {
	folder, err := applicationsDirectory()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(folder, 0o755); err != nil {
		return err
	}

	content := fmt.Sprintf(`[Desktop Entry]
Type=Application
Name=Uninstall %s
Comment=Remove %s
Exec=%s --uninstall --silent
Icon=system-software-install
NoDisplay=false
`, info.Name, info.Name, filepath.Join(directory, "uninstall"))

	return os.WriteFile(filepath.Join(folder, "superlemon-uninstall.desktop"), []byte(content), 0o644)
}

// removeUninstallEntry takes the release out of the list of the installed
// programs of the desktop.
func removeUninstallEntry() error {
	folder, err := applicationsDirectory()
	if err != nil {
		return err
	}

	file := filepath.Join(folder, "superlemon-uninstall.desktop")
	if _, err := os.Stat(file); err != nil {
		return nil
	}
	return os.Remove(file)
}

// copyUninstaller puts a copy of the installer into the installation.
//
// The copy is the program that the list of the installed programs calls to
// remove the release.
func copyUninstaller(directory string) error {
	self, err := os.Executable()
	if err != nil {
		return err
	}

	data, err := os.ReadFile(self)
	if err != nil {
		return err
	}

	return os.WriteFile(filepath.Join(directory, "remove"), data, 0o755)
}

// removeDirectory deletes the installation.
func removeDirectory(directory string) error {
	return os.RemoveAll(directory)
}
