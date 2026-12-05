package lanthra

import (
	"testing"

	"github.com/yusufhazerhan/lanthra/server/internal/issues"
	"github.com/yusufhazerhan/lanthra/server/internal/store"
)

// Only the changes alerts care about become events; hand-offs and manual moves do not.
func TestEventFor(t *testing.T) {
	cases := []struct {
		c    store.IssueChange
		want EventKind
	}{
		{store.IssueChange{To: store.StateNew, Kind: issues.KindError}, EventOpened},
		{store.IssueChange{To: store.StateNew, Kind: issues.KindPerf}, EventSlowed},
		{store.IssueChange{From: store.StateVerified, To: store.StateRegress}, EventRegressed},
		{store.IssueChange{From: store.StateAwaiting, To: store.StateVerified}, EventVerified},
		{store.IssueChange{From: store.StateAwaiting, To: store.StateSent, Reason: store.ReasonSeenAfterFix}, EventFixFailed},
		{store.IssueChange{From: store.StateAwaiting, To: store.StateSent, Reason: "gönderildi: kopya"}, ""},
		{store.IssueChange{From: store.StateNew, To: store.StateSent}, ""},
		{store.IssueChange{From: store.StateNew, To: store.StateIgnored}, ""},
	}
	for _, tc := range cases {
		e, ok := eventFor(tc.c)
		if ok != (tc.want != "") || e.Kind != tc.want {
			t.Errorf("%s → %s (%q): got %q ok=%v, want %q", tc.c.From, tc.c.To, tc.c.Reason, e.Kind, ok, tc.want)
		}
	}
}
