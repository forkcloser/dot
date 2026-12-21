//go:build unix

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A write of a rendering that fails ends the drawing, with one error and
// status 1: the output holds what was written until then. Going on would
// write the graphs after it to an output that has a rendering cut short in
// it, and say an error for each.
//
// The write is made to fail as on a full disk: the command runs under a
// shell that holds the files it writes to a few kilobytes, which the first
// rendering fits in and the second does not.
func TestAFailedWriteEndsTheDrawing(t *testing.T) {
	t.Parallel()

	const (
		previous = "previous"
		limited  = `ulimit -f 8; exec "$0" "$@"`
	)

	var text strings.Builder

	text.WriteString("digraph { a }\ndigraph {")

	for range 200 {
		text.WriteString(" a -> b;")
	}

	text.WriteString(" }\ndigraph { c }\n")

	run := func(t *testing.T, dir, script string, args ...string) {
		t.Helper()

		cmd := child(t, "sh", append([]string{"-c", script, binary}, args...)...)
		cmd.Dir = dir
		cmd.Stdin = strings.NewReader(text.String())

		var stdout, stderr bytes.Buffer

		cmd.Stdout, cmd.Stderr = &stdout, &stderr

		err := cmd.Run()
		said := stderr.String()

		if exitCode(err) != statusFailed || stdout.Len() != 0 ||
			!strings.HasPrefix(said, "dot: ") || strings.Count(said, "\n") != 1 {
			t.Fatalf(
				"exit %d (%v), stdout %q, stderr %q; want 1 and one error",
				exitCode(err),
				err,
				stdout.String(),
				said,
			)
		}
	}

	// ended fails the test unless out.svg, alone in dir, begins with the
	// first rendering.
	ended := func(t *testing.T, dir string) {
		t.Helper()

		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}

		if len(entries) != 1 || entries[0].Name() != "out.svg" {
			t.Errorf("the directory holds %d entries, want out.svg alone", len(entries))
		}

		data, err := os.ReadFile(filepath.Join(dir, "out.svg"))
		if err != nil || !bytes.HasPrefix(data, []byte("<?xml")) {
			t.Errorf("the output holds %q (%v), want what was written before the failure", firstBytes(data), err)
		}
	}

	t.Run("-o over a file", func(t *testing.T) {
		t.Parallel()

		dir := t.TempDir()

		if err := os.WriteFile(filepath.Join(dir, "out.svg"), []byte(previous), 0o600); err != nil {
			t.Fatal(err)
		}

		run(t, dir, limited, "-Tsvg", "-o", "out.svg")
		ended(t, dir)
	})

	t.Run("-o where nothing is", func(t *testing.T) {
		t.Parallel()

		dir := t.TempDir()

		run(t, dir, limited, "-Tsvg", "-o", "out.svg")
		ended(t, dir)
	})

	t.Run("standard output", func(t *testing.T) {
		t.Parallel()

		dir := t.TempDir()

		run(t, dir, limited+" > out.svg", "-Tsvg")
		ended(t, dir)
	})
}
