# Küçük Dükkân (.NET)

The example shop on ASP.NET Core (.NET 10 and .NET 11, Minimal API, EF Core with SQLite) with the
same plain-JavaScript page as the Express example. It needs no Docker and no database server: the
SQLite file is created and seeded on first start.

```
dotnet run -f net10.0     # http://localhost:3200, Lanthra at http://localhost:4400
dotnet run -f net11.0     # the same on .NET 11
```

There is no Lanthra package for .NET. `Program.cs` sets up plain OpenTelemetry and sends traces
over OTLP; that block is what `npx lanthra init` prints for any ASP.NET Core project. Two
settings matter for Lanthra:

- `RecordException = true` on the ASP.NET Core instrumentation, so errors carry their stack trace.
- `<DebugType>embedded</DebugType>` in the project file, so the trace has file and line numbers
  in every build.

| Switch | What breaks |
| --- | --- |
| H1 | Product list reads a missing description (NullReferenceException) |
| H2 | Adding a product that does not exist (InvalidOperationException from `First()`) |
| Y1 | Stock is read with one query per product (N+1) |

Turn switches on with the `KD_ANAHTARLAR=H1,Y1` environment variable, or at run time:
`curl -X POST localhost:3200/api/anahtarlar -H 'content-type: application/json' -d '{"Y1":true}'`.

`LANTHRA_ENDPOINT` points the app at another Lanthra server (default `http://localhost:4400`).
