# Küçük Dükkân (.NET)

The example shop on ASP.NET Core (.NET 10 and .NET 11, Minimal API, EF Core with SQLite) with the
same plain-JavaScript page as the Express example. It needs no Docker and no database server: the
SQLite file is created and seeded on first start.

```
dotnet run -f net10.0     # http://localhost:3200, Lanthra at http://localhost:4400
dotnet run -f net11.0     # the same on .NET 11
```

`Program.cs` adds Lanthra with one line, `builder.AddLanthra("kucuk-dukkan-dotnet")`, from the
[Lanthra.AspNetCore](../../packages/dotnet/Lanthra.AspNetCore/README.md) package; the example uses its
source in this repository. Two more things are worth copying:

- `AddEntityFrameworkCoreInstrumentation()` records the database queries.
- `<DebugType>embedded</DebugType>` in the project file, so errors have file and line numbers in
  every build.

| Switch | What breaks |
| --- | --- |
| H1 | Product list reads a missing description (NullReferenceException) |
| H2 | Adding a product that does not exist (InvalidOperationException from `First()`) |
| Y1 | Stock is read with one query per product (N+1) |

Turn switches on with the `KD_SWITCHES=H1,Y1` environment variable, or at run time:
`curl -X POST localhost:3200/api/switches -H 'content-type: application/json' -d '{"Y1":true}'`.

`LANTHRA_ENDPOINT` points the app at another Lanthra server (default `http://localhost:4400`).
