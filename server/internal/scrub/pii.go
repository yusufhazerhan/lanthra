package scrub

// Pattern scrubbing of free text (F12.11, docs/11 §6.2). Runs on every text field after
// normalize and before storage. Built-in rules cannot be turned off, only extended (Extra).
// Checksummed rules (TCKN, card, IBAN) validate the digits so random numbers are not masked.

import (
	"crypto/sha256"
	"encoding/hex"
	"math/big"
	"net/netip"
	"regexp"
	"strings"
	"sync"
	"unicode"
)

var (
	privateKeyRe = regexp.MustCompile(`(?s)-----BEGIN [A-Z ]*PRIVATE KEY-----.*?(-----END [A-Z ]*PRIVATE KEY-----|$)`)
	connStrRe    = regexp.MustCompile(`\b([a-zA-Z][a-zA-Z0-9+.-]*://[^:/\s@]+:)[^@\s/]+@`)
	jwtRe        = regexp.MustCompile(`\beyJ[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+`)
	bearerRe     = regexp.MustCompile(`(?i)\b(bearer|basic)\s+[A-Za-z0-9._~+/=-]+`)
	knownKeyRe   = regexp.MustCompile(`\b(?:sk_live_|sk_test_|rk_live_|rk_test_|pk_live_|whsec_|ghp_|gho_|ghu_|ghs_|github_pat_|glpat-|xox[abprs]-|sk-ant-|sk-proj-|sk-live-|lth_pat_|lth_sec_|lth_pub_|SG\.|npm_)[A-Za-z0-9_\-.]{8,}|\bAKIA[0-9A-Z]{16}\b|\bAIza[0-9A-Za-z_\-]{35}`)
	keyValueRe   = regexp.MustCompile(`(?i)\b([\w.-]*(?:password|passwd|pwd|secret|token|api[_-]?key|apikey|authorization|sifre|şifre|parola)[\w.-]*)("?\s*[=:]\s*)("[^"]*"|'[^']*'|[^\s,;&"'}\]]+)`)
	emailRe      = regexp.MustCompile(`[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}`)
	ibanRe       = regexp.MustCompile(`\b[A-Z]{2}\d{2}(?: ?[A-Z0-9]){11,30}\b`)
	cardRe       = regexp.MustCompile(`\b\d(?:[ -]?\d){12,18}\b`)
	tcknRe       = regexp.MustCompile(`\b[1-9]\d{10}\b`)
	phoneTRRe    = regexp.MustCompile(`(?:\+90[ -]?|\b0)\(?5\d{2}\)?[ -]?\d{3}[ -]?\d{2}[ -]?\d{2}\b`)
	phoneIntlRe  = regexp.MustCompile(`\+\d{1,3}[ -]\(?\d{2,4}\)?[ -]?\d{3,4}[ -]?\d{3,4}\b`)
	entropyRe    = regexp.MustCompile(`[A-Za-z0-9_\-+/=]{32,}`)
)

func digitsOf(s string) []int {
	var d []int
	for _, r := range s {
		if r >= '0' && r <= '9' {
			d = append(d, int(r-'0'))
		}
	}
	return d
}

// ValidTCKN checks the two check digits of a Turkish identity number.
func ValidTCKN(s string) bool {
	d := digitsOf(s)
	if len(d) != 11 || d[0] == 0 {
		return false
	}
	odd := d[0] + d[2] + d[4] + d[6] + d[8]
	even := d[1] + d[3] + d[5] + d[7]
	if ((odd*7-even)%10+10)%10 != d[9] {
		return false
	}
	sum := 0
	for _, v := range d[:10] {
		sum += v
	}
	return sum%10 == d[10]
}

// ValidLuhn checks a card number's Luhn digit (13–19 digits).
func ValidLuhn(s string) bool {
	d := digitsOf(s)
	if len(d) < 13 || len(d) > 19 {
		return false
	}
	sum := 0
	for i := len(d) - 1; i >= 0; i-- {
		v := d[i]
		if (len(d)-1-i)%2 == 1 {
			v *= 2
			if v > 9 {
				v -= 9
			}
		}
		sum += v
	}
	return sum%10 == 0
}

// ValidIBAN checks the mod-97 checksum.
func ValidIBAN(s string) bool {
	s = strings.ReplaceAll(s, " ", "")
	if len(s) < 15 || len(s) > 34 {
		return false
	}
	re := s[4:] + s[:4]
	var b strings.Builder
	for _, r := range re {
		switch {
		case r >= '0' && r <= '9':
			b.WriteRune(r)
		case r >= 'A' && r <= 'Z':
			b.WriteString(big.NewInt(int64(r - 'A' + 10)).String())
		default:
			return false
		}
	}
	n, ok := new(big.Int).SetString(b.String(), 10)
	return ok && new(big.Int).Mod(n, big.NewInt(97)).Int64() == 1
}

func replaceValid(re *regexp.Regexp, s, mask string, valid func(string) bool) string {
	return re.ReplaceAllStringFunc(s, func(m string) string {
		if valid(m) {
			return mask
		}
		return m
	})
}

// maskKeyValue masks the value of a secret-named pair, keeping its quotes. Values another rule
// already masked, and the scheme word of an Authorization header, are left alone.
func maskKeyValue(m string) string {
	g := keyValueRe.FindStringSubmatch(m)
	key, sep, val := g[1], g[2], g[3]
	lv := strings.ToLower(val)
	if strings.HasPrefix(val, "[") || lv == "bearer" || lv == "basic" {
		return m
	}
	if len(val) >= 2 && (val[0] == '"' || val[0] == '\'') {
		return key + sep + val[:1] + "[gizli]" + val[len(val)-1:]
	}
	return key + sep + "[gizli]"
}

// Extra holds user rules (lanthra.config.json scrub.rules); they run after the built-ins.
var (
	extraMu sync.RWMutex
	extra   []*regexp.Regexp
)

// SetExtra replaces the user rules. Invalid patterns are returned and skipped.
func SetExtra(patterns []string) (bad []string) {
	var rs []*regexp.Regexp
	for _, p := range patterns {
		r, err := regexp.Compile(p)
		if err != nil {
			bad = append(bad, p)
			continue
		}
		rs = append(rs, r)
	}
	extraMu.Lock()
	extra = rs
	extraMu.Unlock()
	return bad
}

// Text masks personal data and secrets in free text: attribute values, status messages,
// labels. Order matters: whole secrets first, so later rules do not cut them in half.
func Text(s string) string {
	if s == "" {
		return s
	}
	s = privateKeyRe.ReplaceAllString(s, "[özel anahtar]")
	s = connStrRe.ReplaceAllString(s, "${1}[gizli]@")
	s = jwtRe.ReplaceAllString(s, "[belirteç]")
	s = bearerRe.ReplaceAllString(s, "$1 [belirteç]")
	s = knownKeyRe.ReplaceAllString(s, "[anahtar]")
	s = keyValueRe.ReplaceAllStringFunc(s, maskKeyValue)
	s = emailRe.ReplaceAllString(s, "[e-posta]")
	s = replaceValid(ibanRe, s, "[iban]", ValidIBAN)
	s = replaceValid(cardRe, s, "[kart]", ValidLuhn)
	s = replaceValid(tcknRe, s, "[tckn]", ValidTCKN)
	s = phoneTRRe.ReplaceAllString(s, "[telefon]")
	s = phoneIntlRe.ReplaceAllString(s, "[telefon]")
	extraMu.RLock()
	for _, r := range extra {
		s = r.ReplaceAllString(s, "[gizli]")
	}
	extraMu.RUnlock()
	return s
}

// Message is Text plus the high-entropy rule, for error messages and console text only:
// attribute values legitimately carry ids and hashes, messages rarely do.
func Message(s string) string {
	s = Text(s)
	return entropyRe.ReplaceAllStringFunc(s, func(m string) string {
		var up, low, dig bool
		for _, r := range m {
			switch {
			case unicode.IsUpper(r):
				up = true
			case unicode.IsLower(r):
				low = true
			case unicode.IsDigit(r):
				dig = true
			}
		}
		// Upper, lower and digits together: keys and tokens. Lower-case hex (hashes, trace ids)
		// and UUIDs stay readable.
		if up && low && dig {
			return "[olası anahtar]"
		}
		return m
	})
}

// IP shortens an address before storage (docs/11 §6.1): IPv4 keeps 3 octets, IPv6 keeps
// the first 48 bits. The full address is never stored. Non-addresses come back masked.
func IP(s string) string {
	a, err := netip.ParseAddr(strings.Trim(strings.TrimSpace(s), "[]"))
	if err != nil {
		if ap, err2 := netip.ParseAddrPort(strings.TrimSpace(s)); err2 == nil {
			a = ap.Addr()
		} else {
			return Masked
		}
	}
	a = a.Unmap()
	bits := 24
	if a.Is6() {
		bits = 48
	}
	p, _ := a.Prefix(bits)
	return p.Addr().String()
}

// IPAttr reports whether an attribute holds a client or peer IP address.
func IPAttr(key string) bool {
	switch key {
	case "client.address", "network.peer.address", "net.peer.ip", "net.sock.peer.addr", "http.client_ip",
		"source.address", "net.host.ip", "network.local.address":
		return true
	}
	return false
}

// UserAttr reports whether an attribute holds an end-user id (OpenTelemetry enduser.id, or what
// the browser package sends for lanthra.setUser).
func UserAttr(key string) bool {
	return key == "enduser.id" || key == "user.id" || key == "lanthra.user"
}

// UserID turns a user id into a salted hash (docs/11 §6.1): enough to count affected users and
// to delete one user's data on request, without storing who they are.
func UserID(salt, id string) string {
	if id == "" {
		return ""
	}
	h := sha256.Sum256([]byte(salt + "\x00" + id))
	return "u_" + hex.EncodeToString(h[:10])
}

var routeRe = regexp.MustCompile(`^[A-Za-z0-9/_.\-:\[\]{}()@+~%=,*$]{1,256}$`)

// Route keeps a route template or screen name only if it looks like one: path characters, no
// spaces, quotes, backticks or line breaks. Anything else came from a page that wants to talk
// to the agent (the browser key is public) and becomes "?" (security review, F13.7).
func Route(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	if !routeRe.MatchString(s) {
		return "?"
	}
	return s
}

// Path masks personal data and secret-looking segments in a URL path: e-mail addresses, known
// keys, and long mixed-case tokens (reset links, magic links) become placeholders.
func Path(p string) string {
	if p == "" {
		return p
	}
	parts := strings.Split(p, "/")
	for i, seg := range parts {
		if seg == "" {
			continue
		}
		t := Text(seg)
		if t == seg && len(seg) >= 24 {
			var up, low, dig bool
			for _, r := range seg {
				switch {
				case unicode.IsUpper(r):
					up = true
				case unicode.IsLower(r):
					low = true
				case unicode.IsDigit(r):
					dig = true
				}
			}
			if up && low && dig {
				t = "[belirteç]"
			}
		}
		parts[i] = t
	}
	return strings.Join(parts, "/")
}
