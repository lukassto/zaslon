package uiapi

import (
	"context"
	"io"
)

// ExportJob is a prepared export: what it holds and how to write it.
type ExportJob struct {
	// ContentType and Filename describe the file.
	ContentType, Filename string
	// Total rows match the filters, Rows of them are written, and Truncated
	// says the cap cut off the oldest ones.
	Total, Rows int
	Truncated   bool
	// Write streams the rows, newest first.
	Write func(ctx context.Context, w io.Writer) error
}
