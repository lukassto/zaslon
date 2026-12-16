package main

import (
	"context"
	"fmt"
	"io"

	"github.com/lukassto/zaslon/internal/mcpanalyst"
	"github.com/lukassto/zaslon/internal/uiapi"
	"github.com/lukassto/zaslon/internal/uiapp"
	"github.com/lukassto/zaslon/internal/version"
)

// serveAnalyst runs the analyst MCP server on the given streams. It uses the
// backend of the dashboard, so the views, the row and time limits and the rule
// drafting are the dashboard's own, and it starts no listener.
func serveAnalyst(ctx context.Context, o options, in io.Reader, out io.Writer) error {
	cfg, err := mcpanalyst.DefaultConfig()
	if err != nil {
		return fmt.Errorf("analyst config: %w", err)
	}
	b, closer, err := buildBackend(ctx, o)
	if err != nil {
		return err
	}
	defer closer()
	if err := mcpanalyst.New(cfg, analystSource{b}, version.Version).Serve(ctx, in, out); err != nil {
		return fmt.Errorf("analyst server: %w", err)
	}
	return nil
}

// analystSource lends the dashboard backend to the analyst tools. Only the
// calls the tools need are reachable: nothing that approves, releases or saves.
type analystSource struct{ *uiapp.Backend }

// Query follows the audit log first: this process has no ticker like the
// dashboard, and a long-lived server must not answer from the day it started.
func (a analystSource) Query(ctx context.Context, in uiapi.QueryRequest) (uiapi.QueryResult, error) {
	a.Refresh(ctx)
	return a.Backend.Query(ctx, in)
}

func (a analystSource) Explain(ctx context.Context, in mcpanalyst.ExplainInput) (mcpanalyst.Judgement, error) {
	j, err := a.Backend.Explain(ctx, uiapp.ExplainRequest{Tool: in.Tool, Command: in.Command, Input: in.Input, Cwd: in.Cwd, Taint: in.Taint})
	return mcpanalyst.Judgement(j), err
}
