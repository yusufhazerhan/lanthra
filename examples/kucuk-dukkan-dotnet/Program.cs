// Küçük Dükkân on ASP.NET Core: the same shop as the Node examples, for .NET back ends.
// Switches (KD_ANAHTARLAR or POST /api/anahtarlar) turn on known problems:
//   H1  reading the description of a product that has none (NullReferenceException)
//   H2  adding a product that does not exist to the cart (InvalidOperationException from First)
//   Y1  stock read with one query per product (N+1)
using Microsoft.EntityFrameworkCore;
using OpenTelemetry.Resources;
using OpenTelemetry.Trace;

var builder = WebApplication.CreateBuilder(args);

// Lanthra needs no package here: plain OpenTelemetry sends traces over OTLP (docs/06 §6).
var lanthraEndpoint = Environment.GetEnvironmentVariable("LANTHRA_ENDPOINT") ?? "http://localhost:4400";
builder.Services.AddOpenTelemetry()
    .ConfigureResource(r => r
        .AddService("kucuk-dukkan-dotnet")
        .AddAttributes(new Dictionary<string, object>
        {
            ["lanthra.project"] = "kucuk-dukkan-dotnet",
            // Where the sources live, so stack paths become repo-relative (docs/07 §6.1).
            ["lanthra.app_root"] = builder.Environment.ContentRootPath,
            ["lanthra.repo_root"] = RepoRoot(builder.Environment.ContentRootPath),
        }))
    .WithTracing(t => t
        .AddAspNetCoreInstrumentation(o => o.RecordException = true)
        .AddHttpClientInstrumentation()
        .AddEntityFrameworkCoreInstrumentation()
        .AddOtlpExporter(o =>
        {
            o.Endpoint = new Uri(lanthraEndpoint.TrimEnd('/') + "/v1/traces");
            o.Protocol = OpenTelemetry.Exporter.OtlpExportProtocol.HttpProtobuf;
        }));

var dbPath = Path.Combine(builder.Environment.ContentRootPath, "kucuk-dukkan.db");
builder.Services.AddDbContext<Dukkan>(o => o.UseSqlite($"Data Source={dbPath}"));

var app = builder.Build();
var on = new HashSet<string>(
    (Environment.GetEnvironmentVariable("KD_ANAHTARLAR") ?? "")
        .Split(',', StringSplitOptions.RemoveEmptyEntries | StringSplitOptions.TrimEntries)
        .Select(s => s.ToUpperInvariant()));
var carts = new Dictionary<string, List<SepetSatiri>>(); // session id → lines

using (var scope = app.Services.CreateScope())
{
    scope.ServiceProvider.GetRequiredService<Dukkan>().Database.EnsureCreated();
}

app.UseDefaultFiles();
app.UseStaticFiles();
// The browser package, served for the page's import map.
var browserJs = Path.GetFullPath(Path.Combine(app.Environment.ContentRootPath, "..", "..", "packages", "js", "browser", "dist", "index.js"));
app.MapGet("/lanthra-browser.js", () => Results.File(browserJs, "text/javascript"));

app.MapGet("/api/anahtarlar", () => on.Order());
app.MapPost("/api/anahtarlar", (Dictionary<string, bool> body) =>
{
    foreach (var (k, v) in body)
    {
        if (v) on.Add(k.ToUpperInvariant());
        else on.Remove(k.ToUpperInvariant());
    }
    return on.Order();
});

// S1: product list.
app.MapGet("/api/urunler", async (Dukkan db) =>
{
    var urunler = await db.Urunler.AsNoTracking().OrderBy(u => u.Kimlik)
        .Select(u => new UrunOzeti(u.Kimlik, u.Ad, u.Fiyat, u.Aciklama)).ToListAsync();
    if (on.Contains("Y1"))
    {
        foreach (var u in urunler)
        {
            u.Stok = await db.Urunler.Where(x => x.Kimlik == u.Kimlik).Select(x => x.Stok).FirstAsync();
        }
    }
    if (on.Contains("H1"))
    {
        // H1: assumes every product has a description.
        foreach (var u in urunler) u.Ozet = u.Aciklama!.Substring(0, Math.Min(20, u.Aciklama.Length));
    }
    return urunler;
});

// S2: one product.
app.MapGet("/api/urunler/{id:int}", async (int id, Dukkan db) =>
    await db.Urunler.FindAsync(id) is { } u ? Results.Ok(u) : Results.NotFound(new { hata = "Ürün yok" }));

// S3: add to cart.
app.MapPost("/api/sepet", async (HttpRequest req, SepetIstegi body, Dukkan db) =>
{
    var oturum = req.Headers["x-oturum"].FirstOrDefault() ?? "misafir";
    if (body.Urun is null) return Results.BadRequest(new { hata = "Ürün gerekli" });
    Urun? urun;
    if (on.Contains("H2"))
    {
        // H2: assumes the product exists.
        urun = (await db.Urunler.Where(u => u.Kimlik == body.Urun).ToListAsync()).First();
    }
    else
    {
        urun = await db.Urunler.FindAsync(body.Urun);
        if (urun is null) return Results.NotFound(new { hata = "Ürün yok" });
    }
    if (!carts.TryGetValue(oturum, out var sepet)) carts[oturum] = sepet = [];
    sepet.Add(new SepetSatiri(urun.Kimlik, body.Adet ?? 1));
    return Results.Created("/api/sepet", sepet);
});

app.Run();

static string RepoRoot(string from)
{
    for (var d = new DirectoryInfo(from); d is not null; d = d.Parent)
    {
        if (Directory.Exists(Path.Combine(d.FullName, ".git"))) return d.FullName;
    }
    return from;
}

class Dukkan(DbContextOptions<Dukkan> o) : DbContext(o)
{
    public DbSet<Urun> Urunler => Set<Urun>();

    protected override void OnModelCreating(ModelBuilder m)
    {
        var urun = m.Entity<Urun>();
        urun.HasKey(u => u.Kimlik);
        urun.HasData(
            new Urun { Kimlik = 1, Ad = "Seramik kupa", Fiyat = 180, Stok = 12, Aciklama = "El yapımı, 350 ml" },
            new Urun { Kimlik = 2, Ad = "Keten peçete", Fiyat = 95, Stok = 30, Aciklama = "Dörtlü takım" },
            new Urun { Kimlik = 3, Ad = "Zeytin ağacı kesme tahtası", Fiyat = 420, Stok = 4 },
            new Urun { Kimlik = 4, Ad = "Bakır cezve", Fiyat = 350, Stok = 7, Aciklama = "İki kişilik" });
    }
}

class Urun
{
    public int Kimlik { get; set; }
    public required string Ad { get; set; }
    public decimal Fiyat { get; set; }
    public int Stok { get; set; }
    public string? Aciklama { get; set; }
}

record UrunOzeti(int Kimlik, string Ad, decimal Fiyat, string? Aciklama)
{
    public int? Stok { get; set; }
    public string? Ozet { get; set; }
}

record SepetIstegi(int? Urun, int? Adet);

record SepetSatiri(int Urun, int Adet);
