// What an app can set in code. Everything here has a default, so AddLanthra() alone is enough.
namespace Lanthra.AspNetCore;

/// <summary>Settings for <c>builder.AddLanthra()</c>. A value set here wins over the environment.</summary>
public sealed class LanthraOptions
{
    /// <summary>Project id. Default: LANTHRA_PROJECT, else lanthra.config.json, else the app's name.</summary>
    public string? Project { get; set; }

    /// <summary>Service name. Default: LANTHRA_SERVICE, else the project id.</summary>
    public string? Service { get; set; }

    /// <summary>Lanthra server. Default: LANTHRA_ENDPOINT, else lanthra.config.json, else http://localhost:4400.</summary>
    public string? Endpoint { get; set; }

    /// <summary>Secret ingest key for a server-mode Lanthra. Default: LANTHRA_KEY.</summary>
    public string? Key { get; set; }

    /// <summary>Share of requests to record, between 0 and 1. Default: LANTHRA_SAMPLE_RATE, else 1.</summary>
    public double? SampleRate { get; set; }

    /// <summary>Deployed version. Default: LANTHRA_RELEASE, else the commit the host reports.</summary>
    public string? Release { get; set; }
}
