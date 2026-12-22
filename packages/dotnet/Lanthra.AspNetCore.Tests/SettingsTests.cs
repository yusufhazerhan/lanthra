// Where each setting comes from, and in which order.
using Xunit;

namespace Lanthra.AspNetCore.Tests;

public sealed class SettingsTests : IDisposable
{
    readonly string _repo = Directory.CreateTempSubdirectory("lanthra-").FullName;
    readonly Dictionary<string, string> _env = [];

    public void Dispose() => Directory.Delete(_repo, true);

    LanthraSettings Resolve(LanthraOptions? o = null, bool production = false, string app = "")
    {
        var root = Directory.CreateDirectory(Path.Combine(_repo, app)).FullName;
        return LanthraSettings.Resolve(o ?? new(), "Shop.Api", root, production, _env.GetValueOrDefault);
    }

    void Config(string text, string folder = "") =>
        File.WriteAllText(Path.Combine(Directory.CreateDirectory(Path.Combine(_repo, folder)).FullName, "lanthra.config.json"), text);

    [Fact]
    public void Defaults_send_to_the_local_server_under_the_apps_name()
    {
        var s = Resolve();
        Assert.Equal("http://localhost:4400/v1/traces", s.TracesUrl.ToString());
        Assert.Equal("shop.api", s.Attributes["lanthra.project"]);
        Assert.Equal("shop.api", s.Service);
        Assert.Null(s.Key);
        Assert.Equal(1, s.SampleRate);
        Assert.Equal("aspnet", s.Attributes["lanthra.stack"]);
        Assert.False(s.Attributes.ContainsKey("lanthra.path_map"));
    }

    [Fact]
    public void Code_wins_over_environment_over_config_file()
    {
        Config("""{ "project": "from-file", "endpoint": "http://file:1/" }""");
        Assert.Equal("from-file", Resolve().Attributes["lanthra.project"]);
        Assert.Equal("http://file:1/v1/traces", Resolve().TracesUrl.ToString());

        _env["LANTHRA_PROJECT"] = "from-env";
        _env["LANTHRA_ENDPOINT"] = "http://env:2";
        Assert.Equal("from-env", Resolve().Attributes["lanthra.project"]);
        Assert.Equal("http://env:2/v1/traces", Resolve().TracesUrl.ToString());

        var s = Resolve(new() { Project = "from-code", Endpoint = "http://code:3" });
        Assert.Equal("from-code", s.Attributes["lanthra.project"]);
        Assert.Equal("http://code:3/v1/traces", s.TracesUrl.ToString());
    }

    [Fact]
    public void Finds_the_repository_and_the_config_file_above_the_web_project()
    {
        Directory.CreateDirectory(Path.Combine(_repo, ".git"));
        Config("""{ "project": "shop" }""");
        var s = Resolve(app: "src/Shop.Api");
        Assert.Equal("shop", s.Attributes["lanthra.project"]);
        Assert.Equal(_repo, s.Attributes["lanthra.repo_root"]);
        Assert.Equal(Path.GetFullPath(Path.Combine(_repo, "src/Shop.Api")), s.Attributes["lanthra.app_root"]);
    }

    [Fact]
    public void Ignores_a_config_file_outside_the_repository()
    {
        Config("""{ "project": "someone-else" }""");
        Directory.CreateDirectory(Path.Combine(_repo, "mine", ".git"));
        Assert.Equal("shop.api", Resolve(app: "mine/api").Attributes["lanthra.project"]);
        Assert.Equal("shop.api", Resolve(app: "no-git").Attributes["lanthra.project"]);
    }

    [Theory]
    [InlineData("not json")]
    [InlineData("[]")]
    [InlineData("""{ "project": 5 }""")]
    public void A_broken_config_file_does_not_stop_the_app(string text)
    {
        Config(text);
        Assert.Equal("shop.api", Resolve().Attributes["lanthra.project"]);
    }

    [Fact]
    public void Live_only_in_production_and_when_sending_to_another_machine()
    {
        Assert.Equal("yerel", Resolve(production: true).Attributes["lanthra.env"]);
        _env["LANTHRA_ENDPOINT"] = "https://lanthra.example.com";
        Assert.Equal("canli", Resolve(production: true).Attributes["lanthra.env"]);
        Assert.Equal("yerel", Resolve(production: false).Attributes["lanthra.env"]);
        _env["LANTHRA_ENV"] = "test";
        Assert.Equal("test", Resolve(production: true).Attributes["lanthra.env"]);
    }

    [Theory]
    [InlineData("0.25", 0.25)]
    [InlineData("0", 1)]
    [InlineData("7", 1)]
    [InlineData("half", 1)]
    public void Sample_rate_outside_0_to_1_records_everything(string value, double want)
    {
        _env["LANTHRA_SAMPLE_RATE"] = value;
        var s = Resolve();
        Assert.Equal(want, s.SampleRate);
        Assert.Equal(want < 1, s.Attributes.ContainsKey("lanthra.sample_rate"));
    }

    [Fact]
    public void Release_and_path_map_come_from_the_host()
    {
        _env["RAILWAY_GIT_COMMIT_SHA"] = "abc";
        _env["LANTHRA_PATH_MAP"] = "/src=backend";
        Assert.Equal("abc", Resolve().Attributes["lanthra.release"]);
        Assert.Equal("/src=backend", Resolve().Attributes["lanthra.path_map"]);
        Assert.Equal("v2", Resolve(new() { Release = "v2" }).Attributes["lanthra.release"]);
    }
}
