// Apps often catch every exception in their own middleware and answer 500 themselves; the ASP.NET
// Core instrumentation never sees those, and the issue would arrive without a stack. This keeps the
// last exception thrown during a request and adds it when the request ends with 4xx or 5xx, unless
// the span already has one. The server decides which 4xx count (docs/07 §2.2).
using System.Diagnostics;
using OpenTelemetry;

namespace Lanthra.AspNetCore;

internal sealed class RequestErrors : BaseProcessor<Activity>
{
    const string Key = "lanthra.exception";
    static int _listening;

    /// <summary>Starts keeping exceptions; once per process, however many hosts it runs.</summary>
    public static void Listen()
    {
        if (Interlocked.Exchange(ref _listening, 1) == 1) return;
        AppDomain.CurrentDomain.FirstChanceException += (_, e) =>
        {
            var a = Activity.Current;
            while (a is { Kind: not ActivityKind.Server, Parent: not null }) a = a.Parent;
            if (a is { Kind: ActivityKind.Server }) a.SetCustomProperty(Key, e.Exception);
        };
    }

    public override void OnEnd(Activity activity)
    {
        if (activity.GetCustomProperty(Key) is not Exception ex) return;
        activity.SetCustomProperty(Key, null); // the exception must not outlive the request
        if (activity.GetTagItem("http.response.status_code") is int and >= 400
            && !activity.Events.Any(e => e.Name == "exception"))
            activity.AddException(ex);
    }
}
