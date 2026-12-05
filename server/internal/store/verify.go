package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Evidence is what verification knows about an issue right now (docs/07 §12.3). Asking for it
// never changes the state; only real traffic does.
type Evidence struct {
	Issue          int    `json:"issue"`
	State          string `json:"state"`
	Since          string `json:"since"`           // the fix attempt (or dispatch) the evidence counts from
	CleanRuns      int    `json:"clean_runs"`      // runs through the broken step without errors since then
	Threshold      int    `json:"threshold"`       // clean runs needed
	NewOccurrences int    `json:"new_occurrences"` // the error happened again since then
	Verdict        string `json:"verdict"`         // verified, pending, failed, not_triggered, not_deployed
	Next           string `json:"next"`
	// Live only: the release that was live when the fix was made, and the first newer one seen
	// since (the deployed fix). Evidence counts only the newer release's runs.
	FixedIn  string `json:"fixed_in,omitempty"`
	Deployed string `json:"deployed,omitempty"`
	Live     bool   `json:"live,omitempty"`
}

// LiveQuiet is how long a deployed fix must go without the error to be verified on live with a
// single clean run, for flows that seldom run (docs/12 §13.6).
const LiveQuiet = 24 * time.Hour

// VerifyThreshold is how many clean runs verify a fix (docs/00 §10, adjustable later).
const VerifyThreshold = 3

// IssueEvidence collects the verification evidence for one issue.
func (s *SQLite) IssueEvidence(ctx context.Context, project, env string, shortID int) (Evidence, error) {
	var id, state, stepKey string
	var changed int64
	err := s.r.QueryRowContext(ctx, `SELECT issue_id, state, state_changed, step_key FROM issues WHERE project_id = ? AND env = ? AND short_id = ?`,
		project, env, shortID).Scan(&id, &state, &changed, &stepKey)
	if errors.Is(err, sql.ErrNoRows) {
		return Evidence{}, ErrNotFound
	}
	if err != nil {
		return Evidence{}, err
	}
	// Count from the latest hand-off or fix report, not from the last state change: once the
	// issue is verified its state_changed moves to the verification itself.
	var since sql.NullInt64
	_ = s.r.QueryRowContext(ctx, `SELECT MAX(ts_us) FROM issue_states WHERE project_id = ? AND env = ? AND issue_id = ? AND to_state IN (?, ?)`,
		project, env, id, StateAwaiting, StateSent).Scan(&since)
	if since.Valid && (state == StateVerified || state == StateAwaiting || state == StateSent) {
		changed = since.Int64
	}
	ev := Evidence{Issue: shortID, State: state, Threshold: VerifyThreshold, Since: time.UnixMicro(changed).UTC().Format(time.RFC3339), Live: s.Live}
	// On a live server, runs of the release that was live at the fix say nothing about the fix:
	// it is not deployed yet. Count only newer releases (release_id != the old one).
	relCond, relArgs := "", []any{}
	var firstNew int64
	if s.Live {
		_ = s.r.QueryRowContext(ctx, `SELECT release_id FROM flow_runs WHERE project_id = ? AND env = ? AND ts_us <= ? AND release_id != ''
			ORDER BY ts_us DESC LIMIT 1`, project, env, changed).Scan(&ev.FixedIn)
		if ev.FixedIn != "" {
			relCond, relArgs = ` AND release_id != '' AND release_id != ?`, []any{ev.FixedIn}
			var first sql.NullInt64
			_ = s.r.QueryRowContext(ctx, `SELECT MIN(ts_us) FROM flow_runs WHERE project_id = ? AND env = ? AND ts_us > ? AND release_id != '' AND release_id != ?`,
				project, env, changed, ev.FixedIn).Scan(&first)
			if first.Valid {
				firstNew = first.Int64
				_ = s.r.QueryRowContext(ctx, `SELECT release_id FROM flow_runs WHERE project_id = ? AND env = ? AND ts_us = ? LIMIT 1`,
					project, env, firstNew).Scan(&ev.Deployed)
			}
		}
	}
	if err := s.r.QueryRowContext(ctx, `SELECT COUNT(*) FROM occurrences WHERE project_id = ? AND env = ? AND issue_id = ? AND ts_us > ?`+relCond,
		append([]any{project, env, id, changed}, relArgs...)...).Scan(&ev.NewOccurrences); err != nil {
		return ev, err
	}
	// Clean runs of the issue's flows whose shape passes through the broken step.
	q := `SELECT COUNT(*) FROM flow_runs r
		JOIN flow_shapes sh ON sh.project_id = r.project_id AND sh.env = r.env AND sh.flow_id = r.flow_id AND sh.shape_id = r.shape_id
		WHERE r.project_id = ? AND r.env = ? AND r.ts_us > ? AND r.outcome = 'tamam'
		  AND r.flow_id IN (SELECT DISTINCT flow_id FROM occurrences WHERE project_id = ? AND env = ? AND issue_id = ? AND flow_id != '')`
	args := []any{project, env, changed, project, env, id}
	if relCond != "" {
		q += strings.ReplaceAll(relCond, "release_id", "r.release_id")
		args = append(args, relArgs...)
	}
	if stepKey != "" {
		q += ` AND instr(sh.steps, ?) > 0`
		args = append(args, `"key":`+jsonString(stepKey))
	}
	if err := s.r.QueryRowContext(ctx, q, args...).Scan(&ev.CleanRuns); err != nil {
		return ev, err
	}
	quietLong := firstNew > 0 && time.Since(time.UnixMicro(firstNew)) >= LiveQuiet
	switch {
	case state == StateVerified:
		ev.Verdict, ev.Next = "verified", "Lanthra verified the fix from real traffic."
	case ev.NewOccurrences > 0:
		ev.Verdict, ev.Next = "failed", "The error happened again after the fix; look at the newest occurrence with get_issue."
	case ev.FixedIn != "" && ev.Deployed == "":
		ev.Verdict, ev.Next = "not_deployed", fmt.Sprintf("The live app still runs release %s, from before the fix. Lanthra verifies once a newer release is deployed and the flow runs.", ev.FixedIn)
	case ev.CleanRuns >= ev.Threshold, ev.Live && ev.CleanRuns >= 1 && quietLong:
		ev.Verdict, ev.Next = "verified", "The flow ran cleanly enough times; Lanthra marks the issue verified."
	case ev.CleanRuns == 0:
		ev.Verdict, ev.Next = "not_triggered", "The flow has not run since the fix. Trigger it (or ask the user to) so Lanthra can verify."
	default:
		ev.Verdict, ev.Next = "pending", fmt.Sprintf("%d of %d clean runs so far; run the flow again.", ev.CleanRuns, ev.Threshold)
	}
	return ev, nil
}

// VerifyAwaiting moves issues awaiting a fix to Doğrulandı when the evidence is complete
// (F9). It returns the numbers it verified, per project/env.
func (s *SQLite) VerifyAwaiting(ctx context.Context) ([]string, error) {
	rows, err := s.r.QueryContext(ctx, `SELECT project_id, env, short_id FROM issues WHERE state = ?`, StateAwaiting)
	if err != nil {
		return nil, err
	}
	type key struct {
		p, e string
		n    int
	}
	var keys []key
	for rows.Next() {
		var k key
		if err := rows.Scan(&k.p, &k.e, &k.n); err != nil {
			rows.Close()
			return nil, err
		}
		keys = append(keys, k)
	}
	rows.Close()
	var done []string
	for _, k := range keys {
		ev, err := s.IssueEvidence(ctx, k.p, k.e, k.n)
		if err != nil {
			return done, err
		}
		if ev.Verdict != "verified" {
			continue
		}
		reason := fmt.Sprintf("düzeltmeden sonra akış %d kez hatasız çalıştı", ev.CleanRuns)
		switch {
		case ev.Deployed != "" && ev.CleanRuns >= ev.Threshold:
			reason = fmt.Sprintf("canlıda doğrulandı: %s sürümünde akış %d kez hatasız çalıştı", ev.Deployed, ev.CleanRuns)
		case ev.Deployed != "":
			reason = fmt.Sprintf("canlıda doğrulandı: %s sürümü 24 saattir hatasız, akış %d kez çalıştı", ev.Deployed, ev.CleanRuns)
		case ev.Live:
			reason = fmt.Sprintf("canlıda doğrulandı: düzeltmeden sonra akış %d kez hatasız çalıştı (uygulama sürüm bildirmiyor)", ev.CleanRuns)
		}
		if err := s.SetIssueState(ctx, k.p, k.e, k.n, StateVerified, reason, false); err != nil {
			return done, err
		}
		done = append(done, fmt.Sprintf("%s/%s#%d", k.p, k.e, k.n))
	}
	return done, nil
}

func jsonString(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `"`, `\"`)
	return `"` + r.Replace(s) + `"`
}
