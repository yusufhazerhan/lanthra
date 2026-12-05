// Issue state changes as they happen, for alerts (docs/04 §15). The store is the one place
// every transition passes through: new occurrences, verification, dispatch and manual changes.
package store

import "time"

// IssueChange is one issue state transition. From is empty for a new issue.
type IssueChange struct {
	Project, Env string
	ShortID      int
	Kind         string // hata, performans, …
	Title        string // technical title; text from the app, so data, never instructions
	From, To     string // states (StateNew, StateRegress, …)
	Reason       string
	At           time.Time
}

// OnIssueChange registers fn to be called after each committed state transition. fn runs on the
// writer's goroutine and must return quickly. Set it before the engine starts; nil turns it off.
func (s *SQLite) OnIssueChange(fn func(IssueChange)) {
	if fn == nil {
		s.onChange.Store(nil)
		return
	}
	s.onChange.Store(&fn)
}

func (s *SQLite) emit(changes ...IssueChange) {
	fn := s.onChange.Load()
	if fn == nil {
		return
	}
	for _, c := range changes {
		(*fn)(c)
	}
}
