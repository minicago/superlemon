//go:build windows

package main

import (
	"encoding/base64"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"unicode/utf16"
)

// uninstallKey is the key of the release in the list of the installed
// programs of Windows.
const uninstallKey = `Software\Microsoft\Windows\CurrentVersion\Uninstall\superlemon`

// installDirectory returns the directory the release is put into.
//
// The release is installed for the user that starts the installer, so no
// administrator is needed and the files do not touch the other users.
func installDirectory(given string) (string, error) {
	if given != "" {
		return filepath.Abs(given)
	}

	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		base = os.Getenv("USERPROFILE")
	}
	if base == "" {
		return "", fmt.Errorf("cannot find the directory of the user")
	}

	return filepath.Join(base, "Programs", "superlemon"), nil
}

// runPowerShell runs a script of PowerShell.
//
// The script is handed over in the encoded form, so that the quotes and the
// lines of it do not need any escaping.
func runPowerShell(script string, environment []string) error {
	units := utf16.Encode([]rune(script))
	encoded := make([]byte, len(units)*2)
	for index, unit := range units {
		encoded[index*2] = byte(unit)
		encoded[index*2+1] = byte(unit >> 8)
	}

	process := exec.Command("powershell.exe",
		"-NoProfile",
		"-NonInteractive",
		"-ExecutionPolicy", "Bypass",
		"-EncodedCommand", base64.StdEncoding.EncodeToString(encoded),
	)
	process.Env = append(os.Environ(), environment...)
	process.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}

	if output, err := process.CombinedOutput(); err != nil {
		text := strings.TrimSpace(string(output))
		if text == "" {
			return err
		}
		return fmt.Errorf("%s", text)
	}

	return nil
}

// addToPath puts the directory of the command into the PATH of the user.
func addToPath(bin string) error {
	key, err := openKey(`Environment`, syscall.KEY_READ)
	if err != nil {
		return err
	}
	defer syscall.RegCloseKey(key)

	current, err := readRegistryString(key, "Path")
	if err != nil && err != syscall.ERROR_FILE_NOT_FOUND {
		return err
	}

	entries := splitPath(current)
	for _, entry := range entries {
		if samePath(entry, bin) {
			broadcastEnvironmentChange()
			return nil
		}
	}

	updated := strings.Join(append(entries, bin), ";")
	if err := writeRegistryValue("Environment", "Path", updated, "ExpandString"); err != nil {
		return err
	}

	broadcastEnvironmentChange()
	return nil
}

// removeFromPath takes the directory of the command out of the PATH.
func removeFromPath(bin string) error {
	key, err := openKey(`Environment`, syscall.KEY_READ)
	if err != nil {
		return err
	}
	defer syscall.RegCloseKey(key)

	current, err := readRegistryString(key, "Path")
	if err != nil {
		if err == syscall.ERROR_FILE_NOT_FOUND {
			return nil
		}
		return err
	}

	entries := splitPath(current)
	kept := []string{}
	for _, entry := range entries {
		if !samePath(entry, bin) {
			kept = append(kept, entry)
		}
	}

	if len(kept) == len(entries) {
		return nil
	}

	if err := writeRegistryValue("Environment", "Path", strings.Join(kept, ";"), "ExpandString"); err != nil {
		return err
	}

	broadcastEnvironmentChange()
	return nil
}

// splitPath splits the value of the PATH into its entries.
func splitPath(value string) []string {
	entries := []string{}
	for _, entry := range strings.Split(value, ";") {
		entry = strings.TrimSpace(entry)
		if entry != "" {
			entries = append(entries, entry)
		}
	}
	return entries
}

// samePath tells whether two entries of the PATH are the same directory.
func samePath(left string, right string) bool {
	clean := func(value string) string {
		value = strings.TrimSpace(value)
		value = strings.Trim(value, `"`)
		return strings.TrimRight(strings.ToLower(filepath.Clean(value)), `\/`)
	}
	return clean(left) == clean(right)
}

// openKey opens a key of the registry of the user.
func openKey(path string, access uint32) (syscall.Handle, error) {
	subkey, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return 0, err
	}

	var key syscall.Handle
	if err := syscall.RegOpenKeyEx(syscall.HKEY_CURRENT_USER, subkey, 0, access, &key); err != nil {
		return 0, err
	}
	return key, nil
}

// readRegistryString reads a string value of the registry.
func readRegistryString(key syscall.Handle, name string) (string, error) {
	value, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return "", err
	}

	var kind uint32
	var size uint32

	if err := syscall.RegQueryValueEx(key, value, nil, &kind, nil, &size); err != nil {
		return "", err
	}
	if size == 0 {
		return "", nil
	}

	buffer := make([]byte, size)
	if err := syscall.RegQueryValueEx(key, value, nil, &kind, &buffer[0], &size); err != nil {
		return "", err
	}

	return strings.TrimRight(decodeUTF16(buffer), "\x00"), nil
}

// decodeUTF16 turns the bytes of a string of the registry into a string.
func decodeUTF16(buffer []byte) string {
	units := make([]uint16, 0, len(buffer)/2)
	for index := 0; index+1 < len(buffer); index += 2 {
		units = append(units, uint16(buffer[index])|uint16(buffer[index+1])<<8)
	}
	return syscall.UTF16ToString(units)
}

// writeRegistryValue writes a value into the registry of the user.
//
// The value is written by PowerShell. The standard library of Go cannot
// write into the registry, and the way of PowerShell keeps the type of the
// value, so that the PATH stays a path that Windows expands.
func writeRegistryValue(key string, name string, value string, kind string) error {
	script := `
$key = 'HKCU:\' + $env:SUPERLEMON_KEY
New-ItemProperty -Path $key -Name $env:SUPERLEMON_NAME -Value $env:SUPERLEMON_VALUE -PropertyType $env:SUPERLEMON_KIND -Force | Out-Null
`
	return runPowerShell(script, []string{
		"SUPERLEMON_KEY=" + key,
		"SUPERLEMON_NAME=" + name,
		"SUPERLEMON_VALUE=" + value,
		"SUPERLEMON_KIND=" + kind,
	})
}

// createRegistryKey makes a key of the registry of the user.
func createRegistryKey(key string) error {
	script := `
$key = 'HKCU:\' + $env:SUPERLEMON_KEY
New-Item -Path $key -Force | Out-Null
`
	return runPowerShell(script, []string{"SUPERLEMON_KEY=" + key})
}

// deleteRegistryKey removes a key of the registry of the user.
func deleteRegistryKey(key string) error {
	script := `
$key = 'HKCU:\' + $env:SUPERLEMON_KEY
Remove-Item -Path $key -Recurse -Force -ErrorAction SilentlyContinue
`
	return runPowerShell(script, []string{"SUPERLEMON_KEY=" + key})
}

// broadcastEnvironmentChange tells the other programs that the PATH has
// changed, so that a new command line finds the command.
func broadcastEnvironmentChange() {
	script := `
$code = '[DllImport("user32.dll", SetLastError = true, CharSet = CharSet.Auto)]'
$code += [Environment]::NewLine
$code += 'public static extern IntPtr SendMessageTimeout(IntPtr hWnd, uint Msg, UIntPtr wParam, string lParam, uint fuFlags, uint uTimeout, out UIntPtr lpdwResult);'
if (-not ('Env.Superlemon' -as [type])) {
    Add-Type -Namespace Env -Name Superlemon -MemberDefinition $code
}
$result = [UIntPtr]::Zero
[Env.Superlemon]::SendMessageTimeout([IntPtr]0xffff, 0x1a, [UIntPtr]::Zero, 'Environment', 0x2, 5000, [ref]$result) | Out-Null
`
	// The other programs do not have to know about the change, so a failure
	// here is not worth a warning.
	_ = runPowerShell(script, nil)
}

// startMenuDirectory returns the directory of the start menu of the user.
func startMenuDirectory() (string, error) {
	base := os.Getenv("APPDATA")
	if base == "" {
		return "", fmt.Errorf("cannot find the start menu of the user")
	}
	return filepath.Join(base, "Microsoft", "Windows", "Start Menu", "Programs"), nil
}

// shortcutPath returns the file of the entry in the start menu.
func shortcutPath() (string, error) {
	directory, err := startMenuDirectory()
	if err != nil {
		return "", err
	}
	return filepath.Join(directory, "superlemon.lnk"), nil
}

// createShortcut adds the entry of the start menu.
//
// The entry starts the demo contest of the installation.
func createShortcut(directory string) error {
	target, err := shortcutPath()
	if err != nil {
		return err
	}

	command := filepath.Join(directory, "bin", "superlemon.cmd")
	contest := filepath.Join(directory, "contest")

	script := `
$shell = New-Object -ComObject WScript.Shell
$link = $shell.CreateShortcut($env:SUPERLEMON_LINK)
$link.TargetPath = $env:SUPERLEMON_COMMAND
$link.Arguments = $env:SUPERLEMON_ARGUMENTS
$link.WorkingDirectory = $env:SUPERLEMON_WORKING
$link.Description = $env:SUPERLEMON_DESCRIPTION
$link.Save()
`

	return runPowerShell(script, []string{
		"SUPERLEMON_LINK=" + target,
		"SUPERLEMON_COMMAND=cmd.exe",
		"SUPERLEMON_ARGUMENTS=/k \"" + command + "\" --dir \"" + contest + "\"",
		"SUPERLEMON_WORKING=" + contest,
		"SUPERLEMON_DESCRIPTION=Start a contest with superlemon",
	})
}

// removeShortcut takes the entry of the start menu away.
func removeShortcut(directory string) error {
	target, err := shortcutPath()
	if err != nil {
		return err
	}
	if _, err := os.Stat(target); err != nil {
		return nil
	}
	return os.Remove(target)
}

// writeUninstallEntry adds the release to the list of the installed
// programs of Windows.
func writeUninstallEntry(directory string, info metadata) error {
	if err := createRegistryKey(uninstallKey); err != nil {
		return err
	}

	values := []struct {
		name  string
		value string
	}{
		{"DisplayName", info.Name},
		{"DisplayVersion", info.Version},
		{"Publisher", info.Publisher},
		{"HomePage", info.Homepage},
		{"InstallLocation", directory},
		{"UninstallString", uninstallerCommand(directory)},
		{"QuietUninstallString", uninstallerCommand(directory)},
		{"DisplayIcon", filepath.Join(directory, "bin", "superlemon.cmd")},
	}

	for _, item := range values {
		if err := writeRegistryValue(uninstallKey, item.name, item.value, "String"); err != nil {
			return err
		}
	}

	for _, name := range []string{"NoModify", "NoRepair"} {
		if err := writeRegistryValue(uninstallKey, name, "1", "DWord"); err != nil {
			return err
		}
	}

	return nil
}

// uninstallerCommand is the command that removes the release.
//
// The name of the file must not hold the words "setup", "install" or
// "update". Windows asks for the rights of an administrator for such a
// file, even when the program does not need them.
func uninstallerCommand(directory string) string {
	return `"` + filepath.Join(directory, "remove.exe") + `" --uninstall --silent`
}

// removeUninstallEntry takes the release out of the list of the installed
// programs of Windows.
func removeUninstallEntry() error {
	return deleteRegistryKey(uninstallKey)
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

	return os.WriteFile(filepath.Join(directory, "remove.exe"), data, 0o755)
}

// removeDirectory deletes the installation.
//
// The installer is still running, so the deletion is done by a command that
// waits a moment and deletes the directory afterwards.
func removeDirectory(directory string) error {
	script := filepath.Join(os.TempDir(), fmt.Sprintf("superlemon-remove-%d.cmd", os.Getpid()))
	content := fmt.Sprintf("@echo off\r\nping -n 3 127.0.0.1 > nul\r\nrmdir /s /q \"%s\"\r\n", directory)
	if err := os.WriteFile(script, []byte(content), 0o755); err != nil {
		return err
	}

	process := exec.Command("cmd.exe", "/c", script)
	process.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	if err := process.Start(); err != nil {
		return err
	}
	_ = process.Process.Release()

	return nil
}
