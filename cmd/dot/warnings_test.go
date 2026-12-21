package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A warning of Graphviz's is said on standard error in the words of
// Graphviz's dot, and changes nothing else: the rendering is whole and the
// status is 0, on standard output and at -o alike.
func TestGraphvizsWarningsAreSaid(t *testing.T) {
	t.Parallel()

	const (
		style = "Warning: gvrender_set_style: unsupported style nosuchstyle - ignoring\n"
		shape = "Warning: using box for unknown shape nosuchshape\n"
	)

	for name, tc := range map[string]struct{ text, said string }{
		"a style nobody has":       {`digraph { a [style="nosuchstyle"] }`, style},
		"a shape nobody has":       {`digraph { a [shape="nosuchshape"] }`, shape},
		"an arrow nobody has":      {`digraph { a -> b [arrowhead="zzz"] }`, "Warning: Arrow type \"zzz\" unknown - ignoring\n"},
		"a color nobody has":       {`digraph { a [color="notacolor"] }`, "Warning: notacolor is not a known color.\n"},
		"two in a graph":           {`digraph { a [shape="nosuchshape", style="nosuchstyle"] }`, shape + style},
		"one in each of two":       {"digraph { a [style=\"nosuchstyle\"] }\ndigraph { b [shape=\"nosuchshape\"] }\n", style + shape},
		"none where nothing warns": {graph, ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			dir := t.TempDir()

			onStdout := dot(t, dir, tc.text, "-Tsvg")
			if onStdout.code != 0 || onStdout.stderr != tc.said ||
				!strings.HasPrefix(onStdout.stdout, "<?xml") || !strings.HasSuffix(onStdout.stdout, "</svg>\n") {
				t.Fatalf("exit %d, stdout %q, stderr %q; want 0, a whole SVG and %q",
					onStdout.code, firstBytes([]byte(onStdout.stdout)), onStdout.stderr, tc.said)
			}

			out := filepath.Join(dir, "out.svg")

			toFile := dot(t, dir, tc.text, "-Tsvg", "-o", out)
			if toFile.code != 0 || toFile.stdout != "" || toFile.stderr != tc.said {
				t.Fatalf("-o: exit %d, stdout %q, stderr %q; want 0, none and %q",
					toFile.code, toFile.stdout, toFile.stderr, tc.said)
			}

			if written, err := os.ReadFile(out); err != nil || string(written) != onStdout.stdout {
				t.Fatalf("-o holds %q (%v), want what standard output got", firstBytes(written), err)
			}

			t.Run("as Graphviz's dot has it", func(t *testing.T) {
				cmd := child(t, nativeDot(t), "-Tsvg")
				cmd.Stdin = strings.NewReader(tc.text)

				var said bytes.Buffer

				cmd.Stderr = &said

				if _, err := cmd.Output(); err != nil || string(nativeText(said.Bytes())) != tc.said {
					t.Errorf("the native dot returns %v and says %q, want no error and %q", err, said.String(), tc.said)
				}
			})
		})
	}
}

// A warning the parser gives is said before the error that ends the
// drawing, as with Graphviz's dot. The input has no name here, where
// Graphviz's dot gives it one.
func TestAWarningComesBeforeTheErrorThatFollowsIt(t *testing.T) {
	t.Parallel()

	const (
		text    = `digraph { a [fontsize=1a] }`
		warning = "Warning: syntax ambiguity - badly delimited number '1a' in line 1 of "
		after   = " splits into two tokens\n"
	)

	got := dot(t, t.TempDir(), text, "-Tsvg")

	said, failure, found := strings.Cut(got.stderr, "\n")
	if got.code != 1 || got.stdout != "" || !found || said+"\n" != warning+"input"+after ||
		!strings.HasPrefix(failure, "dot: parse input: ") {
		t.Fatalf("exit %d, stdout %q, stderr %q; want 1, none, the warning then the error",
			got.code, got.stdout, got.stderr)
	}

	t.Run("as Graphviz's dot has it", func(t *testing.T) {
		t.Parallel()

		svg, err := native(t, nativeDot(t), text, "-Tsvg")

		said, failure, found := strings.Cut(nativeStderr(err), "\n")
		if exitCode(err) != 1 || len(svg) != 0 || !found || said+"\n" != warning+"<stdin>"+after ||
			!strings.HasPrefix(failure, "Error: ") {
			t.Errorf("the native dot exits %d with %q and says %q, want 1, none, the warning then the error",
				exitCode(err), firstBytes(svg), nativeStderr(err))
		}
	})
}
