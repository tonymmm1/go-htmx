// App-wide behaviour. Loaded without defer from <head> (see layouts.Layout), so
// only the theme line touches the DOM immediately; everything else is an event
// listener on document, which keeps working after hx-boost swaps the body.
(function () {
  "use strict";

  var root = document.documentElement;
  var THEME_KEY = "theme";

  // Theme: with no saved choice, data-theme stays unset and daisyUI follows
  // the OS (dark --prefersdark in styles/input.css).
  function savedTheme() {
    try {
      return localStorage.getItem(THEME_KEY);
    } catch (e) {
      return null; // storage disabled (privacy mode, sandboxed iframe)
    }
  }

  var theme = savedTheme();
  if (theme === "light" || theme === "dark") root.dataset.theme = theme;

  document.addEventListener("click", function (event) {
    if (!event.target.closest("[data-theme-toggle]")) return;
    var dark = root.dataset.theme
      ? root.dataset.theme === "dark"
      : matchMedia("(prefers-color-scheme: dark)").matches;
    var next = dark ? "light" : "dark";
    root.dataset.theme = next;
    try {
      localStorage.setItem(THEME_KEY, next);
    } catch (e) {}
  });

  // htmx updates the title on body swaps but leaves the rest of <head> alone.
  // Replace only page metadata, including removing tags absent on error pages.
  document.addEventListener("htmx:after:swap", function (event) {
    var ctx = event.detail.ctx;
    if (ctx.target !== document.body || ctx.swap === "none") return;
    var head = ctx.text && ctx.text.match(/<head\b[^>]*>[\s\S]*?<\/head>/i);
    if (!head) return;
    var incoming = new DOMParser().parseFromString(head[0], "text/html").head;
    var selector =
      'meta[name="description"], meta[name="robots"], link[rel="canonical"], meta[property^="og:"], meta[name="twitter:card"]';
    document.head.querySelectorAll(selector).forEach(function (tag) {
      tag.remove();
    });
    incoming.querySelectorAll(selector).forEach(function (tag) {
      document.head.append(tag);
    });
  });

  // htmx errors are reported with a toast. The message comes from the status
  // code, never from the response body, and is inserted with textContent.
  function toast(message) {
    var container = document.getElementById("toasts");
    if (!container) return;
    var alert = document.createElement("div");
    alert.className = "alert alert-error";
    alert.setAttribute("role", "alert");
    var text = document.createElement("span");
    text.textContent = message;
    var close = document.createElement("button");
    close.type = "button";
    close.className = "btn btn-ghost btn-xs";
    close.setAttribute("aria-label", "Dismiss");
    close.textContent = "✕";
    close.addEventListener("click", function () {
      alert.remove();
    });
    alert.append(text, close);
    container.append(alert);
    setTimeout(function () {
      alert.remove();
    }, 6000);
  }

  // handlesStatus reports whether elt (or an ancestor via :inherited) declares
  // hx-status for this status code (exact, 50x or 5xx), in which case htmx
  // decides how the response is swapped.
  function handlesStatus(elt, status) {
    if (!elt || !elt.hasAttribute) return false;
    var code = String(status);
    var patterns = [code, code.slice(0, 2) + "x", code[0] + "xx"];
    return patterns.some(function (pattern) {
      var name = "hx-status:" + pattern;
      if (
        elt.hasAttribute(name) ||
        elt.hasAttribute("data-" + name) ||
        elt.hasAttribute(name + ":append") ||
        elt.hasAttribute("data-" + name + ":append")
      ) {
        return true;
      }
      var inh = "hx-status\\:" + pattern + "\\:inherited";
      return !!elt.closest(
        "[" + inh + "],[data-" + inh + "],[" + inh + "\\:append],[data-" + inh + "\\:append]"
      );
    });
  }

  // serverHandled reports whether the server sent an HX-* control header that
  // explicitly directs how htmx handles this response.
  function serverHandled(hx) {
    return !!hx && !!(
      hx.redirect ||
      hx.refresh === "true" ||
      hx.location ||
      hx.reswap ||
      hx.retarget
    );
  }

  // Error responses suppressed by the htmx:response:error listener are also
  // cancelled in htmx:before:swap so OOB swaps, <hx-partial> elements and
  // HX-Push-Url/HX-Replace-Url headers in the error body do not apply either.
  var suppressed = new WeakSet();

  // htmx 4 swaps 4xx/5xx responses like any other. Two cases are kept apart:
  //   - Full-page navigations (boosted links/forms targeting <body>, history
  //     restores) that receive an HTML error page, such as the 404 page, swap
  //     it in like a normal page load.
  //   - Everything else (fragment requests—including hx-select—or a plain-text
  //     error such as the rate limiter's 429) shows a toast and cancels the
  //     swap, so a fragment target never fills with an error body and the URL
  //     is not pushed. Elements with a matching hx-status attribute (direct or
  //     inherited) and responses with server HX-Redirect/Refresh/Location/
  //     Reswap/Retarget headers handle the error themselves.
  document.addEventListener("htmx:response:error", function (event) {
    var ctx = event.detail.ctx;
    var status = ctx.response.status;
    var type = (ctx.response.headers.get("Content-Type") || "").toLowerCase();
    var isBodySwap =
      ctx.target === document.body ||
      ctx.request.headers["HX-History-Restore-Request"] === "true";
    if (isBodySwap && type.indexOf("text/html") === 0) return;
    if (serverHandled(ctx.hx)) return;
    if (handlesStatus(ctx.sourceElement, status)) return;

    suppressed.add(ctx);
    ctx.swap = "none";
    ctx.push = false;
    ctx.replace = false;
    toast(
      (status >= 500 ? "Something went wrong on the server" : "Request failed") +
        " (" + status + "). Please try again."
    );
  });

  document.addEventListener("htmx:before:swap", function (event) {
    if (event.detail && suppressed.has(event.detail.ctx)) {
      event.preventDefault();
    }
  });

  // Network failures, timeouts (htmx 4 aborts requests after 60s by default
  // with reason "timeout") and swap exceptions. Intentional aborts from
  // hx-sync don't fire this.
  document.addEventListener("htmx:error", function (event) {
    var detail = event.detail || {};
    var error = detail.error;
    var signal = detail.ctx && detail.ctx.request && detail.ctx.request.signal;
    var timedOut =
      error === "timeout" ||
      (error && error.name === "TimeoutError") ||
      !!(signal && signal.aborted && signal.reason === "timeout");
    if (timedOut) {
      toast("The server took too long to respond. Please try again.");
    } else if (detail.ctx && !detail.ctx.response) {
      // fetch() rejected, so no response arrived: the server can't be reached.
      toast("Could not reach the server. Check your connection and try again.");
    } else {
      toast("Something went wrong. Please try again.");
    }
  });
})();
