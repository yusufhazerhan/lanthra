// Turns code, environment, lanthra.config.json and defaults into the values Lanthra is set up with.
using System.Diagnostics;
using System.Globalization;
using System.Reflection;
using System.Text.Json;

namespace Lanthra.AspNetCore;

internal sealed record LanthraSettings(
    string Service, Uri TracesUrl, string? Key, double SampleRate, Dictionary<string, object> Attributes)
{
    public static LanthraSettings Resolve(
        LanthraOptions o, string appName, string appRoot, bool production, Func<string, string?> variable)
    {
        string? Env(string name) => variable(name) is { Length: > 0 } v ? v : null;

        var repoRoot = FindUp(appRoot, d => Path.Exists(Path.Combine(d, ".git")));
        var (fileProject, fileEndpoint) = ReadConfig(appRoot, repoRoot);
        var endpoint = new Uri(
            (o.Endpoint ?? Env("LANTHRA_ENDPOINT") ?? fileEndpoint ?? "http://localhost:4400").TrimEnd('/') + "/v1/traces");
        var project = o.Project ?? Env("LANTHRA_PROJECT") ?? fileProject ?? appName.ToLowerInvariant();
        var rate = o.SampleRate
            ?? (double.TryParse(Env("LANTHRA_SAMPLE_RATE"), CultureInfo.InvariantCulture, out var r) ? r : 1);
        if (rate is not (> 0 and < 1)) rate = 1;

        var attributes = new Dictionary<string, object>
        {
            ["lanthra.project"] = project,
            // ASP.NET Core calls itself Production when nothing says otherwise, so an app started
            // by hand next to a local Lanthra is not "live"; one that sends elsewhere is.
            ["lanthra.env"] = Env("LANTHRA_ENV") ?? (production && !endpoint.IsLoopback ? "canli" : "yerel"),
            ["lanthra.stack"] = "aspnet",
            ["lanthra.pkg.version"] = PackageVersion,
            // Where the sources live, so stack paths become repo-relative (docs/07 §6.1).
            ["lanthra.app_root"] = appRoot,
            ["lanthra.repo_root"] = repoRoot ?? appRoot,
        };
        void Add(string name, string? value)
        {
            if (!string.IsNullOrEmpty(value)) attributes[name] = value;
        }
        // In a container: where the build's source folder sits in the repo (/src=backend).
        Add("lanthra.path_map", Env("LANTHRA_PATH_MAP"));
        Add("lanthra.release",
            o.Release ?? Env("LANTHRA_RELEASE") ?? Env("RAILWAY_GIT_COMMIT_SHA") ?? Env("DOKPLOY_COMMIT_HASH"));
        Add("lanthra.commit", repoRoot is null ? null : Commit(repoRoot));
        if (rate < 1) Add("lanthra.sample_rate", rate.ToString(CultureInfo.InvariantCulture));

        return new(o.Service ?? Env("LANTHRA_SERVICE") ?? project, endpoint, o.Key ?? Env("LANTHRA_KEY"), rate, attributes);
    }

    static string PackageVersion =>
        typeof(LanthraSettings).Assembly.GetCustomAttribute<AssemblyInformationalVersionAttribute>()
            ?.InformationalVersion.Split('+')[0] ?? "";

    static string? FindUp(string from, Func<string, bool> found)
    {
        for (var d = new DirectoryInfo(from); d is not null; d = d.Parent)
        {
            if (found(d.FullName)) return d.FullName;
        }
        return null;
    }

    /// <summary>
    /// The file `lanthra init` writes. It sits where init ran, often above the web project
    /// (repo root for src/Shop.Api), and is never looked for outside the repository.
    /// </summary>
    static (string? Project, string? Endpoint) ReadConfig(string appRoot, string? repoRoot)
    {
        try
        {
            var dir = FindUp(appRoot, d => d == repoRoot || File.Exists(Path.Combine(d, "lanthra.config.json")));
            var path = Path.Combine(repoRoot is null ? appRoot : dir ?? appRoot, "lanthra.config.json");
            if (!File.Exists(path)) return default;
            using var json = JsonDocument.Parse(File.ReadAllText(path));
            string? Text(string name) =>
                json.RootElement.TryGetProperty(name, out var v) && v.ValueKind == JsonValueKind.String ? v.GetString() : null;
            return (Text("project"), Text("endpoint"));
        }
        catch (Exception)
        {
            return default; // unreadable file: the defaults still work
        }
    }

    static string? Commit(string repoRoot)
    {
        try
        {
            using var git = Process.Start(new ProcessStartInfo("git", ["rev-parse", "HEAD"])
            {
                WorkingDirectory = repoRoot,
                RedirectStandardOutput = true,
                RedirectStandardError = true,
                CreateNoWindow = true,
            });
            if (git is null) return null;
            if (!git.WaitForExit(2000))
            {
                git.Kill();
                return null;
            }
            return git.ExitCode == 0 ? git.StandardOutput.ReadToEnd().Trim() : null;
        }
        catch (Exception)
        {
            return null; // git is not installed
        }
    }
}
