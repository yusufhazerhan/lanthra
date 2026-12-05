package symbolicate

import "testing"

// Captured from examples/kucuk-dukkan-dotnet (.NET 10, Minimal API, H2 switch); only the user
// folder in the paths is changed.
const dotnetH2 = "System.InvalidOperationException: Sequence contains no elements\r\n" +
	"   at System.Linq.ThrowHelper.ThrowNoElementsException()\r\n" +
	"   at System.Linq.Enumerable.First[TSource](IEnumerable`1 source)\r\n" +
	"   at Program.<>c__DisplayClass0_0.<<<Main>$>b__9>d.MoveNext() in C:\\Users\\dev\\shop\\api\\Program.cs:line 99\r\n" +
	"--- End of stack trace from previous location ---\r\n" +
	"   at Microsoft.AspNetCore.Http.RequestDelegateFactory.ExecuteTaskResult[T](Task`1 task, HttpContext httpContext)\r\n" +
	"   at Microsoft.AspNetCore.Http.RequestDelegateFactory.<>c__DisplayClass102_2.<<HandleRequestBodyAndCompileRequestDelegateForJson>b__2>d.MoveNext()\r\n" +
	"--- End of stack trace from previous location ---\r\n" +
	"   at Microsoft.AspNetCore.Diagnostics.DeveloperExceptionPageMiddlewareImpl.Invoke(HttpContext context)"

func TestDotnetStackResolves(t *testing.T) {
	frames := ParseStack(dotnetH2)
	if len(frames) != 6 {
		t.Fatalf("parsed %d frames: %+v", len(frames), frames)
	}
	var r Resolver
	out, status := r.Resolve(frames, Roots{AppRoot: `C:\Users\dev\shop\api`, RepoRoot: `C:\Users\dev\shop`})
	if status != "tam" {
		t.Fatalf("status = %s, frames %+v", status, out)
	}
	for i, f := range out {
		if f.InApp != (i == 2) {
			t.Errorf("frame %d (%s) in-app = %v", i, f.Function, f.InApp)
		}
	}
	f := out[2]
	if f.File != "api/Program.cs" || f.Line != 99 || f.Function != "Program.Main (lambda)" || !f.Resolved {
		t.Errorf("app frame = %+v", f)
	}
	if out[1].Function != "System.Linq.Enumerable.First" {
		t.Errorf("library frame name = %q", out[1].Function)
	}
}

// .NET 11 (same example, -f net11.0): the framework's own frames come without state machines
// (runtime async), the user's code still with them unless runtime async is on for the project.
const dotnet11H2 = "System.InvalidOperationException: Sequence contains no elements\r\n" +
	"   at System.Linq.ThrowHelper.ThrowNoElementsException()\r\n" +
	"   at System.Linq.Enumerable.First[TSource](IEnumerable`1 source)\r\n" +
	"   at Program.<>c__DisplayClass0_0.<<<Main>$>b__9>d.MoveNext() in /home/dev/shop/api/Program.cs:line 99\r\n" +
	"--- End of stack trace from previous location ---\r\n" +
	"   at Microsoft.AspNetCore.Http.RequestDelegateFactory.ExecuteTaskResult[T](Task`1 task, HttpContext httpContext)\r\n" +
	"   at Microsoft.AspNetCore.Http.RequestDelegateFactory.<>c__DisplayClass103_2.<HandleRequestBodyAndCompileRequestDelegateForJson>b__2(Object target, HttpContext httpContext)\r\n" +
	"   at Microsoft.AspNetCore.Diagnostics.DeveloperExceptionPageMiddlewareImpl.Invoke(HttpContext context)"

// With runtime async on, user frames lose MoveNext too (shape of the framework frame above).
const dotnetRuntimeAsync = "System.NullReferenceException: Object reference not set to an instance of an object.\n" +
	"   at Program.<>c__DisplayClass0_0.<<Main>$>b__7(Dukkan db) in /home/dev/shop/api/Program.cs:line 81\n" +
	"   at Shop.Api.Orders.CreateAsync(Order o) in /home/dev/shop/api/Orders.cs:line 12\n" +
	"   at Microsoft.AspNetCore.Http.RequestDelegateFactory.ExecuteTaskResult[T](Task`1 task, HttpContext httpContext)"

func TestDotnet11Stacks(t *testing.T) {
	var r Resolver
	roots := Roots{AppRoot: "/home/dev/shop/api", RepoRoot: "/home/dev/shop"}
	out, status := r.Resolve(ParseStack(dotnet11H2), roots)
	if status != "tam" || len(out) != 6 || !out[2].InApp || out[2].File != "api/Program.cs" || out[2].Line != 99 {
		t.Fatalf(".NET 11: status %s, frames %+v", status, out)
	}
	if out[4].InApp || out[4].Function != "Microsoft.AspNetCore.Http.RequestDelegateFactory.HandleRequestBodyAndCompileRequestDelegateForJson (lambda)" {
		t.Errorf("runtime-async framework frame = %+v", out[4])
	}

	out, _ = r.Resolve(ParseStack(dotnetRuntimeAsync), roots)
	if len(out) != 3 || out[0].Function != "Program.Main (lambda)" || out[0].Line != 81 ||
		out[1].Function != "Shop.Api.Orders.CreateAsync" || !out[1].InApp || out[2].InApp {
		t.Errorf("runtime async = %+v", out)
	}
	// The same lambda must keep its name whether or not runtime async is on: same issue.
	if dotnetFunction("Program.<>c__DisplayClass0_0.<<Main>$>b__7") != dotnetFunction("Program.<>c__DisplayClass0_0.<<<Main>$>b__7>d.MoveNext") {
		t.Error("runtime async changes the name")
	}
}

func TestDotnetFunctionNames(t *testing.T) {
	cases := map[string]string{
		"Program.<>c__DisplayClass0_0.<<<Main>$>b__7>d.MoveNext": "Program.Main (lambda)",
		"Program.<>c.<<Main>$>b__0_0":                            "Program.Main (lambda)",
		"Shop.Orders.<CreateAsync>d__5.MoveNext":                 "Shop.Orders.CreateAsync",
		"Shop.Orders.Create":                                     "Shop.Orders.Create",
		"System.Linq.Enumerable.First[TSource]":                  "System.Linq.Enumerable.First",
		"Microsoft.AspNetCore.Http.RequestDelegateFactory.<ExecuteTaskOfT>g__ExecuteAwaited|134_0[T]": "Microsoft.AspNetCore.Http.RequestDelegateFactory.ExecuteAwaited",
		"Shop.OrdersController.<>c__DisplayClass3_0.<Place>b__1":                                      "Shop.OrdersController.Place (lambda)",
	}
	for in, want := range cases {
		if got := dotnetFunction(in); got != want {
			t.Errorf("dotnetFunction(%q) = %q, want %q", in, got, want)
		}
	}
	// The issue fingerprint uses the name: renumbered lambdas must not split an issue.
	if dotnetFunction("Program.<>c__DisplayClass0_0.<<<Main>$>b__7>d.MoveNext") !=
		dotnetFunction("Program.<>c__DisplayClass1_0.<<<Main>$>b__12>d.MoveNext") {
		t.Error("lambda ordinals leak into the name")
	}
}

// In a container the running app is in /app, its sources were built in /src.
func TestDotnetContainerPathsAndNoPDB(t *testing.T) {
	stack := "System.NullReferenceException: Object reference not set to an instance of an object.\n" +
		"   at Shop.Api.Orders.Total(Order o) in /src/Shop.Api/Orders.cs:line 17\n" +
		"   at Shop.Api.Orders.<Get>d__2.MoveNext() in /src/Shop.Api/Orders.cs:line 9\n" +
		"   at Other.Lib.Helper.Run() in /_/src/Other.Lib/Helper.cs:line 3\n" +
		"   at Shop.Api.Startup.Configure()\n"
	var r Resolver
	out, status := r.Resolve(ParseStack(stack), Roots{AppRoot: "/app", RepoRoot: "/src"})
	if status != "tam" || len(out) != 4 {
		t.Fatalf("status = %s, frames %+v", status, out)
	}
	if !out[0].InApp || out[0].File != "Shop.Api/Orders.cs" || out[0].Line != 17 {
		t.Errorf("container frame = %+v", out[0])
	}
	if out[1].Function != "Shop.Api.Orders.Get" {
		t.Errorf("async name = %q", out[1].Function)
	}
	if out[2].InApp {
		t.Error("NuGet package frame (/_/ path) marked in-app")
	}
	if out[3].Resolved || out[3].InApp || out[3].File != "" {
		t.Errorf("frame without PDB = %+v", out[3])
	}

	_, status = r.Resolve(ParseStack("System.Exception: x\n   at Shop.Api.Startup.Configure()"), Roots{})
	if status != "yok" {
		t.Errorf("no PDB status = %s", status)
	}
}

func TestRelSlashIgnoresCaseOnlyForDrivePaths(t *testing.T) {
	if rel, ok := relSlash(`C:\Users\Dev\Shop`, "c:/users/dev/shop/Api/X.cs"); !ok || rel != "Api/X.cs" {
		t.Errorf("windows = %q %v", rel, ok)
	}
	if _, ok := relSlash("/src/Shop", "/src/shop/X.cs"); ok {
		t.Error("posix paths compared without case")
	}
	if _, ok := relSlash("/src/Shop", "/src/ShopX/X.cs"); ok {
		t.Error("prefix of a sibling folder accepted")
	}
}

// A Dockerfile that copies backend/ to /src builds with /src/src/App.Api/... paths; neither the
// app root (/app) nor a guessed repo root says that /src is backend/. The app names it with
// LANTHRA_PATH_MAP=/src=backend (lanthra.path_map, docs/07 §6.1 rule 1).
func TestDotnetPathMap(t *testing.T) {
	stack := "System.InvalidOperationException: An exception has been raised.\n" +
		"   at Demo.Infrastructure.Repositories.BranchRepository.GetAsync() in /src/src/Demo.Infrastructure/Repositories/BranchRepository.cs:line 103\n"
	var r Resolver
	roots := Roots{AppRoot: "/app", RepoRoot: "/app/../../..", PathMap: "/src=backend"}
	out, _ := r.Resolve(ParseStack(stack), roots)
	if len(out) != 1 || out[0].File != "backend/src/Demo.Infrastructure/Repositories/BranchRepository.cs" || !out[0].InApp {
		t.Fatalf("frame = %+v", out)
	}

	// Several pairs; the longest matching prefix wins, "." maps to the repo root itself.
	roots.PathMap = "/src=backend; /src/web=frontend/web, /lib=."
	cases := map[string]string{
		"/src/web/Page.cs": "frontend/web/Page.cs",
		"/src/Api/A.cs":    "backend/Api/A.cs",
		"/lib/B.cs":        "B.cs",
	}
	for in, want := range cases {
		if got, ok := mapPath(in, roots.PathMap); !ok || got != want {
			t.Errorf("mapPath(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
	if got, ok := mapPath("/srcx/C.cs", roots.PathMap); ok {
		t.Errorf("a prefix that is not a whole folder matched: %q", got)
	}
}
