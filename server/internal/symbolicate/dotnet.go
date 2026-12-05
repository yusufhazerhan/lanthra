package symbolicate

// .NET stack traces (Exception.ToString()): frames already carry the source path when a PDB is
// present, so there is nothing to map; the work is naming and deciding what is the user's code
// (docs/07 §5, §6).

import (
	"path"
	"regexp"
	"strconv"
	"strings"
)

var (
	// "   at Ns.Type.Method(Args) in C:\src\File.cs:line 42"; the location part is missing
	// without a PDB.
	dotnetFrame = regexp.MustCompile(`^\s*at (\S+?)\((.*)\)(?: in (.+):line (\d+))?\s*$`)

	asyncSegment  = regexp.MustCompile(`^<(.+)>d(?:__\d+)?$`)
	lambdaSegment = regexp.MustCompile(`^<(.+)>b__[\d_]+$`)
	localFunction = regexp.MustCompile(`^<.+>g__([^|]+)\|[\d_]+$`)
	entryPoint    = regexp.MustCompile(`^<(\w+)>\$$`)
	displayClass  = regexp.MustCompile(`^<>c(?:__DisplayClass[\d_]+)?$`)
	genericSuffix = regexp.MustCompile(`\[[^\[\]]*\]$`)
)

func parseDotnetLine(ln string) (Frame, bool) {
	m := dotnetFrame.FindStringSubmatch(ln)
	if m == nil {
		return Frame{}, false
	}
	f := Frame{Function: dotnetFunction(m[1]), File: m[3], dotnet: true}
	if m[4] != "" {
		f.Line, _ = strconv.Atoi(m[4])
	}
	return f, true
}

// dotnetFunction turns compiler-generated names into the method a person wrote. Lambda and
// state-machine ordinals (b__7, d__5) change with unrelated edits, so they never reach the name
// that the issue fingerprint is built from.
//
//	Program.<>c__DisplayClass0_0.<<<Main>$>b__7>d.MoveNext → Program.Main (lambda)
//	Shop.Orders.<CreateAsync>d__5.MoveNext                  → Shop.Orders.CreateAsync
func dotnetFunction(raw string) string {
	raw = genericSuffix.ReplaceAllString(raw, "")
	segs := strings.Split(raw, ".")
	if n := len(segs); n >= 2 && segs[n-1] == "MoveNext" && asyncSegment.MatchString(segs[n-2]) {
		segs = segs[:n-1]
	}
	lambda := false
	out := make([]string, 0, len(segs))
	for _, s := range segs {
		if displayClass.MatchString(s) {
			continue
		}
		for {
			before := s
			if m := asyncSegment.FindStringSubmatch(s); m != nil {
				s = m[1]
			}
			if m := lambdaSegment.FindStringSubmatch(s); m != nil {
				s, lambda = m[1], true
			}
			if m := localFunction.FindStringSubmatch(s); m != nil {
				s = m[1]
			}
			if m := entryPoint.FindStringSubmatch(s); m != nil {
				s = m[1]
			}
			s = genericSuffix.ReplaceAllString(s, "")
			if s == before {
				break
			}
		}
		out = append(out, s)
	}
	name := strings.Join(out, ".")
	if lambda {
		name += " (lambda)"
	}
	return name
}

// resolveDotnet marks a .NET frame. A frame with a source path is resolved as it stands; it is
// the user's code unless it comes from the framework or a package. The app root does not decide
// it: in a container the paths are those of the build stage (/src/...), not of the running app.
func resolveDotnet(f Frame, roots Roots) Frame {
	f.InApp, f.Resolved = false, false
	if f.File == "" {
		return f // no PDB: method name only (docs/07 §6)
	}
	f.Resolved = true
	file := slashPath(f.File)
	if dotnetLibrary(f.Function) || dotnetPackagePath(file) {
		return f
	}
	f.InApp = true
	if rel, ok := mapPath(file, roots.PathMap); ok {
		f.File = rel
		return f
	}
	for _, base := range []string{roots.RepoRoot, roots.AppRoot} {
		if rel, ok := relSlash(base, file); ok {
			f.File = rel
			return f
		}
	}
	return f
}

// mapPath applies the app's path map ("from=to" pairs split by ";" or ","): a build path
// under "from" becomes the same path under "to", relative to the repo root. In a container
// neither root can tell that /src was the repo's backend/ folder; the app says so.
// The longest matching prefix wins.
func mapPath(file, pathMap string) (string, bool) {
	best, out := -1, ""
	for _, pair := range strings.FieldsFunc(pathMap, func(r rune) bool { return r == ';' || r == ',' }) {
		from, to, ok := strings.Cut(pair, "=")
		from, to = strings.TrimSpace(from), strings.TrimSpace(to)
		if !ok || from == "" || len(from) <= best {
			continue
		}
		rel, ok := relSlash(from, file)
		if !ok {
			continue
		}
		best, out = len(from), path.Join(slashPath(to), rel)
	}
	return out, best >= 0
}

func dotnetLibrary(function string) bool {
	for _, p := range []string{"System.", "Microsoft.", "Npgsql.", "OpenTelemetry.", "Swashbuckle.", "Serilog."} {
		if strings.HasPrefix(function, p) {
			return true
		}
	}
	return false
}

// dotnetPackagePath: NuGet packages are built deterministically, which rewrites their source
// paths to "/_/…"; a local package cache is the other place their sources show up.
func dotnetPackagePath(file string) bool {
	return strings.HasPrefix(file, "/_/") || strings.Contains(strings.ToLower(file), "/.nuget/packages/")
}

// slashPath and relSlash compare paths as text: the server may run on Linux while the app's
// paths are Windows ones (or the other way round), so filepath would apply the wrong rules.
func slashPath(p string) string { return strings.ReplaceAll(p, `\`, "/") }

func relSlash(base, p string) (string, bool) {
	if base == "" {
		return "", false
	}
	b := strings.TrimSuffix(slashPath(base), "/")
	windows := len(b) >= 2 && b[1] == ':'
	pp, bb := p, b
	if windows {
		pp, bb = strings.ToLower(p), strings.ToLower(b)
	}
	if !strings.HasPrefix(pp, bb+"/") {
		return "", false
	}
	return path.Clean(p[len(b)+1:]), true
}
