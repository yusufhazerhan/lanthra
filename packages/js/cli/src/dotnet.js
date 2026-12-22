// ASP.NET Core projects (docs/06): found from the .csproj, set up with the
// Lanthra.AspNetCore package. The CLI never edits C# or project files; it prints the steps instead.
import { readdirSync, readFileSync } from 'node:fs';
import { join, posix } from 'node:path';
import { LANTHRA_VERSION } from './pins.js';

const SKIP = new Set(['bin', 'obj', 'node_modules', '.git', '.vs', '.idea']);

/** The package `init` asks for; its version moves with the CLI's (scripts/release/version.mjs). */
export const DOTNET_PACKAGE = 'Lanthra.AspNetCore';

/** What a set-up from before that package needs (NuGet ids). */
const OTEL_PACKAGES = [
  'OpenTelemetry.Extensions.Hosting',
  'OpenTelemetry.Instrumentation.AspNetCore',
  'OpenTelemetry.Instrumentation.Http',
  'OpenTelemetry.Exporter.OpenTelemetryProtocol',
];

const readText = (path) => {
  try {
    return readFileSync(path, 'utf8');
  } catch {
    return undefined;
  }
};

/**
 * The web project in this folder or up to three levels below (backend/src/App.Api is common).
 * @returns {{ csproj: string, text: string } | undefined} csproj relative to dir, posix
 */
export function findWebProject(dir) {
  const found = [];
  const walk = (rel, depth) => {
    let entries;
    try {
      entries = readdirSync(join(dir, rel), { withFileTypes: true });
    } catch {
      return;
    }
    for (const e of entries) {
      const p = rel ? posix.join(rel, e.name) : e.name;
      if (e.isFile() && e.name.endsWith('.csproj')) {
        const text = readText(join(dir, p)) ?? '';
        if (/Sdk\s*=\s*"Microsoft\.NET\.Sdk\.Web"/.test(text)) found.push({ csproj: p, text });
      } else if (e.isDirectory() && depth < 3 && !SKIP.has(e.name) && !e.name.startsWith('.')) {
        walk(p, depth + 1);
      }
    }
  };
  walk('', 0);
  found.sort((a, b) => a.csproj.split('/').length - b.csproj.split('/').length);
  return found[0];
}

/** A package reference, or a project reference to its source (the example app in this repository). */
const references = (csprojText, id) =>
  new RegExp(
    `Include\\s*=\\s*"(?:[^"]*[\\\\/])?${id.replace(/\./g, '\\.')}(?:\\.csproj)?"`,
    'i',
  ).test(csprojText);

export const embedsPdb = (csprojText) => /<DebugType>\s*embedded\s*<\/DebugType>/i.test(csprojText);

/** Where the web project stands: its Program.cs, and whether Lanthra is in it. */
function setup(info) {
  const program = posix.join(posix.dirname(info.csproj), 'Program.cs');
  const code = readText(join(info.dir, program)) ?? '';
  const csproj = info.csprojText ?? '';
  return {
    program,
    code,
    csproj,
    referenced: references(csproj, DOTNET_PACKAGE),
    called: /\.AddLanthra\s*\(/.test(code),
    // Before the package, init printed an OpenTelemetry block to paste. It keeps working. An OTLP
    // exporter alone is not enough: the app may send to another service.
    pasted: /AddOtlpExporter|UseOtlpExporter/.test(code) && /lanthra/i.test(code),
  };
}

/** The project's .NET version when it is older than the package supports, else undefined. */
function tooOld(csprojText) {
  const targets = /<TargetFrameworks?>([^<]+)</.exec(csprojText)?.[1] ?? '';
  const versions = [...targets.matchAll(/net(?:coreapp)?(\d+)\.\d+/g)].map((m) => Number(m[1]));
  const newest = Math.max(...versions);
  return versions.length && newest < 10 ? newest : undefined;
}
const needsNewer = (v, csproj) =>
  `Lanthra needs .NET 10 or newer and this project uses .NET ${v}, which is out of support. Set <TargetFramework>net10.0</TargetFramework> in ${csproj}, then run npx lanthra init again.`;

const csString = (s) => `"${s.replace(/[\\"]/g, '\\$&')}"`;

/** Steps `lanthra init` shows for a .NET project, as manual plan entries. */
export function dotnetSteps(info, project) {
  const steps = [];
  const s = setup(info);
  const old = tooOld(s.csproj);
  if (old && !s.pasted)
    return [
      {
        action: 'manual',
        path: info.csproj,
        summary: 'move to .NET 10 or newer',
        reason: needsNewer(old, info.csproj),
      },
    ];
  if (s.called || !s.pasted) {
    if (!s.referenced)
      steps.push({
        action: 'manual',
        path: info.csproj,
        summary: 'add the Lanthra package',
        reason: `run:\n     dotnet add ${info.csproj} package ${DOTNET_PACKAGE} --version ${LANTHRA_VERSION}`,
      });
    if (!s.called)
      steps.push({
        action: 'manual',
        path: s.program,
        summary: 'record requests, outgoing calls and errors',
        reason: [
          'add after "var builder = WebApplication.CreateBuilder(args);":',
          `     builder.AddLanthra(${csString(project)});`,
        ].join('\n'),
      });
  }
  if (!embedsPdb(s.csproj)) {
    steps.push({
      action: 'manual',
      path: info.csproj,
      summary: 'file and line in errors',
      reason:
        'add <DebugType>embedded</DebugType> to the first <PropertyGroup>, so release builds keep file and line numbers.',
    });
  }
  return steps;
}

/** Doctor checks that only apply to .NET; same shape as doctor's own. */
export function dotnetChecks(info) {
  const checks = [];
  const add = (id, status, title, detail, fix) => checks.push({ id, status, title, detail, fix });
  const s = setup(info);
  if (s.pasted && !s.called) pastedChecks(s, add);
  else {
    const old = tooOld(s.csproj);
    if (old)
      add(
        'framework',
        'fail',
        `.NET ${old} is too old for Lanthra`,
        'The package supports .NET 10 and newer.',
        needsNewer(old, info.csproj),
      );
    if (s.referenced) add('packages', 'ok', `${DOTNET_PACKAGE} referenced`);
    else
      add(
        'packages',
        'fail',
        `${DOTNET_PACKAGE} is missing`,
        `${info.csproj} does not reference it.`,
        `Run: dotnet add ${info.csproj} package ${DOTNET_PACKAGE} --version ${LANTHRA_VERSION}`,
      );
    if (s.called) add('register', 'ok', `${s.program} sends requests and errors to Lanthra`);
    else
      add(
        'register',
        'fail',
        `${s.program} does not send data to Lanthra`,
        'There is no builder.AddLanthra() call.',
        'Run: npx lanthra init  (it shows the line to add)',
      );
  }

  if (embedsPdb(s.csproj))
    add('pdb', 'ok', 'File and line numbers are kept in builds (embedded PDB)');
  else
    add(
      'pdb',
      'warn',
      'File and line numbers depend on .pdb files being deployed',
      'Without a PDB next to the app, errors show the method name only.',
      `Add <DebugType>embedded</DebugType> to ${info.csproj}`,
    );
  return checks;
}

/** The OpenTelemetry block that init printed before the package: still checked, not recommended. */
function pastedChecks(s, add) {
  const missing = OTEL_PACKAGES.filter((id) => !references(s.csproj, id));
  const replace = `Replace the OpenTelemetry block with the ${DOTNET_PACKAGE} package: https://github.com/yusufhazerhan/lanthra/tree/main/packages/dotnet/Lanthra.AspNetCore`;
  if (missing.length)
    add('packages', 'fail', 'OpenTelemetry packages missing', missing.join(', '), replace);
  else add('packages', 'ok', 'OpenTelemetry packages referenced');

  if (!/RecordException\s*=\s*true/.test(s.code))
    add(
      'register',
      'warn',
      'Errors are not recorded on requests',
      'Without RecordException the issue has no stack trace, so no file and line.',
      replace,
    );
  else if (!s.code.includes('"lanthra.exception"'))
    add(
      'register',
      'warn',
      'Errors your own error handler catches arrive without a stack',
      'A middleware that catches exceptions and answers 500 hides them from RecordException.',
      replace,
    );
  else if (!s.code.includes('x-lanthra-key'))
    add(
      'register',
      'warn',
      'A deployed copy cannot send to a server-mode Lanthra',
      'The OTLP exporter sends no ingest key (x-lanthra-key), so the server refuses the data.',
      replace,
    );
  else add('register', 'ok', `${s.program} sends requests and errors to Lanthra`);
}
