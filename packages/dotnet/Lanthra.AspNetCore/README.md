# Lanthra.AspNetCore

[Lanthra](https://github.com/yusufhazerhan/lanthra) for ASP.NET Core (.NET 10 and .NET 11): incoming
requests with their route, outgoing HTTP calls and errors, including those your own error handler
catches.

```
dotnet add package Lanthra.AspNetCore
```

```csharp
var builder = WebApplication.CreateBuilder(args);
builder.AddLanthra("my-app");
```

Then run `npx lanthra dev` and use your app; the panel is at http://localhost:4400.
`npx lanthra init` prints these steps with your project's name, and connects your coding agent.

## File and line in errors

Add `<DebugType>embedded</DebugType>` to your project file, so every build keeps them.

## Database calls

Entity Framework Core queries need one more package, which has only preview versions for now:

```
dotnet add package OpenTelemetry.Instrumentation.EntityFrameworkCore --prerelease
```

```csharp
using OpenTelemetry.Trace;

builder.Services.AddOpenTelemetry().WithTracing(t => t.AddEntityFrameworkCoreInstrumentation());
```

## Settings

Set them in code (`builder.AddLanthra("my-app", o => o.SampleRate = 0.1)`) or in the environment:

| Variable | Default |
| --- | --- |
| `LANTHRA_PROJECT` | `lanthra.config.json`, else the app's name |
| `LANTHRA_SERVICE` | the project |
| `LANTHRA_ENDPOINT` | `lanthra.config.json`, else `http://localhost:4400` |
| `LANTHRA_KEY` | none; a Lanthra in server mode needs one |
| `LANTHRA_ENV` | `canli` (live) in Production when Lanthra is on another machine, else `yerel` (local) |
| `LANTHRA_SAMPLE_RATE` | `1` (every request) |
| `LANTHRA_RELEASE` | the commit Railway or Dokploy reports |
| `LANTHRA_PATH_MAP` | none; in a container, where the build folder sits in your repository (`/src=backend`) |
| `LANTHRA_DISABLED` | `1` turns Lanthra off |

Lanthra uses OpenTelemetry. If your app already does, both keep working and your own exporter keeps its
address and headers; the service name and `lanthra.*` attributes also appear in your own data.

License: Apache-2.0
