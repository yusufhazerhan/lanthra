// A real app and a real receiver on this machine: what leaves the app, and where it goes.
using System.Collections.Concurrent;
using System.Text;
using Microsoft.AspNetCore.Builder;
using Microsoft.AspNetCore.Hosting;
using Microsoft.AspNetCore.Http;
using Microsoft.Extensions.DependencyInjection;
using Microsoft.Extensions.Hosting;
using Microsoft.Extensions.Logging;
using OpenTelemetry;
using OpenTelemetry.Trace;
using Xunit;

namespace Lanthra.AspNetCore.Tests;

public sealed class AppTests
{
    /// <summary>Stands in for a server that takes OTLP; protobuf keeps text readable in the bytes.</summary>
    sealed class Receiver : IAsyncDisposable
    {
        readonly ConcurrentQueue<(string Path, string Key, string Other, string Body)> _got = new();
        readonly WebApplication _app;
        public string Url => _app.Urls.First();
        public string Body => string.Concat(_got.Select(g => g.Body));
        public (string Path, string Key, string Other, string Body)[] Got => [.. _got];

        Receiver(WebApplication app) => _app = app;

        public static async Task<Receiver> Start()
        {
            var app = NewBuilder().Build();
            var r = new Receiver(app);
            app.MapPost("/{**path}", async (HttpContext c) =>
            {
                using var m = new MemoryStream();
                await c.Request.Body.CopyToAsync(m);
                r._got.Enqueue((c.Request.Path, c.Request.Headers["x-lanthra-key"].ToString(),
                    c.Request.Headers["x-other"].ToString(), Encoding.UTF8.GetString(m.ToArray())));
            });
            await app.StartAsync();
            return r;
        }

        public ValueTask DisposeAsync() => _app.DisposeAsync();
    }

    static WebApplicationBuilder NewBuilder()
    {
        var b = WebApplication.CreateBuilder();
        b.WebHost.UseUrls("http://127.0.0.1:0");
        b.Logging.ClearProviders();
        return b;
    }

    /// <summary>Runs the app, asks for each path, and stops it, which sends what is left.</summary>
    static async Task Visit(WebApplicationBuilder b, Action<WebApplication> routes, params string[] paths)
    {
        await using var app = b.Build();
        routes(app);
        await app.StartAsync();
        using var http = new HttpClient { BaseAddress = new Uri(app.Urls.First()) };
        foreach (var p in paths) (await http.GetAsync(p)).Dispose();
        await app.StopAsync();
    }

    static int Count(string text, string part) => text.Split(part).Length - 1;

    [Fact]
    public async Task Sends_requests_with_route_project_and_key()
    {
        await using var lanthra = await Receiver.Start();
        var b = NewBuilder();
        b.AddLanthra("shop", o => (o.Endpoint, o.Key) = (lanthra.Url, "test-key"));
        await Visit(b, app => app.MapGet("/items/{id}", (int id) => id), "/items/5");

        Assert.All(lanthra.Got, g => Assert.Equal(("/v1/traces", "test-key"), (g.Path, g.Key)));
        Assert.Contains("/items/{id}", lanthra.Body);
        Assert.Contains("lanthra.project", lanthra.Body);
        Assert.Contains("shop", lanthra.Body);
        Assert.DoesNotContain("exception.stacktrace", lanthra.Body);
    }

    [Fact]
    public async Task An_uncaught_error_arrives_once_with_its_stack()
    {
        await using var lanthra = await Receiver.Start();
        var b = NewBuilder();
        b.AddLanthra("shop", o => o.Endpoint = lanthra.Url);
        await Visit(b, app => app.MapGet("/boom", string () => throw new InvalidOperationException("uncaught one")), "/boom");

        Assert.Equal(1, Count(lanthra.Body, "exception.stacktrace"));
        Assert.Contains("uncaught one", lanthra.Body);
        Assert.Contains("AppTests.cs", lanthra.Body);
    }

    [Fact]
    public async Task An_error_the_app_answers_itself_arrives_with_its_stack()
    {
        await using var lanthra = await Receiver.Start();
        var b = NewBuilder();
        b.AddLanthra("shop", o => o.Endpoint = lanthra.Url);
        await Visit(b, app =>
        {
            app.Use(async (HttpContext c, RequestDelegate next) =>
            {
                try { await next(c); }
                catch (InvalidOperationException) { c.Response.StatusCode = 500; }
            });
            app.MapGet("/boom", string () => throw new InvalidOperationException("answered one"));
        }, "/boom");

        Assert.Equal(1, Count(lanthra.Body, "exception.stacktrace"));
        Assert.Contains("answered one", lanthra.Body);
    }

    [Fact]
    public async Task An_error_the_app_recovers_from_is_not_reported()
    {
        await using var lanthra = await Receiver.Start();
        var b = NewBuilder();
        b.AddLanthra("shop", o => o.Endpoint = lanthra.Url);
        await Visit(b, app => app.MapGet("/ok", () =>
        {
            try { throw new InvalidOperationException("recovered one"); }
            catch (InvalidOperationException) { return "fine"; }
        }), "/ok");

        Assert.Contains("/ok", lanthra.Body);
        Assert.DoesNotContain("recovered one", lanthra.Body);
    }

    [Fact]
    public async Task Works_next_to_the_apps_own_exporter_without_mixing_keys()
    {
        await using var lanthra = await Receiver.Start();
        await using var other = await Receiver.Start();
        var b = NewBuilder();
        // As .NET Aspire does; a second AddOtlpExporter would throw when the app starts.
        b.Configuration["OTEL_EXPORTER_OTLP_ENDPOINT"] = other.Url;
        b.Configuration["OTEL_EXPORTER_OTLP_PROTOCOL"] = "http/protobuf";
        b.Configuration["OTEL_EXPORTER_OTLP_HEADERS"] = "x-other=other-key";
        b.Services.AddOpenTelemetry().UseOtlpExporter();
        b.AddLanthra("shop", o => (o.Endpoint, o.Key) = (lanthra.Url, "test-key"));
        await Visit(b, app => app.MapGet("/both", () => "ok"), "/both");

        Assert.Contains("/both", lanthra.Body);
        Assert.Contains("/both", other.Body);
        Assert.All(lanthra.Got, g => Assert.Equal(("test-key", ""), (g.Key, g.Other)));
        Assert.All(other.Got, g => Assert.Equal(("", "other-key"), (g.Key, g.Other)));
    }

    [Fact]
    public async Task Adding_it_twice_sends_each_request_once()
    {
        await using var lanthra = await Receiver.Start();
        var b = NewBuilder();
        b.AddLanthra("shop", o => o.Endpoint = lanthra.Url).AddLanthra("shop", o => o.Endpoint = lanthra.Url);
        await Visit(b, app => app.MapGet("/once", () => "ok"), "/once");
        Assert.Single(lanthra.Got);
        Assert.Equal(1, Count(lanthra.Body, "GET /once"));
    }

    [Theory]
    [InlineData("not an address")]
    [InlineData("http://127.0.0.1:1")] // nothing listens there
    public async Task A_wrong_or_silent_server_never_breaks_the_app(string endpoint)
    {
        var b = NewBuilder();
        b.AddLanthra("shop", o => o.Endpoint = endpoint);
        await using var app = b.Build();
        app.MapGet("/", () => "still here");
        await app.StartAsync();
        using var http = new HttpClient();
        Assert.Equal("still here", await http.GetStringAsync(app.Urls.First()));
    }

    [Fact]
    public void Disabled_adds_nothing()
    {
        Environment.SetEnvironmentVariable("LANTHRA_DISABLED", "1");
        try
        {
            var b = NewBuilder();
            var before = b.Services.Count;
            b.AddLanthra("shop");
            Assert.Equal(before, b.Services.Count);
        }
        finally
        {
            Environment.SetEnvironmentVariable("LANTHRA_DISABLED", null);
        }
    }
}
