package api

// Agent hooks (F7.19, docs/09 §3): Claude Code (http hook) and Codex (`lanthra hook`, command hook)
// POST their event JSON here and get back context to add to the session. SessionStart gets a short
// summary of open issues; UserPromptSubmit only gets what changed since this session last heard from
// Lanthra. Only issue numbers, plain titles and states go out: never raw text from the app.

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/yusufhazerhan/lanthra/server/internal/plain"
	"github.com/yusufhazerhan/lanthra/server/internal/store"
)

const (
	hookMaxChars   = 600 // Lanthra's own limit (Claude Code allows 10,000)
	hookMaxIssues  = 3
	hookTitleMax   = 150
	hookSessionTTL = 24 * time.Hour
)

type hookSession struct {
	seen    map[int]string // issue number -> state when this session last heard about it
	touched time.Time
}

type hookSessions struct {
	mu sync.Mutex
	m  map[string]*hookSession
}

func (h *hookSessions) get(id string, now time.Time) (*hookSession, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.m == nil {
		h.m = map[string]*hookSession{}
	}
	for k, s := range h.m {
		if now.Sub(s.touched) > hookSessionTTL {
			delete(h.m, k)
		}
	}
	s, ok := h.m[id]
	if !ok {
		s = &hookSession{seen: map[int]string{}}
		h.m[id] = s
	}
	s.touched = now
	return s, ok
}

func openState(s string) bool {
	return s == store.StateNew || s == store.StateSent || s == store.StateAwaiting || s == store.StateRegress
}

// hookTitle is the plain title, cleaned so it cannot spill extra lines into the agent's context.
func hookTitle(is *store.IssueSummary, lang string) string {
	describe(is)
	t, place := is.Plain.EN.Title, plain.PlaceEN(is.StepKind, is.StepTechnical, is.Screen)
	if lang == "tr" {
		t, place = is.Plain.TR.Title, plain.PlaceTR(is.StepKind, is.StepTechnical, is.Screen)
	}
	// Name the broken step unless the title already does.
	if is.StepKind != "" && !strings.Contains(strings.ToLower(t), strings.ToLower(is.StepTechnical)) {
		t += " (" + place + ")"
	}
	t = strings.Join(strings.Fields(t), " ")
	if utf8.RuneCountInString(t) > hookTitleMax {
		t = string([]rune(t)[:hookTitleMax-1]) + "…"
	}
	return t
}

type hookText struct {
	lang string
}

func (h hookText) s(en, tr string) string {
	if h.lang == "tr" {
		return tr
	}
	return en
}

// listLine renders up to three issues and "and N more", within the character budget.
func (h hookText) listLine(items []string, budget int) string {
	var b strings.Builder
	shown := 0
	for _, it := range items {
		if shown == hookMaxIssues || b.Len()+len(it)+1 > budget {
			break
		}
		b.WriteString(" ")
		b.WriteString(it)
		shown++
	}
	if rest := len(items) - shown; rest > 0 {
		b.WriteString(h.s(fmt.Sprintf(" And %d more.", rest), fmt.Sprintf(" Ve %d sorun daha.", rest)))
	}
	return b.String()
}

func (a *API) hook(w http.ResponseWriter, r *http.Request) {
	event := r.PathValue("event")
	var name string
	switch event {
	case "session-start":
		name = "SessionStart"
	case "user-prompt-submit":
		name = "UserPromptSubmit"
	default:
		writeJSON(w, http.StatusNotFound, map[string]string{"hata": "bilinmeyen kanca olayı"})
		return
	}
	var in struct {
		SessionID string `json:"session_id"`
	}
	_ = json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&in)
	if in.SessionID == "" {
		in.SessionID = "anon"
	}
	if a.Activity != nil {
		a.Activity.markHook()
	}
	project, env := a.scope(r)
	h := hookText{lang: a.lang(r)}
	now := time.Now()

	list, err := a.Store.Issues(r.Context(), project, env, now)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{}) // never block the agent
		return
	}
	sess, known := a.hooks.get(in.SessionID+"\x00"+project+"\x00"+env, now)

	summary := name == "SessionStart" || !known
	var text string
	if summary {
		text = a.hookSummary(r, project, env, list, h)
	}
	// Hooks of one session can arrive together; reading and updating seen under one lock keeps
	// the map safe and each change reported once.
	a.hooks.mu.Lock()
	if !summary {
		text = hookChanges(list, sess, h)
	}
	for i := range list {
		sess.seen[list[i].ShortID] = list[i].State
	}
	a.hooks.mu.Unlock()

	if text == "" {
		writeJSON(w, http.StatusOK, map[string]any{})
		return
	}
	if utf8.RuneCountInString(text) > hookMaxChars {
		text = string([]rune(text)[:hookMaxChars-1]) + "…"
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"hookSpecificOutput": map[string]any{"hookEventName": name, "additionalContext": text},
	})
}

// hookSummary: open issues at the start of a session, or a setup note when no data has arrived.
func (a *API) hookSummary(r *http.Request, project, env string, list []store.IssueSummary, h hookText) string {
	var items []string
	for i := range list {
		if openState(list[i].State) {
			items = append(items, fmt.Sprintf("#%d %s.", list[i].ShortID, hookTitle(&list[i], h.lang)))
		}
	}
	if len(items) == 0 {
		if tr, err := a.Store.RecentTraces(r.Context(), project, env, 1); err == nil && len(tr) == 0 {
			return h.s("Lanthra (this app's error tracker) has not received any data from this app yet. If the user asks about Lanthra, run `npx lanthra doctor`.",
				"Lanthra (bu uygulamanın hata izleyicisi) bu uygulamadan henüz veri almadı. Kullanıcı Lanthra'yı sorarsa `npx lanthra doctor` çalıştır.")
		}
		return ""
	}
	head := h.s(fmt.Sprintf("Lanthra (this app's error tracker): %d open problem(s).", len(items)),
		fmt.Sprintf("Lanthra (bu uygulamanın hata izleyicisi): %d açık sorun.", len(items)))
	tail := h.s(" Details with the lanthra MCP tools (get_issue). Mention them only if relevant to the user's request.",
		" Ayrıntı lanthra MCP araçlarında (get_issue). Yalnız kullanıcının isteğiyle ilgiliyse söz et.")
	return head + h.listLine(items, hookMaxChars-len(head)-len(tail)) + tail
}

// hookChanges: what happened since the session last heard from Lanthra.
func hookChanges(list []store.IssueSummary, sess *hookSession, h hookText) string {
	var fresh, verified, back []string
	for i := range list {
		is := &list[i]
		prev, had := sess.seen[is.ShortID]
		switch {
		case !had && openState(is.State):
			fresh = append(fresh, fmt.Sprintf("#%d %s.", is.ShortID, hookTitle(is, h.lang)))
		case had && prev != is.State && is.State == store.StateVerified:
			verified = append(verified, fmt.Sprintf("#%d", is.ShortID))
		case had && prev != is.State && is.State == store.StateRegress:
			back = append(back, fmt.Sprintf("#%d %s.", is.ShortID, hookTitle(is, h.lang)))
		}
	}
	var parts []string
	if len(fresh) > 0 {
		head := h.s(fmt.Sprintf("Lanthra: %d new problem(s) in this app.", len(fresh)), fmt.Sprintf("Lanthra: uygulamada %d yeni sorun.", len(fresh)))
		parts = append(parts, head+h.listLine(fresh, 380))
	}
	if len(back) > 0 {
		head := h.s("Lanthra: came back after a fix:", "Lanthra: düzeltmeden sonra tekrarladı:")
		parts = append(parts, head+h.listLine(back, 200))
	}
	if len(verified) > 0 {
		parts = append(parts, h.s("Lanthra verified the fix from real use: ", "Lanthra düzeltmeyi gerçek kullanımdan doğruladı: ")+strings.Join(verified, ", ")+".")
	}
	return strings.Join(parts, " ")
}
