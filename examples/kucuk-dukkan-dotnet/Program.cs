// Küçük Dükkân on ASP.NET Core: the same shop as the Node examples, for .NET back ends.
// Switches (KD_SWITCHES or POST /api/switches) turn on known problems:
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

var dbPath = Path.Combine(builder.Environment.ContentRootPath, "shop.db");
builder.Services.AddDbContext<Shop>(o => o.UseSqlite($"Data Source={dbPath}"));

var app = builder.Build();
var on = new HashSet<string>(
    (Environment.GetEnvironmentVariable("KD_SWITCHES") ?? "")
        .Split(',', StringSplitOptions.RemoveEmptyEntries | StringSplitOptions.TrimEntries)
        .Select(s => s.ToUpperInvariant()));
var carts = new Dictionary<string, List<CartLine>>(); // session id → lines

using (var scope = app.Services.CreateScope())
{
    scope.ServiceProvider.GetRequiredService<Shop>().Database.EnsureCreated();
}

app.UseDefaultFiles();
app.UseStaticFiles();
// The browser package, served for the page's import map.
var browserJs = Path.GetFullPath(Path.Combine(app.Environment.ContentRootPath, "..", "..", "packages", "js", "browser", "dist", "index.js"));
app.MapGet("/lanthra-browser.js", () => Results.File(browserJs, "text/javascript"));

app.MapGet("/api/switches", () => on.Order());
app.MapPost("/api/switches", (Dictionary<string, bool> body) =>
{
    foreach (var (k, v) in body)
    {
        if (v) on.Add(k.ToUpperInvariant());
        else on.Remove(k.ToUpperInvariant());
    }
    return on.Order();
});

// S1: product list.
app.MapGet("/api/products", async (Shop db) =>
{
    var products = await db.Products.AsNoTracking().OrderBy(u => u.Id)
        .Select(u => new ProductSummary(u.Id, u.Name, u.Price, u.Description)).ToListAsync();
    if (on.Contains("Y1"))
    {
        foreach (var u in products)
        {
            u.Stock = await db.Products.Where(x => x.Id == u.Id).Select(x => x.Stock).FirstAsync();
        }
    }
    if (on.Contains("H1"))
    {
        // H1: assumes every product has a description.
        foreach (var u in products) u.Summary = u.Description!.Substring(0, Math.Min(20, u.Description.Length));
    }
    return products;
});

// S2: one product.
app.MapGet("/api/products/{id:int}", async (int id, Shop db) =>
    await db.Products.FindAsync(id) is { } u ? Results.Ok(u) : Results.NotFound(new { error = "No such product" }));

// S3: add to cart.
app.MapPost("/api/cart", async (HttpRequest req, CartRequest body, Shop db) =>
{
    var session = req.Headers["x-session"].FirstOrDefault() ?? "guest";
    if (body.Product is null) return Results.BadRequest(new { error = "A product is required" });
    Product? product;
    if (on.Contains("H2"))
    {
        // H2: assumes the product exists.
        product = (await db.Products.Where(u => u.Id == body.Product).ToListAsync()).First();
    }
    else
    {
        product = await db.Products.FindAsync(body.Product);
        if (product is null) return Results.NotFound(new { error = "No such product" });
    }
    if (!carts.TryGetValue(session, out var cart)) carts[session] = cart = [];
    cart.Add(new CartLine(product.Id, body.Quantity ?? 1));
    return Results.Created("/api/cart", cart);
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

class Shop(DbContextOptions<Shop> o) : DbContext(o)
{
    public DbSet<Product> Products => Set<Product>();

    protected override void OnModelCreating(ModelBuilder m)
    {
        var product = m.Entity<Product>();
        product.HasKey(u => u.Id);
        product.HasData(
            new Product { Id = 1, Name = "Ceramic mug", Price = 18, Stock = 12, Description = "Handmade, 350 ml" },
            new Product { Id = 2, Name = "Linen napkins", Price = 9.5m, Stock = 30, Description = "Set of four" },
            new Product { Id = 3, Name = "Olive wood cutting board", Price = 42, Stock = 4 },
            new Product { Id = 4, Name = "Copper coffee pot", Price = 35, Stock = 7, Description = "For two" });
    }
}

class Product
{
    public int Id { get; set; }
    public required string Name { get; set; }
    public decimal Price { get; set; }
    public int Stock { get; set; }
    public string? Description { get; set; }
}

record ProductSummary(int Id, string Name, decimal Price, string? Description)
{
    public int? Stock { get; set; }
    public string? Summary { get; set; }
}

record CartRequest(int? Product, int? Quantity);

record CartLine(int Product, int Quantity);
