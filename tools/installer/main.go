// Command superlemon-setup installs the release of lemon-server.
//
// The binary is the packer and the installer at the same time:
//
//	superlemon-setup pack <payload directory> <output file>
//	superlemon-setup zip <payload directory> <output file>
//
// appends the payload of the release to a copy of the binary. The result is
// the installer: it takes the payload out of itself and puts it into place.
//
// Without the "pack" argument the binary installs the payload that is
// appended to it. That is what happens when the installer is started by
// double clicking it.
package main

import (
	"fmt"
	"os"
)

const name = "superlemon-release"

func main() {
	var err error

	if len(os.Args) > 1 && os.Args[1] == "pack" {
		err = pack(os.Args[2:])
	} else if len(os.Args) > 1 && os.Args[1] == "zip" {
		err = zipArchive(os.Args[2:])
	} else {
		err = run(os.Args[1:])
	}

	if err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", name, err)
		os.Exit(1)
	}
}

// usage prints what the installer can do.
func usage() {
	fmt.Printf(`%s - the installer of the release of lemon-server

Usage:
  %s                       install the release
  %s --dir DIRECTORY       install into another directory
  %s --uninstall           remove the installation
  %s --extract DIRECTORY    only unpack the release
  %s --help                print this text

Options:
  --dir DIRECTORY          the directory of the installation
  --no-path                do not add the command to the PATH
  --no-shortcut            do not create the entry in the start menu
  --no-uninstall-entry     do not add the entry to the programs and features
  --silent                 do not wait for the enter key at the end
`, name, name, name, name, name, name)
}
