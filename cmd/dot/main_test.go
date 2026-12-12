package main

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/forkcloser/go-graphviz"
	"github.com/forkcloser/go-graphviz/gvc"
)

const sample = "digraph G { a -> b; b -> c; a -> c }"

func TestParseArgs(t *testing.T) {
	t.Parallel()

	cases := []struct {
		args []string
		want options
		err  bool
	}{
		{nil, options{layout: graphviz.DOT, format: graphviz.GV}, false},
		{
			[]string{"-Tpng", "-oout.png", "in.dot"},
			options{layout: graphviz.DOT, format: graphviz.PNG, output: "out.png", input: "in.dot", named: true},
			false,
		},
		{
			[]string{"-T", "svg", "-o", "out.svg", "-K", "neato", "-"},
			options{layout: graphviz.NEATO, format: graphviz.SVG, output: "out.svg", input: "-", named: true},
			false,
		},
		{[]string{"-h"}, options{layout: graphviz.DOT, format: graphviz.GV, help: true}, false},
		{[]string{"-?"}, options{layout: graphviz.DOT, format: graphviz.GV, help: true}, false},
		{[]string{"-?", "-Tgif"}, options{layout: graphviz.DOT, format: graphviz.GV, help: true}, false},
		{[]string{"-V", "-?"}, options{layout: graphviz.DOT, format: graphviz.GV, version: true}, false},
		{[]string{"-Tgif", "-?"}, options{}, true},
		{[]string{"-V"}, options{layout: graphviz.DOT, format: graphviz.GV, version: true}, false},
		{[]string{"-Tgif"}, options{}, true},
		{[]string{"-Kbogus"}, options{}, true},
		{[]string{"-o"}, options{}, true},
		{[]string{"-x"}, options{}, true},
		{[]string{"a.dot", "b.dot"}, options{}, true},
		{[]string{""}, options{layout: graphviz.DOT, format: graphviz.GV, named: true}, false},
		{[]string{"", ""}, options{}, true},
	}
	for _, c := range cases {
		got, err := parseArgs(c.args)
		if (err != nil) != c.err {
			t.Errorf("%q: err=%v, want error=%v", c.args, err, c.err)
			continue
		}

		if !c.err && got != c.want {
			t.Errorf("%q: got %+v, want %+v", c.args, got, c.want)
		}
	}
}

func TestRenderFormats(t *testing.T) {
	t.Parallel()

	magic := map[string]string{
		"dot":  "digraph",
		"xdot": "digraph",
		"svg":  "<?xml",
		"png":  "\x89PNG",
		"jpg":  "\xff\xd8\xff",
	}
	for format, want := range magic {
		var out, errb bytes.Buffer

		code := run([]string{"-T" + format}, strings.NewReader(sample), &out, &errb)
		if code != 0 {
			t.Fatalf("-T%s: exit %d: %s", format, code, errb.String())
		}

		if !strings.HasPrefix(out.String(), want) {
			t.Errorf("-T%s: output does not start with %q: %q", format, want, out.String()[:min(16, out.Len())])
		}

		// Both DOT forms carry the layout; only xdot carries the drawing
		// operations.
		if format == "dot" || format == "xdot" {
			if !strings.Contains(out.String(), "pos=") {
				t.Errorf("-T%s: output has no positions", format)
			}

			if drawn := strings.Contains(out.String(), "_draw_"); drawn != (format == "xdot") {
				t.Errorf("-T%s: _draw_ present = %v", format, drawn)
			}
		}
	}
}

func TestFileInAndOut(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	in := filepath.Join(dir, "in.dot")
	out := filepath.Join(dir, "out.png")

	if err := os.WriteFile(in, []byte(sample), 0o600); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	if code := run([]string{"-Tpng", "-o" + out, in}, nil, &stdout, &stderr); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr.String())
	}

	if stdout.Len() != 0 {
		t.Errorf("wrote %d bytes to stdout with -o set", stdout.Len())
	}

	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.HasPrefix(b, []byte("\x89PNG")) {
		t.Error("output is not a PNG")
	}
}

func TestErrors(t *testing.T) {
	t.Parallel()

	var out, errb bytes.Buffer
	if code := run([]string{"-Tgif"}, nil, &out, &errb); code != 1 {
		t.Errorf("bad flag: exit %d, want 1", code)
	}

	if code := run([]string{filepath.Join(t.TempDir(), "missing.dot")}, nil, &out, &errb); code != 2 {
		t.Errorf("missing input: exit %d, want 2", code)
	}

	if code := run(nil, strings.NewReader("digraph { a -> "), &out, &errb); code != 1 {
		t.Errorf("bad input: exit %d, want 1", code)
	}

	if code := run([]string{"-h"}, nil, &out, &errb); code != 0 || !strings.HasPrefix(out.String(), "usage:") {
		t.Errorf("-h: exit %d, out %q", code, out.String())
	}
}

func FuzzParseArgs(f *testing.F) {
	f.Add("-Tpng -oout.png in.dot")
	f.Add("-K neato -T svg -")
	f.Add("-h -V")
	f.Fuzz(func(t *testing.T, line string) {
		opt, err := parseArgs(strings.Fields(line))
		if err == nil && (opt.layout == "" || opt.format == "") {
			t.Errorf("%q: accepted with empty layout/format: %+v", line, opt)
		}
	})
}

// TestPprofGraph renders what `go tool pprof -dot` emits, the input the
// limen profile recipe hands to this command.
func TestPprofGraph(t *testing.T) {
	t.Parallel()

	src, err := os.ReadFile(filepath.Join("testdata", "pprof.dot"))
	if err != nil {
		t.Fatal(err)
	}

	var svg, errb bytes.Buffer
	if code := run([]string{"-Tsvg"}, bytes.NewReader(src), &svg, &errb); code != 0 {
		t.Fatalf("svg: exit %d: %s", code, errb.String())
	}

	if n := strings.Count(svg.String(), `class="node"`); n < 10 {
		t.Errorf("svg has %d nodes, want at least 10", n)
	}

	var png bytes.Buffer
	if code := run([]string{"-Tpng"}, bytes.NewReader(src), &png, &errb); code != 0 {
		t.Fatalf("png: exit %d: %s", code, errb.String())
	}

	if !bytes.HasPrefix(png.Bytes(), []byte("\x89PNG")) {
		t.Error("png output is not a PNG")
	}
}

// TestBareOutputName: a -o with no directory part renders beside the working
// directory's file, wherever the system's temporary directory is; here it is
// nowhere, which would fail a temporary file made there.
func TestBareOutputName(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)

	for _, name := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(name, filepath.Join(dir, "nowhere"))
	}

	var stdout, stderr bytes.Buffer
	if code := run([]string{"-Tsvg", "-oout.svg"}, strings.NewReader(sample), &stdout, &stderr); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr.String())
	}

	b, err := os.ReadFile(filepath.Join(dir, "out.svg"))
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.HasPrefix(b, []byte("<?xml")) {
		t.Error("output is not an SVG")
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}

	if len(entries) != 1 {
		t.Errorf("%d entries beside the output, want the output alone", len(entries))
	}
}

// TestFailedRenderLeavesOutputAlone: a render that fails must not touch what
// is already at -o, and must leave no temporary file beside it.
func TestFailedRenderLeavesOutputAlone(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	out := filepath.Join(dir, "out.png")
	if err := os.WriteFile(out, []byte("previous"), 0o600); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	if code := run([]string{"-Tpng", "-o" + out}, strings.NewReader("digraph { a -> "), &stdout, &stderr); code != 1 {
		t.Fatalf("exit %d, want 1: %s", code, stderr.String())
	}

	got, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}

	if string(got) != "previous" {
		t.Errorf("output was touched by a failed render: %q", got)
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}

	if len(entries) != 1 {
		names := make([]string, 0, len(entries))
		for _, e := range entries {
			names = append(names, e.Name())
		}

		t.Errorf("leftover files beside the output: %v", names)
	}
}

// refusingWriter is an output that takes nothing.
type refusingWriter struct{}

var errRefused = errors.New("refused")

func (refusingWriter) Write([]byte) (int, error) { return 0, errRefused }

// TestOneSaysWhatTheOutputGot: one reports whether out has the graph's
// rendering, which is what decides that a file is made at -o, and leaves no
// layout on the graph, whatever became of it: a graph that still had one
// would be rendered by a second render, and one that has none is refused.
func TestOneSaysWhatTheOutputGot(t *testing.T) {
	t.Parallel()

	ctx := t.Context()

	engine, err := gvc.New(ctx)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = engine.Close() })

	opt := options{layout: graphviz.DOT, format: graphviz.SVG}

	for name, tc := range map[string]struct {
		text     string
		refuse   bool
		rendered bool
		reported bool
		stage    string
	}{
		"a graph with nothing wrong":           {text: `digraph { a -> b }`, rendered: true},
		"a layout that reports":                {text: `digraph { n [shape=record, label="{a|"] }`, reported: true, stage: "layout: "},
		"a render that reports":                {text: `digraph { a -> b [style="dashed(1"] }`, rendered: true, reported: true, stage: "render: "},
		"a rendering the output does not take": {text: `digraph { a -> b }`, refuse: true, stage: "render: "},
	} {
		graph, err := graphviz.ParseBytes([]byte(tc.text))
		if err != nil {
			t.Fatal(err)
		}

		var (
			got bytes.Buffer
			out io.Writer = &got
		)

		if tc.refuse {
			out = refusingWriter{}
		}

		rendered, err := one(ctx, engine, graph, opt, out)

		if rendered != tc.rendered || (err != nil) != (tc.stage != "") {
			t.Errorf("%s: rendered %t with %v, want %t and an error: %t",
				name, rendered, err, tc.rendered, tc.stage != "")
		}

		if err != nil && (!strings.HasPrefix(err.Error(), tc.stage) || errors.Is(err, gvc.ErrReported) != tc.reported ||
			errors.Is(err, errRefused) != tc.refuse) {
			t.Errorf("%s: the error is %v, want it to begin %q", name, err, tc.stage)
		}

		if whole := bytes.HasPrefix(got.Bytes(), []byte("<?xml")); whole != tc.rendered {
			t.Errorf("%s: the output has a rendering: %t, want %t", name, whole, tc.rendered)
		}

		// No layout is left on the graph: Graphviz has nothing to render.
		var again bytes.Buffer
		if err = engine.RenderData(ctx, graph, string(opt.format), &again); err == nil || again.Len() != 0 {
			t.Errorf("%s: the graph is rendered a second time (%d bytes, %v): its layout was not freed",
				name, again.Len(), err)
		}

		if err = graph.Close(); err != nil {
			t.Error(err)
		}
	}
}
