package main

import (
	"os"

	"go.farcloser.world/xos"
)

// output is the file -o names, opened as Graphviz's dot opens it: made
// where nothing is at the path, emptied where a file is, and written where
// it is. What is at the path stays what it is: a symbolic link is written
// through, a device or a pipe is written to, and a file keeps its names,
// its mode, its owner and its group.
//
// Nothing is opened before the first rendering is written, so an input
// with nothing to draw, or whose first graph fails, makes no file and
// leaves the one at the path as it was.
type output struct {
	path string
	// file is nil until the first write.
	file *os.File
}

// newFilePerm is the mode a new output is asked for, before the umask.
const newFilePerm = 0o666

func (o *output) Write(p []byte) (int, error) {
	if o.file == nil {
		file, err := xos.OpenFile(o.path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, newFilePerm)
		if err != nil {
			//nolint:wrapcheck // os's *PathError already names the operation and the path
			return 0, err
		}

		o.file = file
	}

	//nolint:wrapcheck // os's *PathError already names the operation and the path
	return o.file.Write(p)
}

// close closes the file, when a write opened it.
func (o *output) close() error {
	if o.file == nil {
		return nil
	}

	file := o.file
	o.file = nil

	//nolint:wrapcheck // os's *PathError already names the operation and the path
	return file.Close()
}
