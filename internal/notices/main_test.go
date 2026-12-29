package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestNoticesUpToDate is the check behind `make notices-check`, so `make test` and CI run it too.
func TestNoticesUpToDate(t *testing.T) {
	root, err := moduleRoot(".")
	if err != nil {
		t.Fatal(redact(err.Error()))
	}
	readInputs(t, root)
	if err := run(root, true); err != nil {
		t.Fatal(redact(err.Error()))
	}
}

// readInputs reads the files that decide what is linked. go test caches a result until a file the test read changes,
// and it doesn't see what the go command that the test starts reads.
func readInputs(t *testing.T, root string) {
	t.Helper()
	names := []string{filepath.Join(root, "go.mod"), filepath.Join(root, "go.sum")}
	for _, dir := range []string{"cmd", "internal"} {
		err := filepath.WalkDir(filepath.Join(root, dir), func(p string, e fs.DirEntry, err error) error {
			if err == nil && !e.IsDir() && strings.HasSuffix(p, ".go") {
				names = append(names, p)
			}
			return err
		})
		if err != nil {
			t.Fatal(redact(err.Error()))
		}
	}
	for _, name := range names {
		if _, err := os.ReadFile(name); err != nil {
			t.Fatal(redact(err.Error()))
		}
	}
}

// The notices are published, so they must not say where they were generated.
func TestNoticesHaveNoLocalPaths(t *testing.T) {
	data, err := os.ReadFile("../../" + output)
	if err != nil {
		t.Fatal(err)
	}
	out, err := goCommand(".", nil, "env", "GOMODCACHE", "GOROOT")
	if err != nil {
		t.Fatal(redact(err.Error()))
	}
	paths := strings.Split(strings.TrimSpace(string(out)), "\n")
	if home, err := os.UserHomeDir(); err == nil && len(home) > 1 {
		paths = append(paths, home)
	}
	for _, p := range paths {
		p = strings.TrimSpace(p)
		for _, form := range []string{p, filepath.ToSlash(p)} {
			if form != "" && strings.Contains(string(data), form) {
				t.Errorf("%s contains a local path (%s)", output, redact(form))
			}
		}
	}
}

func TestIsNotice(t *testing.T) {
	for comment, want := range map[string]bool{
		"// Copyright 2009 The Go Authors.\n// Use of this source code is governed by a BSD-style\n// license.": false,
		"// Copyright (c) 2016 Someone\n//\n// Licensed under the Apache License, Version 2.0":                  false,
		"// Permission is hereby\n// granted, free of charge":                                                   true,
		"/*\n * Redistribution and use in source and binary forms\n */":                                         true,
		"// software is freely\n// granted, provided that this notice":                                          true,
		"// Permission to use, copy, modify, and distribute":                                                    true,
	} {
		if got := isNotice(comment); got != want {
			t.Errorf("isNotice(%q) = %v, want %v", comment, got, want)
		}
	}
}

func TestLicenceFiles(t *testing.T) {
	module := func(t *testing.T, files ...string) *component {
		dir := t.TempDir()
		for _, f := range files {
			name := filepath.Join(dir, filepath.FromSlash(f))
			if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(name, []byte("text"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		c := newComponent("example.com/m", "v1.0.0", dir)
		c.packages[filepath.Join(dir, "a", "b")] = true
		return c
	}

	t.Run("linked folders and their parents", func(t *testing.T) {
		c := module(t, "LICENSE", "a/NOTICE", "a/b/UNICODE-LICENSE.txt", "a/b/license.go", "a/b/.gitattributes",
			"testdata/LICENSE")
		got, err := licenceFiles(c)
		if err != nil {
			t.Fatal(err)
		}
		if want := []string{"LICENSE", "a/NOTICE", "a/b/UNICODE-LICENSE.txt"}; !slices.Equal(got, want) {
			t.Errorf("got %q, want %q", got, want)
		}
	})
	for name, tt := range map[string]struct {
		files []string
		want  string
	}{
		"no root licence":      {[]string{"NOTICE", "a/LICENSE", "a/b/b.txt"}, "no licence file"},
		"unreviewed elsewhere": {[]string{"LICENSE", "a/b/b.txt", "other/LICENSE_X"}, "unreviewed licence file other/LICENSE_X"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := licenceFiles(module(t, tt.files...))
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("got error %v, want one containing %q", err, tt.want)
			}
		})
	}
}
