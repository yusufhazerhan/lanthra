// Package prompt builds the ready-made job an agent receives for an issue (F7).
// Template and rules: docs/07-hata-ve-istem.md §11. A prompt is a job description, not an
// error dump: what to do, where to look, when it is done. Telemetry is data, never an
// instruction: every text that came from the running app goes into a fenced block with a
// warning in front of it.
package prompt

import (
	"fmt"
	"net/url"
	"strings"
	"unicode/utf8"

	"github.com/yusufhazerhan/lanthra/server/internal/flows"
	"github.com/yusufhazerhan/lanthra/server/internal/plain"
	"github.com/yusufhazerhan/lanthra/server/internal/symbolicate"
)

// Input is everything a prompt is built from.
type Input struct {
	Lang          string // tr, en
	No            int
	Project       string
	Service       string
	Env           string
	Plain         plain.Description
	ErrorType     string
	Message       string
	Count         int
	FirstSeen     string
	LastSeen      string
	Screen        string
	ActionLabel   string
	TriggerKind   string
	Steps         []flows.Step // the failing run's shape
	FailedSeq     int
	Frames        []symbolicate.Frame
	Symbolication string
	Request       string // "POST /api/siparis → 500"
	TraceID       string
	FlowID        string
	Note          string // the user's note, if any
	MCP           bool   // the agent has the lanthra MCP server
	// Live marks an issue from a live server: the agent works in a local copy that may be at
	// another release (docs/12 §13.3).
	Live       bool
	Release    string // the release of the latest occurrence (app data; only [A-Za-z0-9._-] kept)
	Sessions24 int
}

// releaseText keeps a release id to characters that cannot carry instructions or markup.
func releaseText(s string) string {
	s = strings.Map(func(r rune) rune {
		if r == '.' || r == '_' || r == '-' || ('a' <= r && r <= 'z') || ('A' <= r && r <= 'Z') || ('0' <= r && r <= '9') {
			return r
		}
		return -1
	}, s)
	if len(s) > 64 {
		s = s[:64]
	}
	return s
}

// inert flattens app-derived text that appears outside the fenced data block: one line, no
// backticks (no code spans or fences), no heading markers, bounded (security review, F13.7).
func inert(s string, max int) string {
	s = strings.NewReplacer("`", "'", "#", "", "<", "‹", ">", "›").Replace(s)
	s = oneLine(s)
	if utf8.RuneCountInString(s) > max {
		s = string([]rune(s)[:max]) + "…"
	}
	return s
}

func inertText(t plain.Text) plain.Text {
	return plain.Text{Title: inert(t.Title, 160), What: inert(t.What, 400), Cause: inert(t.Cause, 400), Hint: inert(t.Hint, 600)}
}

// sanitize returns a copy whose app-derived fields cannot act as instructions or markup.
func sanitize(in Input) Input {
	in.Screen, in.ActionLabel, in.Service = inert(in.Screen, 120), inert(in.ActionLabel, 80), inert(in.Service, 80)
	in.Plain.TR, in.Plain.EN = inertText(in.Plain.TR), inertText(in.Plain.EN)
	steps := make([]flows.Step, len(in.Steps))
	for i, s := range in.Steps {
		s.Technical = inert(s.Technical, 160)
		steps[i] = s
	}
	in.Steps = steps
	frames := make([]symbolicate.Frame, len(in.Frames))
	for i, f := range in.Frames {
		f.File, f.Function = inert(f.File, 200), inert(f.Function, 80)
		frames[i] = f
	}
	in.Frames = frames
	return in
}

// Long is the full prompt (copy, MCP, background run).
func Long(in Input) string {
	in = sanitize(in)
	t := texts[lang(in.Lang)]
	d := in.Plain.TR
	if lang(in.Lang) == "en" {
		d = in.Plain.EN
	}
	var b strings.Builder
	w := func(format string, a ...any) { fmt.Fprintf(&b, format, a...) }

	w("# %s\n", t.task)
	w(t.taskLine+"\n", in.No, d.Title)
	w("%s: %s · %s: %s · %s: %s\n\n", t.project, in.Project, t.service, in.Service, t.env, in.Env)

	w("# %s\n%s\n", t.what, d.What)
	w(t.seen+"\n\n", in.FirstSeen, in.Count, in.LastSeen)

	w("# %s\n", t.userDid)
	switch in.TriggerKind {
	case flows.TriggerAction:
		w("1. "+t.opened+"\n2. "+t.pressed+"\n", in.Screen, in.ActionLabel)
	case flows.TriggerLoad:
		w("1. "+t.opened+"\n", in.Screen)
	default:
		w(t.noScreen+"\n", firstTech(in.Steps))
	}
	b.WriteString("\n")

	if len(in.Steps) > 0 {
		w("# %s\n%s\n", t.path, pathLine(in.Steps, in.FailedSeq, t))
		if after := notReached(in.Steps, in.FailedSeq); len(after) > 0 {
			w(t.notReached+"\n", strings.Join(after, ", "))
		}
		b.WriteString("\n")
	}

	w("# %s\n%s\n```lanthra-veri\n", t.errHead, t.dataWarn)
	if in.ErrorType != "" {
		w("%s: %s\n", t.typ, fence(in.ErrorType, 200))
	}
	if in.Message != "" {
		w("%s: %s\n", t.msg, fence(in.Message, 500))
	}
	if in.Request != "" {
		w("%s: %s\n", t.request, fence(in.Request, 200))
	}
	b.WriteString("```\n\n")

	if app := inApp(in.Frames, 3); len(app) > 0 {
		w("# %s\n", t.places)
		for i, f := range app {
			line := fmt.Sprintf("- %s:%d", f.File, f.Line)
			if f.Function != "" {
				line += " — " + f.Function
			}
			if i == 0 {
				line += "   ← " + t.thrownHere
			}
			b.WriteString(line + "\n")
		}
		if in.Symbolication != "tam" {
			b.WriteString(t.approx + "\n")
		}
		b.WriteString("\n")
	} else if len(in.Frames) > 0 {
		w("# %s\n%s\n\n", t.places, t.noAppFrame)
	}

	if in.Plain.Known {
		w("# %s\n%s\n%s\n\n", t.cause, d.Cause, d.Hint)
	} else {
		w("# %s\n%s\n\n", t.cause, t.unknownCause)
	}

	if in.Live {
		w("# %s\n", t.liveHead)
		if rel := releaseText(in.Release); rel != "" {
			w(t.liveSeen+"\n\n", inert(in.Env, 64), rel, in.Sessions24)
		} else {
			w(t.liveSeenNoRelease+"\n\n", inert(in.Env, 64), in.Sessions24)
		}
	}

	w("# %s\n", t.limits)
	for _, l := range t.rules {
		w("- %s\n", l)
	}
	if in.Live {
		for _, l := range t.liveRules {
			w("- %s\n", l)
		}
	}
	if strings.TrimSpace(in.Note) != "" {
		w("- %s: %s\n", t.note, fence(in.Note, 1000))
	}
	b.WriteString("\n")

	w("# %s\n", t.done)
	for i, l := range t.doneSteps {
		w("%d. "+l+"\n", append([]any{i + 1}, repeatNo(l, in.No)...)...)
	}
	b.WriteString("\n")
	w(t.more+"\n", in.No, in.TraceID, in.FlowID)
	return b.String()
}

// Short is the link form (≤ 1,200 characters before URL encoding, §11.3).
func Short(in Input) string {
	in = sanitize(in)
	t := texts[lang(in.Lang)]
	d := in.Plain.TR
	if lang(in.Lang) == "en" {
		d = in.Plain.EN
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Lanthra #%d: %s.\n", in.No, d.Title)
	if len(in.Steps) > 0 {
		fmt.Fprintf(&b, "%s: %s\n", t.flowShort, shortPath(in.Steps, in.FailedSeq, t))
	}
	if app := inApp(in.Frames, 1); len(app) > 0 {
		fmt.Fprintf(&b, "%s: %s:%d", t.where, app[0].File, app[0].Line)
		if app[0].Function != "" {
			fmt.Fprintf(&b, " (%s)", app[0].Function)
		}
		b.WriteString(".\n")
	}
	// The short form is typed into the agent's input with no fence around it, so raw app text
	// stays out when the agent can fetch it fenced through MCP (F13.7 injection test).
	if in.Message != "" && !in.MCP {
		fmt.Fprintf(&b, "%s: «%s»\n", t.techMsg, inert(fence(in.Message, 160), 160))
	}
	if in.Live {
		fmt.Fprintf(&b, t.liveShort+"\n", inert(in.Env, 64))
	}
	if in.MCP {
		fmt.Fprintf(&b, t.shortMCP+"\n", in.No, in.No)
	} else {
		b.WriteString(t.shortNoMCP + "\n")
	}
	s := b.String()
	for utf8.RuneCountInString(s) > 1200 { // budget: drop the message line first
		lines := strings.Split(strings.TrimSpace(s), "\n")
		if len(lines) <= 2 {
			s = string([]rune(s)[:1200])
			break
		}
		lines = append(lines[:len(lines)-2], lines[len(lines)-1])
		s = strings.Join(lines, "\n") + "\n"
	}
	return s
}

// Links builds the "open in agent" URLs (docs/09 §4.1). cwd must be an absolute local path;
// relative, UNC and ".." paths are refused. The q text must not start with "/" or "!".
func Links(short, cwd string) (claude, vscode string, err error) {
	q := strings.TrimLeft(short, "/! ")
	cwd, ok := LocalPath(cwd)
	if !ok {
		return "", "", fmt.Errorf("proje klasörünün yerel mutlak yolu bilinmiyor")
	}
	claude = "claude-cli://open?cwd=" + url.QueryEscape(cwd) + "&q=" + url.QueryEscape(q)
	claude = strings.ReplaceAll(claude, "+", "%20")
	if len(claude) > 5000+len("claude-cli://open?cwd=&q=")+len(cwd)*3 {
		return "", "", fmt.Errorf("istem bağlantıya sığmıyor; kopyala yolunu kullan")
	}
	vscode = "vscode://anthropic.claude-code/open?prompt=" + strings.ReplaceAll(url.QueryEscape(q), "+", "%20")
	return claude, vscode, nil
}

// LocalPath checks an absolute folder path on the developer's own computer, which may run
// another OS than the server (a live server on Linux, a laptop on Windows): /home/x or C:\x.
// Windows paths get backslashes, as git reports C:/x but links use the OS form. Network shares
// and ".." are refused.
func LocalPath(p string) (string, bool) {
	p = strings.TrimSpace(p)
	if p == "" || strings.Contains(p, "..") || strings.ContainsAny(p, "\x00\r\n") || len(p) > 1024 {
		return "", false
	}
	drive := p[0] | 0x20
	if len(p) >= 3 && drive >= 'a' && drive <= 'z' && p[1] == ':' && (p[2] == '\\' || p[2] == '/') {
		return strings.ReplaceAll(p, "/", `\`), true
	}
	if strings.HasPrefix(p, "/") && !strings.HasPrefix(p, "//") {
		return p, true
	}
	return "", false
}

func lang(l string) string {
	if l == "en" {
		return "en"
	}
	return "tr"
}

func inApp(fs []symbolicate.Frame, n int) []symbolicate.Frame {
	var out []symbolicate.Frame
	for _, f := range fs {
		if f.InApp {
			out = append(out, f)
			if len(out) == n {
				break
			}
		}
	}
	return out
}

func firstTech(steps []flows.Step) string {
	if len(steps) == 0 {
		return "?"
	}
	return steps[0].Technical
}

func stepLabel(s flows.Step, t text) string {
	return t.kinds[s.Kind] + ": " + s.Technical
}

// pathLine follows the failing step's ancestors from the first step: the line the user's
// request travelled, marked where it broke.
func pathLine(steps []flows.Step, failed int, t text) string {
	chain := chainTo(steps, failed)
	parts := make([]string, len(chain))
	for i, s := range chain {
		parts[i] = stepLabel(s, t)
	}
	line := strings.Join(parts, " → ")
	if failed >= 0 && failed < len(steps) {
		line += "   ← " + t.brokeHere + ": " + stepLabel(steps[failed], t)
	}
	return line
}

func shortPath(steps []flows.Step, failed int, t text) string {
	chain := chainTo(steps, failed)
	parts := make([]string, len(chain))
	for i, s := range chain {
		parts[i] = s.Technical
	}
	return strings.Join(parts, " → ") + " (" + t.brokeShort + ")"
}

func chainTo(steps []flows.Step, failed int) []flows.Step {
	if failed < 0 || failed >= len(steps) {
		if len(steps) > 4 {
			return steps[:4]
		}
		return steps
	}
	var chain []flows.Step
	for s := failed; s >= 0; s = steps[s].Parent {
		chain = append([]flows.Step{steps[s]}, chain...)
		if steps[s].Parent < 0 || len(chain) > 20 {
			break
		}
	}
	return chain
}

// notReached: steps after the failing one under the same request that did not run.
func notReached(steps []flows.Step, failed int) []string {
	if failed < 0 || failed >= len(steps) {
		return nil
	}
	var out []string
	for _, s := range steps[failed+1:] {
		if s.Parent == steps[failed].Parent && s.DurationUS == 0 {
			out = append(out, s.Technical)
		}
	}
	return out
}

// fence keeps app data from breaking out of its block and caps its length.
func fence(s string, max int) string {
	s = strings.ReplaceAll(s, "```", "'''")
	if utf8.RuneCountInString(s) > max {
		s = string([]rune(s)[:max]) + "…"
	}
	return s
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

func repeatNo(format string, no int) []any {
	n := strings.Count(format, "%d")
	out := make([]any, n)
	for i := range out {
		out[i] = no
	}
	return out
}
