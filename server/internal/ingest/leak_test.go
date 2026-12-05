package ingest

// Leak test (docs/11 §6.2, F12 acceptance): known fake personal data goes in through the real
// endpoints and the database file is searched byte for byte. One hit fails the test.

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yusufhazerhan/lanthra/server/internal/model"
	"github.com/yusufhazerhan/lanthra/server/internal/normalize"
	"github.com/yusufhazerhan/lanthra/server/internal/scrub"
	"github.com/yusufhazerhan/lanthra/server/internal/store"
)

type directSink struct {
	t  *testing.T
	st *store.SQLite
}

func (d directSink) Offer(b model.Batch) bool {
	if err := d.st.Write(context.Background(), b); err != nil {
		d.t.Fatal(err)
	}
	return true
}

var secrets = []string{
	"ayse.yilmaz@example.com", "10000000146", "4111 1111 1111 1111", "4111111111111111",
	"0532 123 45 67", "TR330006100519786457841326", "sk_live_51HxAbCdEfGh", "203.0.113.77",
	"musteri-42", "hunter2pass", "S3cr3tDbPass",
}

const leakOTLP = `{"resourceSpans":[{"resource":{"attributes":[
  {"key":"service.name","value":{"stringValue":"dukkan-next"}},
  {"key":"lanthra.project","value":{"stringValue":"dukkan"}}]},
 "scopeSpans":[{"scope":{"name":"next.js"},"spans":[{
  "traceId":"5b8efff798038103d269b633813fc60c","spanId":"eee19b7ec3c1b174","name":"POST /api/odeme","kind":2,
  "startTimeUnixNano":"1796068700000000000","endTimeUnixNano":"1796068700100000000",
  "status":{"code":2,"message":"payment failed for ayse.yilmaz@example.com"},
  "attributes":[
   {"key":"http.request.method","value":{"stringValue":"POST"}},
   {"key":"url.full","value":{"stringValue":"https://shop.example/api/odeme?email=ayse.yilmaz@example.com&card=4111111111111111"}},
   {"key":"client.address","value":{"stringValue":"203.0.113.77"}},
   {"key":"enduser.id","value":{"stringValue":"musteri-42"}},
   {"key":"app.note","value":{"stringValue":"IBAN TR330006100519786457841326 tel 0532 123 45 67"}},
   {"key":"db.connection_string","value":{"stringValue":"postgres://app:S3cr3tDbPass@db:5432/x"}}],
  "events":[{"name":"exception","timeUnixNano":"1796068700050000000","attributes":[
   {"key":"exception.type","value":{"stringValue":"Error"}},
   {"key":"exception.message","value":{"stringValue":"card 4111 1111 1111 1111 of TC 10000000146 declined; key sk_live_51HxAbCdEfGh; password=hunter2pass"}},
   {"key":"exception.stacktrace","value":{"stringValue":"Error: card 4111 1111 1111 1111 declined for ayse.yilmaz@example.com\n    at pay (app/api/odeme/route.ts:12:9)"}}]}]
 }]}]}]}`

const leakBrowser = `{"project":"dukkan","session":"sess01","user":"musteri-42","events":[
 {"type":"action","ts":1796068700000,"dur":50,"route":"/odeme","path":"/odeme","label":"Pay as ayse.yilmaz@example.com",
  "trace_id":"7c8efff798038103d269b633813fc60c","span_id":"aaa19b7ec3c1b174"},
 {"type":"error","ts":1796068700010,"route":"/odeme","path":"/odeme","name":"TypeError",
  "message":"cannot read card 4111 1111 1111 1111 (TC 10000000146)","stack":"TypeError: x\n at p (app/odeme/page.tsx:3:1)",
  "trace_id":"7c8efff798038103d269b633813fc60c","span_id":"aaa19b7ec3c1b174"}]}`

func TestNoPersonalDataReachesTheDatabase(t *testing.T) {
	dir := t.TempDir()
	st, err := store.OpenSQLite(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	salt := "test-salt-0123456789abcdef0123456789"
	h := &Handler{
		Sink: directSink{t, st}, MaxBodyBytes: 1 << 20, Counters: &Counters{},
		Log:       slog.New(slog.NewTextHandler(io.Discard, nil)),
		Normalize: normalize.Options{DefaultProject: "dukkan", DefaultEnv: "canli", UserSalt: salt},
	}
	mux := http.NewServeMux()
	h.Register(mux)
	for _, c := range []struct{ path, ctype, body string }{
		{"/v1/traces", "application/json", leakOTLP},
		{"/ingest/browser", "text/plain", leakBrowser},
	} {
		r := httptest.NewRequest("POST", c.path, strings.NewReader(c.body))
		r.Header.Set("Content-Type", c.ctype)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code >= 300 {
			t.Fatalf("%s: %d %s", c.path, w.Code, w.Body)
		}
	}
	// Read through SQL (what the API serves) and through the file bytes (what a backup holds).
	var dump strings.Builder
	for _, q := range []string{
		`SELECT name || status_message || url_query || attrs FROM spans`,
		`SELECT message || stacktrace_raw FROM exceptions`,
	} {
		rows, err := st.DB().QueryContext(context.Background(), q)
		if err != nil {
			t.Fatal(err)
		}
		for rows.Next() {
			var s string
			_ = rows.Scan(&s)
			dump.WriteString(s + "\n")
		}
		rows.Close()
	}
	if !strings.Contains(dump.String(), "[kart]") || !strings.Contains(dump.String(), "203.0.113.0") {
		t.Fatalf("expected masks missing; dump:\n%s", dump.String())
	}
	st.Close()
	files, _ := filepath.Glob(filepath.Join(dir, "lanthra.db*"))
	var raw []byte
	for _, f := range files {
		b, _ := os.ReadFile(f)
		raw = append(raw, b...)
	}
	for _, s := range secrets {
		if strings.Contains(dump.String(), s) || bytes.Contains(raw, []byte(s)) {
			t.Errorf("personal data %q reached the database", s)
		}
	}
	if !strings.Contains(dump.String(), scrub.UserID(salt, "musteri-42")) {
		t.Error("hashed user id missing (needed for deletion by user)")
	}

	// Deletion by user removes both the server and the browser trace of that user.
	st, err = store.OpenSQLite(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	res, err := st.EraseBy(context.Background(), "dukkan", "user", scrub.UserID(salt, "musteri-42"))
	if err != nil || res.Traces != 2 || res.Spans < 2 || res.Exceptions < 2 {
		t.Fatalf("erase by user = %+v %v", res, err)
	}
	var left int
	_ = st.DB().QueryRowContext(context.Background(), `SELECT (SELECT COUNT(*) FROM spans) + (SELECT COUNT(*) FROM exceptions)`).Scan(&left)
	if left != 0 {
		t.Errorf("%d rows left after erase", left)
	}
	if res, _ := st.EraseBy(context.Background(), "dukkan", "session", "sess01"); res.Traces != 0 {
		t.Errorf("second erase found %d traces", res.Traces)
	}
}
