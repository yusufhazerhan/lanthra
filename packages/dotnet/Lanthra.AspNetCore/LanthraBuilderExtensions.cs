// builder.AddLanthra(): OpenTelemetry for ASP.NET Core, set up for Lanthra. Never throws into the app.
using Lanthra.AspNetCore;
using Microsoft.Extensions.DependencyInjection;
using Microsoft.Extensions.DependencyInjection.Extensions;
using OpenTelemetry;
using OpenTelemetry.Exporter;
using OpenTelemetry.Resources;
using OpenTelemetry.Trace;

// The builder's own namespace: Program.cs has it already, so no using line is needed.
namespace Microsoft.Extensions.Hosting;

/// <summary>Adds Lanthra to an ASP.NET Core app.</summary>
public static class LanthraBuilderExtensions
{
    sealed class Added;

    /// <summary>
    /// Records requests, outgoing HTTP calls and errors, and sends them to Lanthra.
    /// LANTHRA_DISABLED=1 turns it off without a code change.
    /// </summary>
    /// <param name="builder">The app's builder.</param>
    /// <param name="project">Project id, as in lanthra.config.json.</param>
    /// <param name="configure">Other settings; see <see cref="LanthraOptions"/>.</param>
    public static TBuilder AddLanthra<TBuilder>(
        this TBuilder builder, string? project = null, Action<LanthraOptions>? configure = null)
        where TBuilder : IHostApplicationBuilder
    {
        if (Environment.GetEnvironmentVariable("LANTHRA_DISABLED") == "1") return builder;
        if (builder.Services.Any(s => s.ServiceType == typeof(Added))) return builder;

        var options = new LanthraOptions { Project = project };
        configure?.Invoke(options);
        LanthraSettings settings;
        try
        {
            settings = LanthraSettings.Resolve(
                options,
                builder.Environment.ApplicationName,
                builder.Environment.ContentRootPath,
                builder.Environment.IsProduction(),
                Environment.GetEnvironmentVariable);
        }
        catch (Exception e)
        {
            // Such as an address that is not a URL. Say so once; the app runs without Lanthra.
            Console.Error.WriteLine($"Lanthra is off: {e.Message}");
            return builder;
        }

        builder.Services.TryAddSingleton<Added>();
        RequestErrors.Listen();
        builder.Services.AddOpenTelemetry()
            .ConfigureResource(r => r.AddService(settings.Service).AddAttributes(settings.Attributes))
            .WithTracing(t =>
            {
                if (settings.SampleRate < 1)
                    t.SetSampler(new ParentBasedSampler(new TraceIdRatioBasedSampler(settings.SampleRate)));
                t.AddAspNetCoreInstrumentation(o => o.RecordException = true)
                    .AddHttpClientInstrumentation()
                    .AddProcessor(new RequestErrors())
                    .AddProcessor(_ => new BatchActivityExportProcessor(Exporter(settings)));
            });
        return builder;
    }

    /// <summary>
    /// Lanthra's own exporter. AddOtlpExporter would share its options with an exporter the app
    /// already has, and it throws next to UseOtlpExporter (.NET Aspire).
    /// </summary>
    static OtlpTraceExporter Exporter(LanthraSettings s) => new(new OtlpExporterOptions
    {
        Endpoint = s.TracesUrl,
        Protocol = OtlpExportProtocol.HttpProtobuf,
        // Always set: the default comes from OTEL_EXPORTER_OTLP_HEADERS, another service's key.
        Headers = string.IsNullOrEmpty(s.Key) ? "" : $"x-lanthra-key={s.Key}",
    });
}
