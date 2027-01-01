//go:build windows

package main

import "testing"

func TestSplitPath(t *testing.T) {
	entries := splitPath(`C:\Windows;C:\Program Files;C:\Tools;;`)
	expected := []string{`C:\Windows`, `C:\Program Files`, `C:\Tools`}

	if len(entries) != len(expected) {
		t.Fatalf("the entries are %v, expected %v", entries, expected)
	}
	for index, entry := range entries {
		if entry != expected[index] {
			t.Errorf("the entry %d is %q, expected %q", index, entry, expected[index])
		}
	}
}

func TestSplitPathOfNothing(t *testing.T) {
	if entries := splitPath(""); len(entries) != 0 {
		t.Errorf("the entries are %v, expected none", entries)
	}
}

func TestSamePath(t *testing.T) {
	same := [][2]string{
		{`C:\Tools\bin`, `c:\tools\bin`},
		{`C:\Tools\bin\`, `C:\Tools\bin`},
		{`"C:\Tools\bin"`, `C:\Tools\bin`},
	}
	for _, pair := range same {
		if !samePath(pair[0], pair[1]) {
			t.Errorf("%q and %q are not the same path", pair[0], pair[1])
		}
	}

	different := [][2]string{
		{`C:\Tools\bin`, `C:\Tools`},
		{`C:\Tools\bin`, `D:\Tools\bin`},
	}
	for _, pair := range different {
		if samePath(pair[0], pair[1]) {
			t.Errorf("%q and %q are the same path", pair[0], pair[1])
		}
	}
}
