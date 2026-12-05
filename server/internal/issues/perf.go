package issues

// Slowness issues (F8.6, F8.10; docs/08 §4). Each rule is checked on a single run, so a slowness
// issue goes through the same states as an error: it opens when a run shows it, comes back with
// new occurrences, and is verified by clean runs after a fix. Outside local development a step
// must also be slow in general (p75 over the threshold with enough runs), so one slow run of an
// otherwise fast step does not open an issue.

import (
	"fmt"
	"sort"
	"strconv"

	"github.com/yusufhazerhan/lanthra/server/internal/flows"
	"github.com/yusufhazerhan/lanthra/server/internal/plain"
)

// KindPerf is the issue kind for slowness findings.
const KindPerf = "performans"

// Thresholds in microseconds (docs/08 §2.2: the "slow" boundary of each step kind).
type Thresholds struct {
	FlowUS     int64 // whole action
	RequestUS  int64 // one server request
	DataUS     int64 // one query
	ExternalUS int64 // one external call
	RepeatMin  int   // repeats of the same step under one parent that make an N+1
	RepeatUS   int64 // ... with at least this much total time
}

// DefaultThresholds are docs/08 §2.2 and §4.2.
var DefaultThresholds = Thresholds{
	FlowUS: 3_000_000, RequestUS: 1_000_000, DataUS: 200_000, ExternalUS: 2_000_000,
	RepeatMin: 5, RepeatUS: 20_000,
}

// StepStats returns a percentile (50, 75) of a step's duration over recent runs, and how many
// runs it rests on. seq -1 is the whole run.
type StepStats func(seq, pct int) (us int64, runs int)

// PerfOptions configure persistence.
type PerfOptions struct {
	Dev        bool // local development: a single run is enough
	MinRuns    int  // elsewhere: runs needed before a step counts as slow in general (default 20)
	Thresholds Thresholds
}

func ms(us int64, lang string) string {
	if us >= 1_000_000 {
		s := strconv.FormatFloat(float64(us)/1e6, 'f', 1, 64)
		if lang == "tr" {
			return replaceDot(s) + " sn"
		}
		return s + " s"
	}
	return strconv.FormatInt((us+500)/1000, 10) + " ms"
}

func replaceDot(s string) string {
	b := []byte(s)
	for i := range b {
		if b[i] == '.' {
			b[i] = ','
		}
	}
	return string(b)
}

type finding struct {
	rule      string
	step      flows.Step
	measured  int64 // per execution, or total for repeats and whole flows
	threshold int64
	repeat    int
}

// DerivePerf returns the most important slowness occurrence of a run, or nil.
func DerivePerf(run flows.Run, stats StepStats, o PerfOptions) *Occurrence {
	t := o.Thresholds
	if t.FlowUS == 0 {
		t = DefaultThresholds
	}
	if o.MinRuns == 0 {
		o.MinRuns = 20
	}
	general := func(seq int, threshold int64) bool {
		if stats == nil {
			return true
		}
		if o.Dev {
			// Locally: at least two runs and a slow median, so the dev server's first-compile delay
			// (every route is slow once) does not open issues.
			mid, n := stats(seq, 50)
			return n >= 2 && mid > threshold
		}
		p75, n := stats(seq, 75)
		return n >= o.MinRuns && p75 > threshold
	}

	var found []finding
	for _, st := range run.Steps {
		// N+1: the same data step (or external call) repeated under one parent.
		if st.Repeat >= t.RepeatMin && (st.Kind == flows.KindData || st.Kind == flows.KindExternal) {
			parent := int64(0)
			if st.Parent >= 0 && st.Parent < len(run.Steps) {
				parent = run.Steps[st.Parent].DurationUS
			}
			if st.DurationUS >= t.RepeatUS || (parent > 0 && st.DurationUS*5 >= parent) {
				rule := "tekrar_sorgu"
				if st.Kind == flows.KindExternal {
					rule = "tekrar_cagri"
				}
				found = append(found, finding{rule: rule, step: st, measured: st.DurationUS, repeat: st.Repeat})
				continue
			}
		}
		per := st.DurationUS / int64(max(st.Repeat, 1))
		switch st.Kind {
		case flows.KindData:
			if per > t.DataUS && general(st.Seq, t.DataUS) {
				found = append(found, finding{rule: "yavas_sorgu", step: st, measured: per, threshold: t.DataUS})
			}
		case flows.KindExternal:
			if per > t.ExternalUS && general(st.Seq, t.ExternalUS) {
				found = append(found, finding{rule: "yavas_dis", step: st, measured: per, threshold: t.ExternalUS})
			}
		case flows.KindRequest:
			if per > t.RequestUS && general(st.Seq, t.RequestUS) && !childExplains(run, st) {
				found = append(found, finding{rule: "yavas_istek", step: st, measured: per, threshold: t.RequestUS})
			}
		}
	}
	if len(found) == 0 && run.DurationUS > t.FlowUS && len(run.Steps) > 0 && general(-1, t.FlowUS) {
		found = append(found, finding{rule: "yavas_akis", step: run.Steps[0], measured: run.DurationUS, threshold: t.FlowUS})
	}
	if len(found) == 0 {
		return nil
	}
	// Repeats first (they explain the rest), then the biggest overrun.
	sort.SliceStable(found, func(i, j int) bool {
		ri, rj := found[i].repeat > 0, found[j].repeat > 0
		if ri != rj {
			return ri
		}
		return found[i].measured-found[i].threshold > found[j].measured-found[j].threshold
	})
	f := found[0]
	st := f.step

	occ := &Occurrence{
		Kind: KindPerf, ErrorType: f.rule, FlowID: run.FlowID, TraceID: run.TraceID, ReleaseID: run.ReleaseID,
		SessionID: run.SessionID, Screen: run.Screen, TS: run.Start, Symbolication: "yok",
		StepKey: st.Key, StepKind: st.Kind, StepTechnical: st.Technical, FailedSeq: st.Seq,
	}
	vars := map[string]string{
		"sure_tr": ms(f.measured, "tr"), "sure_en": ms(f.measured, "en"),
		"esik_tr": ms(f.threshold, "tr"), "esik_en": ms(f.threshold, "en"),
		"sayi": strconv.Itoa(f.repeat),
	}
	occ.Request = map[string]any{"istek": st.Technical, "kural": f.rule, "sure_ms": f.measured / 1000}
	switch {
	case f.repeat > 0:
		occ.Title = fmt.Sprintf("%s ×%d (%s)", st.Technical, f.repeat, ms(f.measured, "en"))
		occ.Message = fmt.Sprintf("%s ran %d times under one parent step, %s in total", st.Technical, f.repeat, ms(f.measured, "en"))
		occ.Request["tekrar"] = f.repeat
	case f.rule == "yavas_akis":
		occ.Title = fmt.Sprintf("slow action: %s (threshold %s)", ms(f.measured, "en"), ms(f.threshold, "en"))
		occ.Message = fmt.Sprintf("whole action took %s; longest steps: %s", ms(f.measured, "en"), longest(run, 3))
		occ.Request["esik_ms"] = f.threshold / 1000
		occ.FailedSeq, occ.StepKey = -1, ""
	default:
		occ.Title = fmt.Sprintf("%s: %s (threshold %s)", st.Technical, ms(f.measured, "en"), ms(f.threshold, "en"))
		occ.Message = fmt.Sprintf("%s took %s; threshold %s", st.Technical, ms(f.measured, "en"), ms(f.threshold, "en"))
		occ.Request["esik_ms"] = f.threshold / 1000
	}
	occ.Plain = &plain.Match{ID: f.rule, Confidence: "kesin", Vars: vars}
	occ.IssueID = fingerprint(run.ProjectID, KindPerf, f.rule, occ.StepKey, run.FlowID)
	return occ
}

// childExplains: a request whose measured children (queries, external calls) take most of its
// time is not itself the slow part; the child rules report those.
func childExplains(run flows.Run, req flows.Step) bool {
	var kids int64
	for _, c := range run.Steps {
		// A browser fetch is explained by the server request under it, too.
		if c.Parent == req.Seq && (c.Kind == flows.KindData || c.Kind == flows.KindExternal || c.Kind == flows.KindRequest) {
			kids += c.DurationUS
		}
	}
	return kids*2 >= req.DurationUS
}

// longest lists the n longest steps for the "no single culprit" case.
func longest(run flows.Run, n int) string {
	steps := append([]flows.Step(nil), run.Steps...)
	sort.Slice(steps, func(i, j int) bool { return steps[i].DurationUS > steps[j].DurationUS })
	out := ""
	for i, s := range steps {
		if i == n {
			break
		}
		if i > 0 {
			out += ", "
		}
		out += fmt.Sprintf("%s %s", s.Technical, ms(s.DurationUS, "en"))
	}
	return out
}
