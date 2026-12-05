// ASP.NET Core detection, init plan and doctor checks (docs/06).
import assert from 'node:assert/strict';
import { mkdirSync, mkdtempSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { test } from 'node:test';
import { detect } from './detect.js';
import { dotnetChecks, findWebProject, PROGRAM_USINGS, programSnippet } from './dotnet.js';
import { formatPlan, plan } from './init.js';

const WEB =
  '<Project Sdk="Microsoft.NET.Sdk.Web">\n  <PropertyGroup>\n  </PropertyGroup>\n</Project>\n';
const LIB = '<Project Sdk="Microsoft.NET.Sdk">\n</Project>\n';

function solution() {
  const dir = mkdtempSync(join(tmpdir(), 'lanthra-dotnet-'));
  mkdirSync(join(dir, 'src', 'Shop.Api', 'bin'), { recursive: true });
  mkdirSync(join(dir, 'src', 'Shop.Core'), { recursive: true });
  writeFileSync(join(dir, 'Shop.sln'), '');
  writeFileSync(join(dir, 'src', 'Shop.Core', 'Shop.Core.csproj'), LIB);
  writeFileSync(join(dir, 'src', 'Shop.Api', 'Shop.Api.csproj'), WEB);
  writeFileSync(join(dir, 'src', 'Shop.Api', 'bin', 'Old.csproj'), WEB);
  writeFileSync(
    join(dir, 'src', 'Shop.Api', 'Program.cs'),
    'var builder = WebApplication.CreateBuilder(args);\nvar app = builder.Build();\napp.Run();\n',
  );
  return dir;
}

test('finds the web project in a solution folder, not the library or bin', () => {
  const dir = solution();
  assert.equal(findWebProject(dir)?.csproj, 'src/Shop.Api/Shop.Api.csproj');
  const info = detect(dir);
  assert.equal(info.stack, 'dotnet');
  assert.equal(info.project, 'shop.api');
  assert.deepEqual(info.problems, []);
});

test('a package.json in the same folder wins over a .csproj', () => {
  const dir = solution();
  writeFileSync(join(dir, 'package.json'), JSON.stringify({ name: 'site', dependencies: {} }));
  assert.notEqual(detect(dir).stack, 'dotnet');
});

test('init plans agent files and prints the .NET steps without touching C#', () => {
  const dir = solution();
  const p = plan(dir, { project: 'shop' });
  assert.equal(p.ok, true);
  assert.ok(!p.changes.some((c) => c.action === 'install'), 'no npm install in a .NET project');
  const written = p.changes.filter((c) => c.action === 'create' || c.action === 'patch');
  assert.ok(
    written.every((c) => !/\.(cs|csproj)$/.test(c.path)),
    'never writes C# or project files',
  );
  assert.ok(written.some((c) => c.path === '.mcp.json'));
  const manual = p.changes.filter((c) => c.action === 'manual').map((c) => c.path);
  assert.deepEqual(manual, [
    'src/Shop.Api/Shop.Api.csproj',
    'src/Shop.Api/Program.cs',
    'src/Shop.Api/Shop.Api.csproj',
  ]);
  const text = formatPlan(p);
  assert.match(text, /ASP\.NET Core, src\/Shop\.Api\/Shop\.Api\.csproj/);
  assert.match(
    text,
    /dotnet add src\/Shop\.Api\/Shop\.Api\.csproj package OpenTelemetry\.Exporter\.OpenTelemetryProtocol/,
  );
  assert.match(text, /RecordException = true/);
  // C# needs usings before any statement, so they come first and apart from the snippet.
  const usings = text.indexOf('using OpenTelemetry.Trace;');
  const after = text.indexOf('var builder = WebApplication.CreateBuilder(args);');
  assert.ok(usings > 0 && usings < after, 'usings are shown before the builder line');
  assert.match(text, /FirstChanceException/);
});

test('finds the web project three folders down (backend/src/App.Api)', () => {
  const dir = mkdtempSync(join(tmpdir(), 'lanthra-dotnet-'));
  mkdirSync(join(dir, 'backend', 'src', 'Demo.Api'), { recursive: true });
  writeFileSync(join(dir, 'backend', 'src', 'Demo.Api', 'Demo.Api.csproj'), WEB);
  assert.equal(findWebProject(dir)?.csproj, 'backend/src/Demo.Api/Demo.Api.csproj');
  assert.equal(detect(dir).stack, 'dotnet');
});

test('the snippet points the repo root two folders up from src/Api', () => {
  const s = programSnippet('shop', 'http://localhost:4400', '../..');
  assert.match(
    s,
    /"lanthra\.repo_root"\] = Path\.GetFullPath\(Path\.Combine\(builder\.Environment\.ContentRootPath, "\.\.\/\.\."\)\)/,
  );
  // Deployed apps point at a server-mode Lanthra: address and key from the environment,
  // the local server only as the default, and an off switch.
  assert.match(s, /GetEnvironmentVariable\("LANTHRA_ENDPOINT"\)\s*\?\? "http:\/\/localhost:4400"/);
  assert.match(s, /o\.Headers = "x-lanthra-key=" \+ lanthraKey/);
  assert.match(s, /^if \(Environment\.GetEnvironmentVariable\("LANTHRA_DISABLED"\) != "1"\)\n\{/m);
  assert.ok(s.trimEnd().endsWith('}'), 'the whole block sits inside the off switch');
  // In a container the build paths (/src/...) are not repo paths; the app names the mapping.
  assert.ok(
    s.includes(
      '["lanthra.path_map"] = Environment.GetEnvironmentVariable("LANTHRA_PATH_MAP") ?? ""',
    ),
    'the snippet sends LANTHRA_PATH_MAP',
  );
});

test('doctor: missing packages fail, a full setup passes', () => {
  const dir = solution();
  const bare = dotnetChecks(detect(dir));
  assert.equal(bare.find((c) => c.id === 'packages')?.status, 'fail');
  assert.equal(bare.find((c) => c.id === 'register')?.status, 'fail');
  assert.equal(bare.find((c) => c.id === 'pdb')?.status, 'warn');

  const api = join(dir, 'src', 'Shop.Api');
  writeFileSync(
    join(api, 'Shop.Api.csproj'),
    `<Project Sdk="Microsoft.NET.Sdk.Web">
  <PropertyGroup><DebugType>embedded</DebugType></PropertyGroup>
  <ItemGroup>
    <PackageReference Include="OpenTelemetry.Extensions.Hosting" Version="1.21.0" />
    <PackageReference Include="OpenTelemetry.Instrumentation.AspNetCore" Version="1.21.0" />
    <PackageReference Include="OpenTelemetry.Instrumentation.Http" Version="1.21.0" />
    <PackageReference Include="OpenTelemetry.Exporter.OpenTelemetryProtocol" Version="1.21.0" />
  </ItemGroup>
</Project>`,
  );
  const program = join(api, 'Program.cs');
  const snippet = programSnippet('shop', 'http://localhost:4400', '../..');
  writeFileSync(program, snippet.replaceAll('x-lanthra-key', 'x-other'));
  const noKey = dotnetChecks(detect(dir)).find((c) => c.id === 'register');
  assert.equal(noKey?.status, 'warn', 'a setup without the ingest key warns');

  writeFileSync(program, snippet.replaceAll('"lanthra.exception"', '"other"'));
  const noHook = dotnetChecks(detect(dir)).find((c) => c.id === 'register');
  assert.equal(noHook?.status, 'warn', 'a setup without the FirstChanceException block warns');

  writeFileSync(program, [...PROGRAM_USINGS, snippet].join('\n'));
  const full = dotnetChecks(detect(dir));
  assert.deepEqual(
    full.map((c) => c.status),
    ['ok', 'ok', 'ok'],
    JSON.stringify(full),
  );
});
