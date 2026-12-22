// ASP.NET Core detection, init plan and doctor checks (docs/06).
import assert from 'node:assert/strict';
import { mkdirSync, mkdtempSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { test } from 'node:test';
import { detect } from './detect.js';
import { dotnetChecks, dotnetSteps, findWebProject } from './dotnet.js';
import { formatPlan, plan } from './init.js';
import { LANTHRA_VERSION } from './pins.js';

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
  assert.ok(
    text.includes(
      `dotnet add src/Shop.Api/Shop.Api.csproj package Lanthra.AspNetCore --version ${LANTHRA_VERSION}`,
    ),
  );
  assert.ok(text.includes('builder.AddLanthra("shop");'));
});

test('finds the web project three folders down (backend/src/App.Api)', () => {
  const dir = mkdtempSync(join(tmpdir(), 'lanthra-dotnet-'));
  mkdirSync(join(dir, 'backend', 'src', 'Demo.Api'), { recursive: true });
  writeFileSync(join(dir, 'backend', 'src', 'Demo.Api', 'Demo.Api.csproj'), WEB);
  assert.equal(findWebProject(dir)?.csproj, 'backend/src/Demo.Api/Demo.Api.csproj');
  assert.equal(detect(dir).stack, 'dotnet');
});

const API = 'src/Shop.Api';
const reference = (id) => `<PackageReference Include="${id}" Version="1.0.0" />`;
function write(dir, { packages = [], program }) {
  writeFileSync(
    join(dir, API, 'Shop.Api.csproj'),
    `<Project Sdk="Microsoft.NET.Sdk.Web">
  <PropertyGroup><DebugType>embedded</DebugType></PropertyGroup>
  <ItemGroup>${packages.map(reference).join('')}</ItemGroup>
</Project>`,
  );
  writeFileSync(join(dir, API, 'Program.cs'), program);
}
const statuses = (dir) => dotnetChecks(detect(dir)).map((c) => c.status);

test('doctor: nothing set up fails, package and call pass', () => {
  const dir = solution();
  assert.deepEqual(statuses(dir), ['fail', 'fail', 'warn']);

  const program = 'builder.AddLanthra("shop");';
  write(dir, { program });
  assert.deepEqual(statuses(dir), ['fail', 'ok', 'ok'], 'the call without the package');

  write(dir, { packages: ['Lanthra.AspNetCore'], program: '' });
  assert.deepEqual(statuses(dir), ['ok', 'fail', 'ok'], 'the package without the call');

  write(dir, { packages: ['Lanthra.AspNetCore'], program });
  assert.deepEqual(statuses(dir), ['ok', 'ok', 'ok']);
  assert.deepEqual(dotnetSteps(detect(dir), 'shop'), []);
});

test('an app that sends OpenTelemetry elsewhere still gets the Lanthra steps', () => {
  const dir = solution();
  write(dir, { program: 'builder.Services.AddOpenTelemetry().UseOtlpExporter();' });
  assert.equal(dotnetSteps(detect(dir), 'shop').length, 2);
  assert.deepEqual(statuses(dir), ['fail', 'fail', 'ok']);
});

test('the OpenTelemetry block that older versions printed keeps passing', () => {
  const dir = solution();
  const packages = [
    'OpenTelemetry.Extensions.Hosting',
    'OpenTelemetry.Instrumentation.AspNetCore',
    'OpenTelemetry.Instrumentation.Http',
    'OpenTelemetry.Exporter.OpenTelemetryProtocol',
  ];
  const program = [
    'a?.SetCustomProperty("lanthra.exception", e.Exception);',
    'o.RecordException = true;',
    '.AddOtlpExporter(o => o.Headers = "x-lanthra-key=" + lanthraKey);',
  ].join('\n');
  write(dir, { packages, program });
  assert.deepEqual(statuses(dir), ['ok', 'ok', 'ok']);
  assert.deepEqual(dotnetSteps(detect(dir), 'shop'), [], 'init adds nothing on top');

  for (const part of ['"lanthra.exception"', 'x-lanthra-key', 'RecordException']) {
    write(dir, { packages, program: program.replace(part, 'other') });
    assert.deepEqual(statuses(dir), ['ok', 'warn', 'ok'], `without ${part}`);
  }
});

test('a project on .NET 8 or 9 is told to move first, not given a package that cannot install', () => {
  const dir = solution();
  const csproj = join(dir, API, 'Shop.Api.csproj');
  const target = (t) =>
    writeFileSync(csproj, WEB.replace('<PropertyGroup>', `<PropertyGroup>${t}`));
  target('<TargetFramework>net8.0</TargetFramework>');
  const steps = dotnetSteps(detect(dir), 'shop');
  assert.equal(steps.length, 1);
  assert.match(steps[0].reason, /needs \.NET 10 or newer and this project uses \.NET 8/);
  assert.equal(dotnetChecks(detect(dir))[0].id, 'framework');

  for (const t of ['net10.0', 'net11.0', 'net8.0;net10.0']) {
    target(`<TargetFrameworks>${t}</TargetFrameworks>`);
    assert.equal(dotnetSteps(detect(dir), 'shop').length, 3, t);
  }
});
