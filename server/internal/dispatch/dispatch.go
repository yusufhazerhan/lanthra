// Package dispatch assembles an issue's prompt from stored data and hands it to an agent (F7).
package dispatch

import (
	"context"
	"fmt"
	"time"

	"github.com/yusufhazerhan/lanthra/server/internal/flows"
	"github.com/yusufhazerhan/lanthra/server/internal/issues"
	"github.com/yusufhazerhan/lanthra/server/internal/plain"
	"github.com/yusufhazerhan/lanthra/server/internal/prompt"
	"github.com/yusufhazerhan/lanthra/server/internal/store"
)

// Result is a built prompt with its hand-off links.
type Result struct {
	No        int    `json:"numara"`
	Long      string `json:"long"`
	Short     string `json:"short"`
	Claude    string `json:"claude_link,omitempty"`
	VSCode    string `json:"vscode_link,omitempty"`
	LinkError string `json:"link_error,omitempty"`
	Cwd       string `json:"cwd,omitempty"`
}

// Options change how Build hands an issue over.
type Options struct {
	// Live: the issue comes from a live server (server mode). The prompt gets the live
	// additions, and the folder the app reports is the container's, never the developer's, so
	// links use Cwd only (docs/12 §13).
	Live bool
	// Cwd is the project's folder on the developer's computer, as their browser remembers it.
	Cwd string
}

// Build makes the long and short prompt for issue no.
func Build(ctx context.Context, st store.Store, project, env string, no int, lang, note string, mcp bool, opts ...Options) (Result, error) {
	var opt Options
	if len(opts) > 0 {
		opt = opts[0]
	}
	d, err := st.Issue(ctx, project, env, no, time.Now(), 5)
	if err != nil {
		return Result{}, err
	}
	desc := plain.Render(d.Catalog, plain.Input{Kind: d.Kind, ErrorType: d.ErrorType, Message: d.Message, HTTPStatus: d.HTTPStatus,
		StepKind: d.StepKind, StepTechnical: d.StepTechnical, Screen: d.Screen})

	in := prompt.Input{
		Lang: lang, No: d.ShortID, Project: project, Env: env, Plain: desc, ErrorType: d.ErrorType, Message: d.Message,
		Count: d.Count, FirstSeen: d.FirstSeen.Local().Format("2006-01-02 15:04"), LastSeen: d.LastSeen.Local().Format("2006-01-02 15:04"),
		Screen: d.Screen, Frames: d.Frames, Symbolication: d.Symbolication, FailedSeq: -1, Note: note, MCP: mcp,
		Live: opt.Live, Sessions24: d.Sessions24h,
	}
	if len(d.Occurrences) > 0 {
		o := d.Occurrences[0]
		in.TraceID, in.FlowID, in.FailedSeq, in.Release = o.TraceID, o.FlowID, o.FailedSeq, o.ReleaseID
		if req, ok := o.Request["istek"].(string); ok {
			in.Request = req
			if code, ok := o.Request["durum"].(float64); ok && code > 0 {
				in.Request += fmt.Sprintf(" → %d", int(code))
			}
			if svc, ok := o.Request["servis"].(string); ok {
				in.Service = svc
			}
			if dur, ok := o.Request["sure_ms"].(float64); ok {
				in.Request += fmt.Sprintf(" · measured %d ms", int(dur))
				if lim, ok := o.Request["esik_ms"].(float64); ok {
					in.Request += fmt.Sprintf(", target under %d ms", int(lim))
				}
			}
		}
		if d.Kind == issues.KindPerf {
			in.ErrorType = "slowness (" + d.ErrorType + ")" // the measurement is the evidence, not an exception
		}
		if o.FlowID != "" {
			if f, err := st.Flow(ctx, project, env, o.FlowID, time.Now()); err == nil {
				in.TriggerKind, in.ActionLabel = f.TriggerKind, f.ActionLabel
				if in.Screen == "" {
					in.Screen = f.Screen
				}
				in.Steps = shapeOf(f, o.TraceID)
			}
		}
	}
	if in.Service == "" {
		in.Service = "?"
	}
	r := Result{No: d.ShortID, Long: prompt.Long(in), Short: prompt.Short(in)}

	_, roots, err := st.ServiceRoots(ctx, project, env)
	switch {
	case opt.Cwd != "":
		r.Cwd = opt.Cwd
	case opt.Live:
		// The live app reports its container's folder; the panel asks the developer instead.
	case err == nil:
		r.Cwd = roots.RepoRoot
		if r.Cwd == "" {
			r.Cwd = roots.AppRoot
		}
	}
	claude, vscode, lerr := prompt.Links(r.Short, r.Cwd)
	if lerr != nil {
		r.LinkError = lerr.Error()
	} else {
		r.Claude, r.VSCode = claude, vscode
	}
	return r, nil
}

// shapeOf returns the steps of the run's shape, else the primary shape.
func shapeOf(f store.FlowDetail, traceID string) []flows.Step {
	shape := ""
	for _, r := range f.Runs {
		if r.TraceID == traceID {
			shape = r.ShapeID
		}
	}
	for _, s := range f.Shapes {
		if s.ShapeID == shape {
			return s.Steps
		}
	}
	return f.Steps
}
