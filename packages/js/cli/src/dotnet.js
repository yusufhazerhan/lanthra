// ASP.NET Core projects (docs/06): found from the .csproj, set up with plain
// OpenTelemetry. The CLI never edits C# or project files; it prints the steps instead.
import { readdirSync, readFileSync } from 'node:fs';
import { join, posix } from 'node:path';

const SKIP = new Set(['bin', 'obj', 'node_modules', '.git', '.vs', '.idea']);

/** OpenTelemetry packages a .NET web app needs (NuGet ids). */
export const DOTNET_PACKAGES = [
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

/** Package ids from the list that the project file does not reference. */
export function missingPackages(csprojText) {
  return DOTNET_PACKAGES.filter(
    (id) => !new RegExp(`Include\\s*=\\s*"${id.replace(/\./g, '\\.')}"`, 'i').test(csprojText),
  );
}

export const embedsPdb = (csprojText) => /<DebugType>\s*embedded\s*<\/DebugType>/i.test(csprojText);

/** C# requires these at the top of the file, before any statement. */
export const PROGRAM_USINGS = [
  'using System.Diagnostics;',
  'using OpenTelemetry.Resources;',
  'using OpenTelemetry.Trace;',
];

const indent = (lines) => lines.map((l) => `     ${l}`).join('\n');

/**
 * The C# to add to Program.cs after the builder is created. `up` is the way from the project folder to the repository root
 * ("" or "../.."), so stack paths become repo-relative (docs/07 §6.1).
 *
 * Apps often catch every exception in their own middleware and answer 500 themselves; RecordException then never fires and the issue arrives without a stack. The
 * FirstChanceException block keeps the last exception thrown during the request on its server
 * span and adds it when the request ends with 4xx or 5xx, unless the span already has one; the
 * server decides which 4xx count (docs/07 §2.2: only data-layer exceptions).
 *
 * Address, ingest key and the off switch come from the environment (LANTHRA_ENDPOINT,
 * LANTHRA_KEY, LANTHRA_DISABLED=1), as with @lanthra/node: a deployed app points at a server-mode
 * Lanthra, which refuses data without the key (x-lanthra-key). `endpoint` is only the
 * local default. LANTHRA_PATH_MAP maps a container's build paths to repo paths (docs/07 §6.1).
 */
export function programSnippet(project, endpoint, up = '') {
  const repoRoot = up
    ? `Path.GetFullPath(Path.Combine(builder.Environment.ContentRootPath, "${up}"))`
    : 'builder.Environment.ContentRootPath';
  const body = [
    'var lanthraEndpoint = (Environment.GetEnvironmentVariable("LANTHRA_ENDPOINT")',
    `    ?? "${endpoint}").TrimEnd('/');`,
    'var lanthraKey = Environment.GetEnvironmentVariable("LANTHRA_KEY");',
    '',
    "// Errors that the app's own middleware catches still reach the request's trace.",
    'AppDomain.CurrentDomain.FirstChanceException += (_, e) =>',
    '{',
    '    var a = Activity.Current;',
    '    while (a is { Kind: not ActivityKind.Server, Parent: not null }) a = a.Parent;',
    '    a?.SetCustomProperty("lanthra.exception", e.Exception);',
    '};',
    '',
    'builder.Services.AddOpenTelemetry()',
    '    .ConfigureResource(r => r',
    `        .AddService("${project}")`,
    '        .AddAttributes(new Dictionary<string, object>',
    '        {',
    `            ["lanthra.project"] = "${project}",`,
    '            ["lanthra.app_root"] = builder.Environment.ContentRootPath,',
    `            ["lanthra.repo_root"] = ${repoRoot},`,
    "            // In a container: where the build's source folder sits in the repo (/src=backend).",
    '            ["lanthra.path_map"] = Environment.GetEnvironmentVariable("LANTHRA_PATH_MAP") ?? "",',
    '        }))',
    '    .WithTracing(t => t',
    '        .AddAspNetCoreInstrumentation(o =>',
    '        {',
    '            o.RecordException = true;',
    '            o.EnrichWithHttpResponse = (activity, response) =>',
    '            {',
    '                if (response.StatusCode >= 400',
    '                    && activity.GetCustomProperty("lanthra.exception") is Exception ex',
    '                    && !activity.Events.Any(ev => ev.Name == "exception"))',
    '                    activity.AddException(ex);',
    '            };',
    '        })',
    '        .AddHttpClientInstrumentation()',
    '        .AddOtlpExporter(o =>',
    '        {',
    '            o.Endpoint = new Uri(lanthraEndpoint + "/v1/traces");',
    '            o.Protocol = OpenTelemetry.Exporter.OtlpExportProtocol.HttpProtobuf;',
    '            if (!string.IsNullOrEmpty(lanthraKey)) o.Headers = "x-lanthra-key=" + lanthraKey;',
    '        }));',
  ];
  return [
    '// Lanthra: LANTHRA_DISABLED=1 turns it off without a code change.',
    'if (Environment.GetEnvironmentVariable("LANTHRA_DISABLED") != "1")',
    '{',
    ...body.map((l) => (l ? `    ${l}` : l)),
    '}',
  ].join('\n');
}

/** Steps `lanthra init` shows for a .NET project, as manual plan entries. */
export function dotnetSteps(info, project, endpoint) {
  const steps = [];
  const missing = missingPackages(info.csprojText ?? '');
  if (missing.length) {
    steps.push({
      action: 'manual',
      path: info.csproj,
      summary: 'add the OpenTelemetry packages',
      reason: `run:\n${indent(missing.map((id) => `dotnet add ${info.csproj} package ${id}`))}`,
    });
  }
  const projectDir = posix.dirname(info.csproj);
  const up = projectDir === '.' ? '' : projectDir.replace(/[^/]+/g, '..');
  const program = posix.join(projectDir, 'Program.cs');
  const code = readText(join(info.dir, program)) ?? '';
  if (!/AddOtlpExporter|UseOtlpExporter/.test(code)) {
    steps.push({
      action: 'manual',
      path: program,
      summary: 'record requests, data calls and errors',
      reason: [
        'add at the top of the file:',
        indent(PROGRAM_USINGS),
        '   and after "var builder = WebApplication.CreateBuilder(args);":',
        indent(programSnippet(project, endpoint, up).split('\n')),
      ].join('\n'),
    });
  }
  if (!embedsPdb(info.csprojText ?? '')) {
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
  const missing = missingPackages(info.csprojText ?? '');
  if (missing.length)
    add(
      'packages',
      'fail',
      'OpenTelemetry packages missing',
      missing.join(', '),
      'Run: npx lanthra init  (it lists the dotnet add package commands)',
    );
  else add('packages', 'ok', 'OpenTelemetry packages referenced');

  const program = posix.join(posix.dirname(info.csproj), 'Program.cs');
  const code = readText(join(info.dir, program)) ?? '';
  if (!/AddOtlpExporter|UseOtlpExporter/.test(code))
    add(
      'register',
      'fail',
      `${program} does not send data to Lanthra`,
      'No OTLP exporter is configured.',
      'Run: npx lanthra init  (it shows the code to add)',
    );
  else if (!/RecordException\s*=\s*true/.test(code))
    add(
      'register',
      'warn',
      'Errors are not recorded on requests',
      'Without RecordException the issue has no stack trace, so no file and line.',
      'Use AddAspNetCoreInstrumentation(o => o.RecordException = true)',
    );
  else if (!code.includes('"lanthra.exception"'))
    add(
      'register',
      'warn',
      'Errors your own error handler catches arrive without a stack',
      'A middleware that catches exceptions and answers 500 hides them from RecordException.',
      'Run: npx lanthra init  (it shows the FirstChanceException block to add)',
    );
  else if (!code.includes('x-lanthra-key'))
    add(
      'register',
      'warn',
      'A deployed copy cannot send to a server-mode Lanthra',
      'The OTLP exporter sends no ingest key (x-lanthra-key), so the server refuses the data.',
      'Run: npx lanthra init  (the block reads LANTHRA_ENDPOINT and LANTHRA_KEY)',
    );
  else add('register', 'ok', `${program} sends requests and errors to Lanthra`);

  if (embedsPdb(info.csprojText ?? ''))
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
