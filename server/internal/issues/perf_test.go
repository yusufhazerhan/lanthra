package issues

import (
	"strings"
	"testing"

	"github.com/yusufhazerhan/lanthra/server/internal/flows"
	"github.com/yusufhazerhan/lanthra/server/internal/plain"
)

func step(seq, parent int, kind, tech string, dur int64, repeat int) flows.Step {
	return flows.Step{Seq: seq, Parent: parent, Kind: kind, Key: kind + "|" + tech, Technical: tech, DurationUS: dur, Repeat: repeat}
}

func perfRun(total int64, steps ...flows.Step) flows.Run {
	return flows.Run{ProjectID: "p", Env: "yerel", FlowID: "f", TraceID: "t", DurationUS: total, Steps: steps}
}

func TestPerfRules(t *testing.T) {
	cases := []struct {
		name string
		run  flows.Run
		rule string
		step string
	}{
		{"N+1 (Y1)", perfRun(400_000,
			step(0, -1, flows.KindRequest, "GET /api/siparisler", 400_000, 1),
			step(1, 0, flows.KindData, "select siparisler", 20_000, 1),
			step(2, 0, flows.KindData, "select siparis_kalemleri", 300_000, 12)), "tekrar_sorgu", "select siparis_kalemleri"},
		{"slow query (Y2)", perfRun(1_300_000,
			step(0, -1, flows.KindRequest, "GET /api/urunler", 1_300_000, 1),
			step(1, 0, flows.KindData, "select urunler", 1_200_000, 1)), "yavas_sorgu", "select urunler"},
		{"slow external, not its request (Y3)", perfRun(3_000_000,
			step(0, -1, flows.KindRequest, "POST /api/odeme", 3_000_000, 1),
			step(1, 0, flows.KindExternal, "POST 127.0.0.1/odeme", 2_800_000, 1)), "yavas_dis", "POST 127.0.0.1/odeme"},
		{"slow request without slow children (Y4)", perfRun(1_600_000,
			step(0, -1, flows.KindRequest, "fetch GET /api/urunler", 1_600_000, 1),
			step(1, 0, flows.KindRequest, "GET /api/urunler", 1_500_000, 1),
			step(2, 1, flows.KindData, "select urunler", 30_000, 1)), "yavas_istek", "GET /api/urunler"},
		{"slow action, no single culprit", perfRun(3_500_000,
			step(0, -1, flows.KindScreen, "/odeme", 3_500_000, 1),
			step(1, 0, flows.KindRequest, "GET /a", 900_000, 1),
			step(2, 0, flows.KindRequest, "GET /b", 900_000, 1)), "yavas_akis", ""},
	}
	for _, c := range cases {
		occ := DerivePerf(c.run, nil, PerfOptions{Dev: true})
		if occ == nil {
			t.Errorf("%s: no finding", c.name)
			continue
		}
		if occ.ErrorType != c.rule || occ.StepTechnical != c.step && c.step != "" || occ.Kind != KindPerf {
			t.Errorf("%s: got %s on %q", c.name, occ.ErrorType, occ.StepTechnical)
		}
		d := plain.Render(occ.Plain, plain.Input{Kind: occ.Kind, StepKind: occ.StepKind, StepTechnical: occ.StepTechnical})
		if !d.Known || strings.Contains(d.EN.What, "{") || strings.Contains(d.TR.Hint, "{") {
			t.Errorf("%s: plain text not filled: %+v", c.name, d.EN)
		}
	}
}

func TestPerfFastRunAndPersistence(t *testing.T) {
	fast := perfRun(120_000, step(0, -1, flows.KindRequest, "GET /api/urunler", 120_000, 1), step(1, 0, flows.KindData, "select urunler", 40_000, 1))
	if occ := DerivePerf(fast, nil, PerfOptions{Dev: true}); occ != nil {
		t.Fatalf("fast run flagged: %+v", occ)
	}
	slow := perfRun(1_300_000, step(0, -1, flows.KindRequest, "GET /api/urunler", 1_300_000, 1), step(1, 0, flows.KindData, "select urunler", 1_200_000, 1))
	usuallyFast := func(int, int) (int64, int) { return 50_000, 200 }
	if occ := DerivePerf(slow, usuallyFast, PerfOptions{}); occ != nil {
		t.Errorf("one slow run of a usually fast step opened an issue outside dev: %s", occ.ErrorType)
	}
	usuallySlow := func(int, int) (int64, int) { return 900_000, 200 }
	if occ := DerivePerf(slow, usuallySlow, PerfOptions{}); occ == nil || occ.ErrorType != "yavas_sorgu" {
		t.Errorf("generally slow step not reported: %+v", occ)
	}
	tooFew := func(int, int) (int64, int) { return 900_000, 3 }
	if occ := DerivePerf(slow, tooFew, PerfOptions{}); occ != nil {
		t.Errorf("reported on too few runs")
	}
}

func TestPerfFingerprintStable(t *testing.T) {
	a := DerivePerf(perfRun(1_300_000, step(0, -1, flows.KindRequest, "GET /x", 1_300_000, 1), step(1, 0, flows.KindData, "select urunler", 1_200_000, 1)), nil, PerfOptions{Dev: true})
	b := DerivePerf(perfRun(2_300_000, step(0, -1, flows.KindRequest, "GET /x", 2_300_000, 1), step(1, 0, flows.KindData, "select urunler", 2_200_000, 1)), nil, PerfOptions{Dev: true})
	if a.IssueID != b.IssueID {
		t.Error("different durations of the same slow step made different issues")
	}
	if !strings.Contains(b.Message, "2.2 s") {
		t.Errorf("message = %q", b.Message)
	}
}
