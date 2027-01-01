// The tray panel. It talks to Go only through window.vitra.invoke; its
// grant lets it read the glance, change the coach preset, answer
// boundaries, act on and hide findings, and close itself, nothing else.
// It never sees the daemon's API token.
(function () {
  "use strict";

  // Provider and model names, and whether logos/<id>.svg is the provider's logo
  // (logos/NOTICE.md), from TokenOps' provider registry (providers.js,
  // generated). A vendor without a logo shows two letters.
  var PROVIDERS = window.TOKENOPS_PROVIDERS || {};
  // open is the finding whose confirm row or hide choices are showing:
  // { key, action } or { key, hide: true }. busy is a finding being acted on.
  // connect is the tool whose Connect… details are showing; connecting is
  // one whose Allow is in flight; copied is one whose command was copied;
  // reveal brings the open row into view on the next render.
  var state = { view: null, selected: null, refreshing: false, open: null, busy: null, connect: null, connecting: null, copied: null, reveal: false };
  // more is whether the coach's information findings are unfolded.
  state.more = false;
  // daily is whether the chart's table of days is unfolded.
  state.daily = false;
  try {
    state.selected = localStorage.getItem("tokenops.tab");
    state.more = localStorage.getItem("tokenops.coach.more") === "1";
  } catch (e) { /* a private window */ }

  function invoke(command, args) { return window.vitra.invoke(command, args || {}, ""); }

  function el(tag, cls, text) {
    var e = document.createElement(tag);
    if (cls) e.className = cls;
    if (text !== undefined && text !== null) e.textContent = text;
    return e;
  }

  function name(p) {
    var known = PROVIDERS[p];
    return known ? known.name : (p ? p.charAt(0).toUpperCase() + p.slice(1) : "?");
  }

  function mark(p, cls) {
    var m = el("span", "mark " + (cls || ""));
    if (PROVIDERS[p] && PROVIDERS[p].logo) {
      var img = el("img");
      img.src = "logos/" + p + ".svg";
      img.alt = "";
      m.appendChild(img);
    } else {
      m.classList.add("letters");
      m.textContent = name(p).slice(0, 2);
    }
    return m;
  }

  function level(used) { used = share100(used); return used >= 80 ? "high" : used >= 60 ? "medium" : "low"; }

  // share100 is a share used as the panel draws it: a number, or 0 when
  // the daemon sent none (null, missing, NaN, Infinity). Nothing reaches
  // the page as "NaN% left" or a bar "NaN%" wide.
  function share100(used) { return typeof used === "number" && isFinite(used) ? used : 0; }

  // Go durations ("136h35m0s") as "5d 16h".
  function seconds(s) {
    var m = /^(?:(\d+)h)?(?:(\d+)m)?(?:([\d.]+)s)?$/.exec(s || "");
    if (!m || !s) return 0;
    return (+(m[1] || 0)) * 3600 + (+(m[2] || 0)) * 60 + (+(m[3] || 0));
  }
  function human(sec) {
    var min = Math.round(sec / 60), d = Math.floor(min / 1440), h = Math.floor((min % 1440) / 60), mm = min % 60;
    if (d > 0) return d + "d " + h + "h";
    if (h > 0) return h + "h " + mm + "m";
    return mm + "m";
  }
  // Amounts one way: whole dollars without cents ("$40 of $100", never
  // "$40.00 of $100"), cents below $100 when there are any, none from $100.
  function money(n) {
    if (n >= 100) return "$" + Math.round(n).toLocaleString("en-US");
    var c = Math.round(n * 100) / 100;
    return "$" + (c % 1 === 0 ? String(c) : c.toFixed(2));
  }
  function tokens(n) {
    if (n >= 1e9) return (n / 1e9).toFixed(2) + "B";
    if (n >= 1e6) return Math.round(n / 1e6) + "M";
    if (n >= 1e3) return Math.round(n / 1e3) + "K";
    return String(n);
  }

  // Window names in words: "5h" is the session, "week (Fable)" Fable's week.
  function title(w) {
    var m = /^week \((.+)\)$/.exec(w.name);
    if (m) return m[1] + " · weekly";
    if (w.name === "week") return "Weekly";
    if (w.name === "5h") return "Session";
    if (w.name === "month") return "Monthly";
    return w.name.charAt(0).toUpperCase() + w.name.slice(1);
  }

  // Pace comes from the daemon (plans.WindowPace), the same answer the
  // CLI's cards give. delta_pct is the share used minus the share of the
  // window elapsed: behind is reserve, ahead is over pace.
  function paceWord(p) {
    if (!p) return "";
    if (p.status === "on_pace") return "On pace";
    if (p.status === "used_up") return "Used up";
    // A pace without its figure says nothing rather than "NaN%".
    if (typeof p.delta_pct !== "number" || !isFinite(p.delta_pct)) return "";
    var d = Math.abs(Math.round(p.delta_pct));
    return p.status === "behind" ? d + "% in reserve" : d + "% over pace";
  }
  function paceOutlook(p, used) {
    if (used >= 100) return "Used up until reset";
    if (!p) return "";
    if (p.lasts_to_reset || p.status === "behind") return "Lasts until reset";
    return p.runs_out_in_ns ? "Runs out in " + human(p.runs_out_in_ns / 1e9) : "";
  }

  function busiest(r) {
    var m = spendUsed(r);
    (r.windows || []).forEach(function (w) { m = Math.max(m, share100(w.used_pct)); });
    return m;
  }

  // The share of a spend limit used; 0 without a limit. A daemon before
  // #1100 left spend_pct out when nothing was spent, so a missing one is
  // worked out from the spend and the limit.
  function spendUsed(r) {
    if (!(r.spend_limit_usd > 0)) return 0;
    if (typeof r.spend_pct === "number" && isFinite(r.spend_pct)) return r.spend_pct;
    return share100((r.spend_usd || 0) / r.spend_limit_usd * 100);
  }

  function leftOf(used) { return Math.max(0, Math.min(100, 100 - share100(used))); }

  // gauge is what a tab's small bar shows: the share left on the plan's
  // fullest current measure, or unknown when nothing current measures it
  // (no window, no limit, a reader that stopped), as the menu bar icon
  // does. A plan with no reading drew a full bar, which reads as 100% left.
  function gauge(r) {
    var used = -1;
    (r.windows || []).forEach(function (w) { if (!w.stale) used = Math.max(used, share100(w.used_pct)); });
    if (r.spend_limit_usd > 0 && !r.spend_stale) used = Math.max(used, spendUsed(r));
    return used < 0 ? { known: false } : { known: true, used: used, left: Math.round(leftOf(used)) };
  }

  // The bar fills to the share left, coloured by how much is used. The
  // tick is where an even spread would leave it: fill short of the tick is
  // over pace, past it is reserve.
  function meter(used, p) {
    var track = el("div", "track");
    var fill = el("div", "fill " + level(used));
    fill.style.width = leftOf(used) + "%";
    track.appendChild(fill);
    if (p && typeof p.delta_pct === "number" && isFinite(p.delta_pct)) {
      var tick = el("div", "tick");
      tick.style.left = leftOf(used - p.delta_pct) + "%";
      track.appendChild(tick);
    }
    return track;
  }

  function pair(cls, a, b) {
    var line = el("div", cls);
    line.appendChild(el("span", null, a));
    line.appendChild(el("span", "right", b || ""));
    return line;
  }

  // stale is a window whose source has stopped (ADR 0011): its share is
  // the last one read, so its age stands where its pace would.
  function windowSection(heading, used, resets, p, stale) {
    var s = el("section", "metric" + (stale ? " stale" : ""));
    s.appendChild(el("h3", null, heading));
    s.appendChild(meter(used, stale ? null : p));
    s.appendChild(pair("metric-line strong", Math.round(leftOf(used)) + "% left", resets));
    if (stale) {
      s.appendChild(pair("metric-line warn", "Reading from " + human(stale) + " ago", ""));
      return s;
    }
    var word = paceWord(p), outlook = paceOutlook(p, used);
    if (word || outlook) s.appendChild(pair("metric-line", word, outlook));
    return s;
  }

  function tabID(provider) { return "tab-" + provider; }

  function selectTab(provider) {
    state.selected = provider;
    try { localStorage.setItem("tokenops.tab", provider); } catch (e) { /* ignore */ }
    render();
  }

  // The plan switcher is a tab list: each tab controls the pane (its tab
  // panel), only the selected one is in the tab order, and the arrow keys,
  // Home and End move between them. Each tab says its share left, which
  // its small bar shows only to the eye.
  function tabs(reports, v) {
    var nav = document.getElementById("tabs");
    nav.textContent = "";
    nav.hidden = reports.length < 2;
    if (nav.hidden) return;
    reports.forEach(function (r, i) {
      var selected = r.provider === state.selected;
      var b = el("button", "tab" + (selected ? " active" : ""));
      b.type = "button";
      b.id = tabID(r.provider);
      b.setAttribute("role", "tab");
      b.setAttribute("aria-selected", selected ? "true" : "false");
      b.setAttribute("aria-controls", "detail");
      b.setAttribute("tabindex", selected ? "0" : "-1");
      b.appendChild(mark(r.provider));
      var label = el("span", "tab-name", name(r.provider));
      // A warning about this plan's windows shows in its tab, so it is
      // marked here for when another plan is selected.
      var warned = planFindings(v, r.provider).length > 0;
      if (warned) {
        var alert = el("span", "tab-alert", MARKS_BY_LEVEL.warn);
        alert.setAttribute("aria-hidden", "true");
        alert.title = LEVEL_WORDS.warn;
        label.appendChild(alert);
      }
      b.appendChild(label);
      var g = gauge(r);
      var mini = el("span", "mini" + (g.known ? "" : " unknown"));
      mini.setAttribute("aria-hidden", "true");
      var f = el("span", "mini-fill " + (g.known ? level(g.used) : "unknown"));
      if (g.known) f.style.width = g.left + "%";
      mini.appendChild(f);
      b.appendChild(mini);
      b.setAttribute("aria-label", name(r.provider) + ", " + (g.known ? g.left + "% left" : "no reading") +
        (warned ? ", " + LEVEL_WORDS.warn.toLowerCase() : ""));
      b.addEventListener("click", function () { selectTab(r.provider); });
      b.addEventListener("keydown", function (e) {
        var to = { ArrowRight: i + 1, ArrowLeft: i - 1, Home: 0, End: reports.length - 1 }[e.key];
        if (to === undefined) return;
        e.preventDefault();
        var next = reports[(to + reports.length) % reports.length];
        selectTab(next.provider);
        focus("#" + tabID(next.provider));
      });
      nav.appendChild(b);
    });
  }

  // The plan without its vendor's name: "Ultra", "Pro 100".
  function badge(r) {
    var d = r.display || r.plan_name || "";
    return d.replace(/^(Claude|ChatGPT|Gemini|GitHub Copilot|Cursor)\s+/, "");
  }

  // A tile shows a figure, or an explicit unknown ("Not priced", "Not
  // read") with why on hover; never a sentence or a pointer elsewhere.
  function stat(label, value, why) {
    var s = el("div", "stat");
    s.appendChild(el("div", "stat-label", label));
    var v = el("div", "stat-value", value);
    if (why) v.title = why;
    s.appendChild(v);
    return s;
  }

  // The daemon groups usage into UTC days and omits days without a reading.
  function chart(usage, daily) {
    var byDate = Object.create(null);
    daily.forEach(function (d) { byDate[d.date] = d.tokens; });
    var days = [], peak = null, total = 0, missing = 0;
    var now = Date.now();
    for (var i = 29; i >= 0; i--) {
      var key = new Date(now - i * 86400000).toISOString().slice(0, 10);
      var n = byDate[key];
      var day = { key: key, tokens: Number.isFinite(n) ? n : null };
      days.push(day);
      if (day.tokens === null) {
        missing++;
      } else {
        total += n;
        if (!peak || n > peak.tokens) peak = day;
      }
    }
    function count(n) { return n.toLocaleString("en-US"); }
    function reading(day) { return day.tokens === null ? "not read" : count(day.tokens) + " tokens"; }

    var box = el("div", "chart");
    box.setAttribute("role", "img");
    box.setAttribute("aria-label", "Tokens per day over the last 30 days (UTC). " +
      (peak ? "Peak day " + peak.key + ", " + reading(peak) : "Peak day, not read") + ". Today, " +
      reading(days[days.length - 1]) + ". " + (missing ? "Total for days read" : "Total") + ", " +
      (peak ? count(total) + " tokens" : "not read") + ".");

    var data = el("details", "chart-data");
    data.open = state.daily;
    data.addEventListener("toggle", function () { state.daily = data.open; });
    var fold = el("summary", null, "Daily token counts");
    fold.id = "daily-counts";
    data.appendChild(fold);
    var table = el("table");
    var head = el("thead"), headings = el("tr");
    ["Date (UTC)", "Tokens"].forEach(function (text) {
      var h = el("th", null, text);
      h.setAttribute("scope", "col");
      headings.appendChild(h);
    });
    head.appendChild(headings);
    table.appendChild(head);
    var body = el("tbody");
    days.forEach(function (d) {
      var bar = el("div", "bar");
      bar.style.height = (d.tokens > 0 && peak ? Math.max(3, d.tokens / peak.tokens * 100) : 0) + "%";
      bar.title = d.key + ": " + reading(d);
      box.appendChild(bar);
      var tr = el("tr"), date = el("th", null, d.key);
      date.setAttribute("scope", "row");
      tr.appendChild(date);
      tr.appendChild(el("td", null, d.tokens === null ? "Not read" : count(d.tokens)));
      body.appendChild(tr);
    });
    table.appendChild(body);
    data.appendChild(table);
    usage.appendChild(box);
    usage.appendChild(data);
  }

  // Usage whose model has no list price yet is left out of the money:
  // mostly unpriced is "Not priced", partly unpriced marks the sum "+",
  // each with why on hover. When the provider's own bill is drawn above,
  // the note says that is what the usage cost.
  function share(s) { return s.requests ? s.unpriced_requests / s.requests : 0; }
  function amount(s, covered) {
    var pct = Math.round(share(s) * 100);
    if (share(s) > 0.5) return { value: "Not priced", why: noPrice(s, pct) };
    return {
      value: money(covered ? s.api_equivalent_usd : s.cost_usd) + (share(s) > 0.02 ? "+" : ""),
      why: share(s) > 0.02 ? "Leaves out " + pct + "% of requests, whose models have no list price yet." : "",
    };
  }
  var NOT_READ = "The last 30 days weren't read in time. TokenOps reads them again on the next refresh.";
  // The model a tooltip names: its own name, without a gateway's namespace
  // ("accounts/fireworks/models/x" is x).
  function bareModel(m) { return String(m || "").split("/").pop(); }
  // Why a tile is "Not priced": the models without a list price, by name
  // when the daemon names them (#1100); the note under the tiles lists
  // their full IDs.
  function noPrice(s, pct) {
    var models = (s.unpriced_models || []).filter(function (u) { return u.model; });
    var which = models.length
      ? "No price for " + bareModel(models[0].model) + (models.length > 1 ? " and " + (models.length - 1) + " more" : "")
      : "No list price yet";
    return which + ": " + pct + "% of these requests use models without a list price, so TokenOps can't put a price on them.";
  }

  // routerFor is the external router a top "model" names, from the
  // coach's list of routers in each harness's path (ADR 0009 §5): a
  // router asks for itself by name and picks the model per turn.
  function routerFor(v, model) {
    var m = String(model || "").toLowerCase();
    var list = (v.coach && v.coach.routers) || [];
    for (var i = 0; i < list.length; i++) {
      var r = list[i].router || {};
      if (m && (m === String(list[i].model || "").toLowerCase() || (r.name && m.indexOf(r.name) >= 0))) return r;
    }
    return null;
  }

  function usage(main, r, c, v) {
    var box = el("section", "metric usage");
    // When the 30 days could not be read, today alone says whether a
    // plan covers the usage.
    var unread = !!c.last_30_days_unread;
    var basis = unread ? c.today : c.last_30_days;
    var covered = basis.cost_usd === 0 && basis.api_equivalent_usd > 0;
    var billed = r.spend_source === "vendor" && r.spend_usd > 0;
    // The last 24 hours on the left (the daemon's "today" is a rolling
    // 24h, not the calendar day the chart's last bar is), the last 30 days
    // on the right; money above tokens. Money a plan covers is its value
    // at API prices, said where it is read.
    var grid = el("div", "stats");
    var today = amount(c.today, covered), month = amount(c.last_30_days, covered);
    grid.appendChild(stat(covered ? "24h at API prices" : "Last 24h cost", today.value, today.why));
    grid.appendChild(unread ? stat("Last 30 days cost", "Not read", NOT_READ)
      : stat(covered ? "30 days at API prices" : "Last 30 days cost", month.value, month.why));
    grid.appendChild(stat("Last 24h tokens", tokens(c.today.tokens)));
    grid.appendChild(unread ? stat("Last 30 days tokens", "Not read", NOT_READ) : stat("Last 30 days tokens", tokens(c.last_30_days.tokens)));
    box.appendChild(grid);
    if (c.daily && c.daily.length) chart(box, c.daily);
    if (c.top_model) box.appendChild(topModel(v, r.provider, c.top_model));
    var notes = ["From local " + name(r.provider) + " logs."], s30 = basis;
    if (covered && share(s30) <= 0.5) notes.push("Your plan covers this usage.");
    if (share(s30) > 0.02) {
      var named = (s30.unpriced_models || []).map(function (u) { return u.model; }).filter(Boolean);
      notes.push(Math.round(share(s30) * 100) + "% of requests use models without a list price yet" +
        (named.length ? " (" + named.slice(0, 3).join(", ") + (named.length > 3 ? " and " + (named.length - 3) + " more" : "") + ")" : "") +
        (share(s30) > 0.5 ? (billed ? ", so they are not priced here; " + name(r.provider) + "'s own bill is the spend shown above." : ", so they are not priced here.") : ", left out of the $ figures."));
    }
    box.appendChild(el("div", "note", notes.join(" ")));
    main.appendChild(box);
  }

  function topModel(v, provider, id) {
    var router = routerFor(v, id);
    var label = el("div", "top-model", router ? "Top route: " : "Top model: ");
    var bare = bareModel(id) || id;
    var names = (PROVIDERS[provider] || {}).modelNames || {};
    var display = Object.hasOwn(names, id) ? names[id] : Object.hasOwn(names, bare) ? names[bare] : bare;
    if (router) display = (router.display || router.name) + ", which picks the model for each turn";
    var model = el("span", null, display);
    model.title = id;
    label.appendChild(model);
    if (display !== id) label.appendChild(el("span", "visually-hidden", " (ID: " + id + ")"));
    return label;
  }

  // What a budget does at its limit.
  function budgetMode(b) {
    if (b.rule && b.enforced) return "Hard: " + (b.require === "deny" ? "refuses" : "asks") + " at the limit";
    if (b.rule) return "Hard, in shadow: stops nothing yet";
    return "Soft: notifies";
  }

  // The operator's own budgets on this provider's bill (budget set
  // --provider), each window as a meter: their limit, apart from any cap
  // the provider sets on the account. A monthly budget measured by the
  // provider's own bill with the same limit as the provider's cap is that
  // cap: it is not drawn twice, its mode goes under the cap's bar.
  function providerBudgets(main, r, v, cap) {
    var all = (v.glance && v.glance.spend_budgets) || [];
    all.filter(function (b) { return b.provider === r.provider && b.limit > 0; }).forEach(function (b) {
      if (cap && b.source === "vendor" && b.window === "monthly" && Math.abs(b.limit - r.spend_limit_usd) < 0.005) {
        cap.appendChild(pair("metric-line", "Budget " + b.budget + " · " + budgetMode(b), ""));
        return;
      }
      var amt = b.basis === "tokens"
        ? tokens(b.used) + " of " + tokens(b.limit) + " tokens used"
        : money(b.used) + " of " + money(b.limit) + " used";
      var s = windowSection("Budget " + b.budget + " · " + b.window, b.used_pct, amt);
      s.appendChild(pair("metric-line", budgetMode(b), ""));
      main.appendChild(s);
    });
  }

  // The utilization figure is about windows that have reset, never the
  // current one, so it is named by the reset: what was left when the last
  // window (or, on average, each window this week) reset. Like every share
  // in the panel it is what was left, not what was used.
  function peakLabel(u) {
    var ws = u.windows || [];
    for (var i = 0; i < ws.length; i++) {
      if (ws[i].label === u.utilization_window && ws[i].windows === 1) return "At last " + u.utilization_window + " reset";
    }
    return "Avg at " + u.utilization_window + " reset, 7 days";
  }

  function coveredPct(pct) {
    if (pct >= 100) return "100%";
    if (pct > 99) return ">99%";
    return Math.round(pct) + "%";
  }

  // On a plan whose allowance is money (coverage_limit_usd), coverage is
  // of the usage within the limit: the unit is money, not tokens.
  function coveredLabel(u) {
    return u.coverage_limit_usd > 0 ? "Within the " + money(u.coverage_limit_usd) + " limit, 7 days" : "Covered by plan, 7 days";
  }
  function coveredWhy(u) {
    return u.coverage_limit_usd > 0
      ? "Share of this week's usage that stayed within the " + money(u.coverage_limit_usd) + " spend limit."
      : "Share of this week's tokens the plan carried; the rest was billed per token (an API key, a gateway, overflow).";
  }

  // "1 Dec": the local date a limit resets.
  function day(iso) {
    var d = new Date(iso);
    return isNaN(d) ? "" : d.getDate() + " " + ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"][d.getMonth()];
  }

  // A spend limit's bar. On a plan whose allowance is money (usage-based
  // Enterprise, pay as you go: spend_is_plan) the limit is the whole plan,
  // reset and paced like a window; only spend bought on top of a plan's
  // windows is extra usage. An account-wide figure is every member's
  // spend together, titled and labelled as the account's.
  function spendSection(r) {
    var whole = r.spend_scope === "account";
    var whose = whole && r.spend_scope_label ? " — " + r.spend_scope_label : "";
    var s;
    if (!whole && spendPlan(r)) {
      var reset = r.spend_resets_at ? day(r.spend_resets_at) : "";
      s = windowSection("Monthly spend limit", spendUsed(r),
        money(r.spend_usd || 0) + " of " + money(r.spend_limit_usd) + " used" + (reset ? " · resets " + reset : ""), r.spend_pace, staleSeconds(r));
    } else {
      s = windowSection(whole ? "Account spend" : "Extra usage", spendUsed(r),
        money(r.spend_usd || 0) + " of " + money(r.spend_limit_usd) + " used this month" + whose, null, staleSeconds(r));
    }
    var blocked = blockedLine(r);
    if (blocked) s.appendChild(pair("metric-line warn", blocked, ""));
    return s;
  }

  // A plan whose allowance is money (usage-based Enterprise, pay as you
  // go): its spend is the plan, so the pane is about the spend.
  function spendPlan(r) { return !!r.spend_is_plan || r.plan_name === "pay-as-you-go"; }

  // A spend limit the vendor enforces by blocking requests, and until
  // when, when it says.
  function blockedLine(r) {
    if (r.blocked_until) return "Blocked until " + day(r.blocked_until);
    if (r.limit_reached) return "Blocked at the limit";
    return "";
  }

  // How long ago a spend figure was read by a reader that has stopped
  // (spend_stale): it is what was spent then, not now. 0 when current.
  function staleSeconds(r) {
    if (!r.spend_stale || !r.spend_read_at) return 0;
    return Math.max(60, (Date.now() - Date.parse(r.spend_read_at)) / 1000);
  }

  // A spend plan with no limit to measure against: what the vendor read
  // as spent this month, or, with nothing read, that nothing was. Either
  // way the report's note says why and what to do.
  function spendWithoutLimit(r) {
    var known = r.spend_source === "vendor" || r.spend_usd > 0;
    var s = el("section", "metric spend-unlimited");
    s.appendChild(el("h3", null, known ? "This month" : "No spend read yet"));
    if (known) {
      var whose = r.spend_scope === "account" && r.spend_scope_label ? " — " + r.spend_scope_label : "";
      s.appendChild(pair("metric-line strong", money(r.spend_usd || 0) + " spent this month" + whose,
        r.spend_limit_unknown ? "Limit not read" : r.spend_source === "vendor" ? "No limit set" : "No limit known"));
      var ago = staleSeconds(r);
      if (ago) s.appendChild(pair("metric-line warn", "Read " + human(ago) + " ago", ""));
    }
    return s;
  }

  // A daemon note as a sentence: capitalised, with its full stop.
  function sentence(text) {
    var t = String(text || "").trim();
    if (!t) return "";
    t = t.charAt(0).toUpperCase() + t.slice(1);
    return /[.!?]$/.test(t) ? t : t + ".";
  }

  // The glance's word on this provider's plan source when it is failing:
  // a refused key, a reader gone quiet. null when it is not.
  function failingSource(v, provider) {
    var all = (v.glance && v.glance.connections) || [];
    return all.filter(function (c) { return c.provider === provider && c.state === "failing"; })[0] || null;
  }

  function failingSection(c) {
    var box = el("section", "metric source-failing");
    box.appendChild(pair("metric-line warn", name(c.provider) + " can't be read: " + (c.problem || "its reader is failing"), ""));
    if (c.action && c.action.command) box.appendChild(withCode(el("div", "finding-action"), "Reconnect: `" + c.action.command + "`"));
    return box;
  }

  // With nothing else to show, the pane says so and why, never blank.
  function emptySection(r) {
    var s = el("section", "metric empty");
    s.appendChild(el("h3", null, "Nothing read yet"));
    s.appendChild(withCode(el("div", "note"), sentence(r.note) ||
      "TokenOps has read no plan, spend or usage from " + name(r.provider) + " yet. `tokenops vendor-usage status` shows what reads it."));
    return s;
  }

  // Over the last week: how full the plan's longest window got on average
  // (are the seats used?) and how much of the usage the plan carried
  // rather than an API key or a gateway.
  function planUse(main, r, v) {
    var all = (v.glance && v.glance.plan_use && v.glance.plan_use.providers) || [];
    var u = all.filter(function (p) { return p.provider === r.provider; })[0];
    if (!u || (u.utilization_pct == null && u.coverage_pct == null)) return;
    var box = el("section", "metric usage");
    var grid = el("div", "stats");
    if (u.utilization_pct != null) {
      grid.appendChild(stat(peakLabel(u), Math.round(leftOf(u.utilization_pct)) + "% left",
        "How much of the plan was left unused when its " + u.utilization_window + " window reset."));
    }
    // Pay as you go has no plan to carry tokens: the share is always 0.
    var shown = u.coverage_pct != null && r.plan_name !== "pay-as-you-go";
    if (u.utilization_pct == null && !shown) return;
    if (shown) grid.appendChild(stat(coveredLabel(u), coveredPct(u.coverage_pct), coveredWhy(u)));
    box.appendChild(grid);
    main.appendChild(box);
  }

  function detail(r, v) {
    var main = document.getElementById("detail");
    main.textContent = "";
    var head = el("header", "head");
    var left = el("div");
    var h = el("h2");
    h.appendChild(mark(r.provider, "mark-large"));
    h.appendChild(document.createTextNode(name(r.provider)));
    left.appendChild(h);
    // The tray reads every minute: a reading ten minutes old means reads
    // are failing, so its age stands out.
    var age = v.updated ? Math.round((Date.now() - new Date(v.updated)) / 60000) : 0;
    left.appendChild(el("div", "muted updated" + (age >= 10 ? " warn" : ""), age < 1 ? "Updated just now" : "Updated " + human(age * 60) + " ago"));
    left.appendChild(ringControl(r, v));
    head.appendChild(left);
    var right = el("div", "who");
    var account = v.glance && v.glance.accounts && v.glance.accounts[r.provider];
    if (account) right.appendChild(el("div", "account", account));
    right.appendChild(el("div", "plan", badge(r)));
    head.appendChild(right);
    main.appendChild(head);

    // A warning about the plan as a whole leads the pane; one about a
    // window sits under that window's bar.
    var mine = planFindings(v, r.provider);
    var known = {};
    (r.windows || []).forEach(function (w) { known[w.name] = true; });
    var loose = mine.filter(function (f) { return !f.window || !known[f.window]; });
    if (loose.length) main.appendChild(findingList("plan-findings", loose));
    (r.windows || []).forEach(function (w) {
      var stale = w.stale && w.observed_at ? Math.max(60, (Date.now() - Date.parse(w.observed_at)) / 1000) : 0;
      var resets = w.not_started ? "Starts at your next request" : w.resets_in ? "Resets in " + human(seconds(w.resets_in)) : "";
      var s = windowSection(title(w), w.used_pct, resets, w.pace, stale);
      var about = mine.filter(function (f) { return f.window === w.name; });
      if (about.length) s.appendChild(findingList("window-findings", about));
      main.appendChild(s);
    });
    // An account-wide figure is every member's spend together, not the
    // operator's own: it is titled and labelled as the account's.
    var whole = r.spend_scope === "account";
    var whose = whole && r.spend_scope_label ? " — " + r.spend_scope_label : "";
    var cap = null, spent = null;
    var failing = failingSource(v, r.provider);
    if (failing) main.appendChild(failingSection(failing));
    if (r.spend_limit_usd > 0) {
      spent = spendSection(r);
      main.appendChild(spent);
      if (!whole && r.spend_source === "vendor") cap = spent;
    } else if (spendPlan(r)) {
      spent = spendWithoutLimit(r);
      main.appendChild(spent);
    } else if (r.spend_usd > 0) {
      main.appendChild(el("p", "plain", (whole ? "Account this month: " : "This month: ") + money(r.spend_usd) + ", no limit known" + whose));
    }
    // On a spend plan the note is about the spend: why there is no share
    // of a limit, what reads it, how old it is.
    if (spent && spendPlan(r) && r.note) spent.appendChild(withCode(el("div", "note"), sentence(r.note)));
    if (r.balance_usd !== undefined && r.balance_usd !== null) {
      main.appendChild(el("p", "plain", money(r.balance_usd) + " credit left"));
    }
    providerBudgets(main, r, v, cap);
    planUse(main, r, v);
    var c = v.costs && v.costs[r.provider];
    if (c) usage(main, r, c, v);
    if (main.children.length === 1) main.appendChild(emptySection(r));
  }

  // The coach's findings, ranked by the daemon: a mark by level, the
  // title, the figures behind it and what to do. They concern every plan,
  // so they follow whichever plan is shown.
  // withCode fills e with text, setting `quoted` parts as code.
  function withCode(e, text) {
    text.split("`").forEach(function (part, i) {
      if (!part) return;
      e.appendChild(i % 2 ? el("code", null, part) : document.createTextNode(part));
    });
    return e;
  }

  // A mark per level, each with words: the info mark was a faint middle
  // dot with no label, and read as a stray character.
  var MARKS_BY_LEVEL = { warn: "▲", notice: "●", info: "○" };
  var LEVEL_WORDS = { warn: "Needs attention", notice: "Worth a look", info: "For your information" };

  function plansShown(v) {
    var shown = {};
    (((v.glance && v.glance.plan_headroom) || {}).reports || []).forEach(function (r) { shown[r.provider] = true; });
    return shown;
  }

  // A plan's own warnings: a quota finding about one of the plans the
  // tabs show belongs in that plan's tab, beside the window it concerns.
  function planFindings(v, provider) {
    var all = (v && v.findings && v.findings.findings) || [];
    if (!plansShown(v)[provider]) return [];
    return all.filter(function (f) { return f.kind === "quota" && f.provider === provider; });
  }

  function findingItem(f) {
    var item = el("div", "finding " + f.level);
    var mark = el("span", "finding-mark", MARKS_BY_LEVEL[f.level] || MARKS_BY_LEVEL.info);
    mark.title = LEVEL_WORDS[f.level] || LEVEL_WORDS.info;
    mark.setAttribute("role", "img");
    mark.setAttribute("aria-label", mark.title);
    item.appendChild(mark);
    var body = el("div", "finding-body");
    body.appendChild(el("div", "finding-title", f.title));
    if (f.evidence) body.appendChild(withCode(el("div", "note"), f.evidence));
    // A finding with buttons does what its command would; the command
    // stays for the CLI and MCP, where nothing can be clicked.
    if (f.action && !(f.actions && f.actions.length)) body.appendChild(withCode(el("div", "finding-action"), f.action));
    if (f.key) findingControls(body, f);
    item.appendChild(body);
    return item;
  }

  function findingList(cls, list) {
    var box = el("div", "findings " + cls);
    list.forEach(function (f) { box.appendChild(findingItem(f)); });
    return box;
  }

  // What the coach did on its own, from the daemon's coach report:
  // today's when it did anything today, else the last week's, said as
  // such. Nothing is said for a daemon that does not report it.
  function activityLine(v) {
    var periods = (v.coach && v.coach.activity) || [];
    var reach = v.coach && v.coach.reach;
    var today = periods.filter(function (a) { return a.period === "today"; })[0];
    var week = periods.filter(function (a) { return a.period === "7d"; })[0];
    if (today && today.summary) return "Today: " + today.summary + ".";
    if (week && week.summary) return "Last 7 days: " + week.summary + ".";
    // Autopilot with no hook to act through: nothing was done because
    // nothing could be, so say what to install instead.
    if (reach && !reach.acts) return reach.why + (reach.fix ? " Run: " + reach.fix : "");
    if (!periods.length) return null;
    return "Nothing done on its own in the last 7 days.";
  }

  // The coach's findings, ranked by the daemon. What needs attention or
  // is worth a look stays open; information folds behind "N more". A
  // plan's window warnings are in its tab instead.
  function coachFindings(main, v) {
    var report = v.findings;
    if (!report || !report.findings) return;
    var shown = plansShown(v);
    var listed = report.findings.filter(function (f) { return !(f.kind === "quota" && shown[f.provider]); });
    var urgent = listed.filter(function (f) { return f.level === "warn" || f.level === "notice"; });
    var info = listed.filter(function (f) { return !(f.level === "warn" || f.level === "notice"); });
    var box = el("section", "metric coach");
    var head = el("h3", null, "Coach");
    var count;
    if (urgent.length) count = urgent.length + " to look at";
    else count = info.length ? "nothing urgent" : "nothing stands out";
    head.appendChild(el("span", "count", count));
    box.appendChild(head);
    var did = activityLine(v);
    if (did) box.appendChild(el("p", "coach-did", did));
    if (urgent.length) box.appendChild(findingList("coach-urgent", urgent));
    if (info.length) {
      var more = button("more", (state.more ? "Fewer" : info.length + " more"),
        (state.more ? "Fold " : "Show ") + info.length + " more for your information");
      more.id = "coach-more";
      more.setAttribute("aria-expanded", String(state.more));
      more.setAttribute("aria-controls", "coach-info");
      more.addEventListener("click", function () {
        state.more = !state.more;
        try { localStorage.setItem("tokenops.coach.more", state.more ? "1" : "0"); } catch (e) { /* ignore */ }
        render();
        focus("#coach-more");
      });
      box.appendChild(more);
      var folded = findingList("coach-info", info);
      folded.id = "coach-info";
      folded.hidden = !state.more;
      box.appendChild(folded);
    }
    if (report.hidden > 0) {
      var hidden = el("div", "findings-hidden", report.hidden + " hidden · ");
      var showAll = button("link", "Show", "Show the findings you hid");
      showAll.addEventListener("click", function () { act("finding.dismiss", { key: "", for: "none" }, null); });
      hidden.appendChild(showAll);
      box.appendChild(hidden);
    }
    if (report.sessions_read_at) {
      var mins = Math.round((Date.now() - new Date(report.sessions_read_at)) / 60000);
      box.appendChild(el("div", "note", "Sessions read " + (mins < 60 ? mins + "m" : Math.round(mins / 60) + "h") + " ago."));
    }
    main.appendChild(box);
  }

  // The menu bar ring shows the tightest plan until a plan is pinned here.
  function ringControl(r, v) {
    var row = el("div", "ring-choice");
    var busy = state.busy === "ring";
    if (v.ring === r.provider) {
      row.appendChild(el("span", "ring-pinned", "In the menu bar"));
      var auto = button("link", "Show tightest plan instead");
      auto.disabled = busy;
      auto.addEventListener("click", function () { pinRing(""); });
      row.appendChild(document.createTextNode(" · "));
      row.appendChild(auto);
    } else {
      var pin = button("quiet", "Show in menu bar", "Show " + name(r.provider) + " in the menu bar ring");
      pin.disabled = busy;
      pin.addEventListener("click", function () { pinRing(r.provider); });
      row.appendChild(pin);
    }
    return row;
  }

  function pinRing(provider) {
    state.busy = "ring";
    render();
    invoke("ring.pin", { provider: provider }).then(function (v) {
      state.busy = null;
      show(v);
    }, function (err) {
      failed("ring.pin", err);
      state.busy = null;
      state.view = state.view || {};
      state.view.error = "The menu bar ring wasn't changed. Try again in a moment.";
      render();
    });
  }

  function button(cls, text, label) {
    var b = el("button", "fbtn " + cls, text);
    b.type = "button";
    if (label) b.setAttribute("aria-label", label);
    return b;
  }

  function isOpen(f, what) {
    var o = state.open;
    return !!o && o.key === f.key && (what === "hide" ? !!o.hide : o.action === what);
  }

  // A finding's actions, the first as the primary button, and its hide
  // choices. An action with a confirm sentence opens a row inside the
  // finding that says what will change; nothing runs until Confirm.
  function findingControls(body, f) {
    var busy = state.busy === f.key;
    var row = el("div", "finding-controls");
    (f.actions || []).forEach(function (a, i) {
      var b = button(i === 0 ? "primary" : "quiet", a.label, a.label + ": " + f.title);
      b.disabled = busy;
      if (a.confirm) b.setAttribute("aria-expanded", String(isOpen(f, a.id)));
      b.addEventListener("click", function () {
        if (a.confirm) {
          state.open = isOpen(f, a.id) ? null : { key: f.key, action: a.id };
          render();
          focus(".finding-confirm .primary");
          return;
        }
        act("finding.act", { key: f.key, action: a.id }, f.key);
      });
      row.appendChild(b);
    });
    var hide = button("quiet hide", "Hide…", "Hide: " + f.title);
    hide.disabled = busy;
    hide.setAttribute("aria-expanded", String(isOpen(f, "hide")));
    hide.addEventListener("click", function () {
      state.open = isOpen(f, "hide") ? null : { key: f.key, hide: true };
      render();
      focus(".finding-hide .quiet");
    });
    row.appendChild(hide);
    body.appendChild(row);

    var chosen = (f.actions || []).filter(function (a) { return a.confirm && isOpen(f, a.id); })[0];
    if (chosen) {
      var confirm = el("div", "finding-confirm");
      confirm.setAttribute("role", "group");
      confirm.setAttribute("aria-label", "Confirm " + chosen.label);
      confirm.appendChild(withCode(el("div", "confirm-text"), chosen.confirm));
      var yes = button("primary", "Confirm", "Confirm " + chosen.label);
      yes.disabled = busy;
      yes.addEventListener("click", function () { act("finding.act", { key: f.key, action: chosen.id }, f.key); });
      var no = button("quiet", "Cancel");
      no.addEventListener("click", function () { state.open = null; render(); });
      var buttons = el("div", "finding-controls");
      buttons.appendChild(yes);
      buttons.appendChild(no);
      confirm.appendChild(buttons);
      body.appendChild(confirm);
    }
    if (isOpen(f, "hide")) {
      var choices = el("div", "finding-controls finding-hide");
      choices.setAttribute("role", "group");
      choices.setAttribute("aria-label", "Hide " + f.title);
      [["day", "Hide for a day"], ["week", "Hide for a week"]].forEach(function (c) {
        var b = button("quiet", c[1]);
        b.disabled = busy;
        b.addEventListener("click", function () { act("finding.dismiss", { key: f.key, for: c[0] }, f.key); });
        choices.appendChild(b);
      });
      var cancel = button("quiet", "Cancel");
      cancel.addEventListener("click", function () { state.open = null; render(); });
      choices.appendChild(cancel);
      body.appendChild(choices);
    }
  }

  // Tools in use whose plan TokenOps does not read, muted, under the
  // plans. Not an alert: no badge, no colour, said in place. Connect… on a
  // row granted with the tool's own sign-in (r.grant) asks Go for the
  // daemon's consent and shows it with Allow and Not now; Allow has the
  // daemon grant exactly that, and the row says what happened. On any
  // other row it shows the command, what it needs and where to find it;
  // Copy command and Docs act on the row Go holds, never on text from
  // here; Don't show asks the daemon to stop suggesting it.
  function connectionsSection(main, v) {
    var rows = v.connections || [];
    if (!rows.length) return;
    var box = el("section", "connections");
    box.setAttribute("aria-label", "In use, plan not read");
    rows.forEach(function (r) {
      var open = state.connect === r.provider;
      var item = el("div", "connection");
      item.setAttribute("data-provider", r.provider);
      var line = el("div", "connection-line");
      line.appendChild(mark(r.provider, "connection-mark"));
      line.appendChild(el("span", "connection-label", r.label));
      var connect = button("quiet", open ? "Close" : "Connect…", "Connect " + name(r.provider));
      connect.setAttribute("aria-expanded", open ? "true" : "false");
      connect.addEventListener("click", function () { toggleConnect(r, open); });
      line.appendChild(connect);
      item.appendChild(line);
      if (open) item.appendChild(r.grant ? grantDetails(r) : commandDetails(r));
      box.appendChild(item);
    });
    main.appendChild(box);
  }

  // toggleConnect opens or closes a row's details; a grant row asks Go for
  // the daemon's consent first, so what is shown is what Allow grants.
  function toggleConnect(r, open) {
    state.connect = open ? null : r.provider;
    state.reveal = !open;
    state.copied = null;
    state.connecting = null;
    render();
    if (open || !r.grant) return;
    invoke("connection.consent", { provider: r.provider }).then(function (v) {
      state.reveal = true;
      show(v);
    }, function (err) {
      failed("connection.consent", err);
      state.view = state.view || {};
      state.view.error = "TokenOps couldn't look at " + name(r.provider) + "'s sign-in just now. Try again in a moment.";
      render();
    });
  }

  // grantDetails is the consent, as the CLI prints it before y/N, then
  // Allow and Not now; or, after Allow, what happened.
  function grantDetails(r) {
    var how = el("div", "connection-how connection-consent");
    if (r.seen) how.appendChild(el("div", "note", "Seen: " + r.seen));
    if (r.result) {
      var res = el("div", "connection-result" + (r.result.connected ? " ok" : " warn"), r.result.text);
      res.setAttribute("role", "status");
      how.appendChild(res);
      if (r.result.connected) return how;
    }
    if (!r.consent) {
      how.appendChild(el("div", "note", r.consent_error || "Looking at what it would read…"));
      if (r.consent_error) how.appendChild(hideControls(r));
      return how;
    }
    var c = r.consent;
    how.appendChild(el("div", "consent-heading", c.heading + "."));
    [["What is read", c.what], ["Sent only to", c.host], ["Stored", c.stored]].forEach(function (p) {
      var row = el("div", "consent-row");
      row.appendChild(el("span", "consent-label", p[0]));
      row.appendChild(el("span", "consent-text", p[1]));
      how.appendChild(row);
    });
    how.appendChild(el("div", "note", "The daemon reads it once now to check it with " + name(r.provider) +
      ", then afresh each time it polls. It never writes, refreshes or logs it."));
    if (r.consent.keychain) how.appendChild(el("div", "note consent-keychain", r.consent.keychain));
    var busy = state.connecting === r.provider;
    var controls = el("div", "finding-controls");
    var allow = button("primary", busy ? "Connecting…" : "Allow", "Allow TokenOps to read " + name(r.provider) + "'s own sign-in");
    allow.disabled = busy;
    allow.addEventListener("click", function () { allowConnect(r.provider); });
    controls.appendChild(allow);
    var later = button("quiet", "Not now");
    later.disabled = busy;
    later.addEventListener("click", function () { state.connect = null; render(); });
    controls.appendChild(later);
    how.appendChild(controls);
    return how;
  }

  // allowConnect has the daemon grant the consent Go holds for the row.
  function allowConnect(provider) {
    state.connecting = provider;
    render();
    invoke("connection.connect", { provider: provider }).then(function (v) {
      state.connecting = null;
      state.reveal = true;
      show(v);
    }, function (err) {
      failed("connection.connect", err);
      state.connecting = null;
      state.view = state.view || {};
      state.view.error = "That didn't go through, and nothing was granted. Try again in a moment.";
      render();
    });
  }

  // commandDetails is the one command for a row that needs something typed.
  function commandDetails(r) {
    var how = el("div", "connection-how");
    if (r.seen) how.appendChild(el("div", "note", "Seen: " + r.seen));
    how.appendChild(el("code", "connection-command", r.command));
    how.appendChild(el("div", "note", "Needs " + r.needs + (r.where ? ". " + r.where : "") + "."));
    var controls = el("div", "finding-controls");
    var copied = state.copied === r.provider;
    var copy = button(copied ? "quiet copied" : "primary", copied ? "Copied" : "Copy command", "Copy the command for " + name(r.provider));
    copy.addEventListener("click", function () { connectionAct("connection.copy", r.provider); });
    controls.appendChild(copy);
    if (r.docs) {
      var docs = button("quiet", "Docs");
      docs.addEventListener("click", function () {
        invoke("connection.docs", { provider: r.provider }).then(null, function (err) { failed("connection.docs", err); });
      });
      controls.appendChild(docs);
    }
    controls.appendChild(hideButton(r));
    how.appendChild(controls);
    return how;
  }

  function hideButton(r) {
    var hide = button("quiet", "Don't show", "Don't suggest " + name(r.provider) + " again");
    hide.addEventListener("click", function () { connectionAct("connection.dismiss", r.provider); });
    return hide;
  }

  function hideControls(r) {
    var controls = el("div", "finding-controls");
    controls.appendChild(hideButton(r));
    return controls;
  }

  // connectionAct copies a command or dismisses a tool; Go leaves what
  // happened in the note, and Copy command says Copied in place.
  function connectionAct(command, provider) {
    invoke(command, { provider: provider }).then(function (v) {
      if (command === "connection.dismiss") state.connect = null;
      if (command === "connection.copy") state.copied = provider;
      show(v);
    }, function (err) {
      failed(command, err);
      state.view = state.view || {};
      state.view.error = command === "connection.dismiss"
        ? "That didn't go through, and nothing was changed. Try again in a moment."
        : "Couldn't copy it. Select the command and copy it yourself.";
      render();
    });
  }

  // keepScroll keeps the details where the operator scrolled them across a
  // render, which rebuilds them, and brings an opened row's details into
  // view: a row near the bottom opened below the fold, where nothing showed
  // that it had.
  function keepScroll(main, top) {
    main.scrollTop = top;
    if (!state.connect || !state.reveal) return;
    state.reveal = false;
    var open = main.querySelector('.connection[data-provider="' + state.connect + '"]');
    if (open && open.scrollIntoView) open.scrollIntoView({ block: "nearest" });
  }

  function focus(selector) {
    var e = document.querySelector(selector);
    if (e) e.focus();
  }

  // act runs a finding command; Go leaves what happened in the note.
  function act(command, args, key) {
    state.busy = key;
    render();
    invoke(command, args).then(function (v) {
      state.busy = null;
      state.open = null;
      show(v);
    }, function (err) {
      failed(command, err);
      state.busy = null;
      state.view = state.view || {};
      state.view.error = command === "finding.act"
        ? "That didn't go through, and nothing was changed. Try again in a moment."
        : "The findings weren't hidden or shown. Try again in a moment.";
      render();
    });
  }

  // Decisions a boundary is waiting on (ADR 0014). Deny goes through the
  // daemon and never signs. Approve needs a person: with a presence key
  // enrolled (ADR 0015) it raises the Touch ID, Apple Watch or password
  // dialog and posts the signed answer; without one it opens a terminal
  // that asks. Go decides which, and says in the note what happened.
  function boundaryWaits(v) {
    var pending = (v.boundaries && v.boundaries.pending) || [];
    var box = document.getElementById("boundary-waits");
    box.textContent = "";
    box.hidden = !pending.length;
    if (box.hidden) return;
    var presence = (v.boundaries && v.boundaries.presence) || {};
    var inPerson = !!presence.key_id && presence.state !== "held";
    var needsPresence = inPerson || presence.approval === "presence" || presence.approval === "presence-strict";
    var head = el("h2", null, "Waiting on you across all plans");
    head.id = "waits-heading";
    var count = el("span", "count", String(pending.length));
    count.setAttribute("aria-hidden", "true");
    head.appendChild(count);
    box.appendChild(head);
    pending.forEach(function (p) {
      var item = el("div", "wait");
      item.appendChild(el("div", "finding-title", p.rule));
      item.appendChild(el("div", "note", p.crossed));
      var requirement = p.routed ? "needs approval from your organisation" :
        needsPresence ? "needs you in person" : "needs your approval";
      item.appendChild(el("div", "note", boundaryProgram(p.harness) + " · " + requirement));
      var actions = el("div", "wait-actions");
      if (p.routed) {
        // An organisation rule: its role answers in the team plane, not here.
        item.appendChild(el("div", "note", p.approve));
      } else {
        var approve = el("button", "wait-approve", inPerson ? "Approve" : "Approve…");
        approve.type = "button";
        approve.title = inPerson
          ? "Asks for Touch ID, your Apple Watch or your password, then approves this step"
          : "Opens a terminal that shows this and asks you to confirm";
        approve.addEventListener("click", function () {
          approve.disabled = true;
          approve.textContent = inPerson ? "Approving…" : "Opening…";
          answer("boundary.approve", p.id);
        });
        actions.appendChild(approve);
      }
      var deny = el("button", "wait-deny", "Deny");
      deny.type = "button";
      deny.addEventListener("click", function () { answer("boundary.deny", p.id); });
      actions.appendChild(deny);
      item.appendChild(actions);
      box.appendChild(item);
    });
  }

  function boundaryProgram(id) {
    if (id === "claude-code") return "Claude Code";
    if (id === "codex") return name("openai");
    if (id === "opencode" || id === "cursor") return name(id);
    return id || "TokenOps";
  }

  function answer(command, id) {
    invoke(command, { id: id }).then(show, function (err) {
      failed(command, err);
      state.view = state.view || {};
      state.view.error = command === "boundary.approve"
        ? "No terminal opened. Approve it yourself: tokenops approve " + id + " --confirm"
        : "The denial didn't go through. Try again in a moment.";
      render();
    });
  }

  // While a read is in progress the panel keeps what it shows and says,
  // after a second, how long it has been fetching.
  function loading() {
    var v = state.view, box = document.getElementById("loading");
    var since = v ? (v.loading_since ? Date.parse(v.loading_since) : 0) : Date.now() - 1000;
    var secs = since ? Math.floor((Date.now() - since) / 1000) : 0;
    box.hidden = !since || secs < 1;
    if (box.hidden) return;
    var text = "Fetching your usage…";
    if (secs >= 3) text = "Fetching your usage… " + secs + "s";
    if (secs >= 15) text = "This is taking a while: " + secs + "s so far." +
      (v && v.glance ? " What you see is from before." : "");
    document.getElementById("loading-text").textContent = text;
  }
  setInterval(loading, 1000);

  function refreshButton() {
    var busy = state.refreshing || !!(state.view && state.view.refreshing);
    var b = document.getElementById("refresh");
    b.classList.toggle("busy", busy);
    b.setAttribute("aria-busy", busy ? "true" : "false");
    document.getElementById("refresh-label").textContent = busy ? "Refreshing…" : "Refresh";
  }

  function render() {
    var v = state.view || {};
    loading();
    refreshButton();
    var error = document.getElementById("error");
    var head = (v.glance && v.glance.plan_headroom) || {};
    var msg = v.error || (head.error ? (head.hint || head.error) : "");
    error.hidden = !msg;
    error.textContent = msg;
    error.classList.toggle("waiting", !!(v.error && v.waiting));
    var note = document.getElementById("note");
    note.hidden = !v.note;
    note.textContent = v.note || "";
    note.classList.toggle("warn", !!v.note_warn);
    var reports = (head.reports || []).slice().sort(function (a, b) { return busiest(b) - busiest(a); });
    if (!reports.some(function (r) { return r.provider === state.selected; }) && reports.length) {
      state.selected = reports[0].provider;
    }
    boundaryWaits(v);
    tabs(reports, v);
    var main = document.getElementById("detail"), top = main.scrollTop;
    var onDaily = (document.activeElement || {}).id === "daily-counts";
    var sel = reports.filter(function (r) { return r.provider === state.selected; })[0];
    if (reports.length > 1) {
      main.setAttribute("role", "tabpanel");
      main.setAttribute("aria-labelledby", tabID(sel.provider));
    } else {
      main.removeAttribute("role");
      main.removeAttribute("aria-labelledby");
    }
    if (sel) detail(sel, v); else main.textContent = "";
    connectionsSection(main, v);
    coachFindings(main, v);
    keepScroll(main, top);
    if (onDaily) focus("#daily-counts");
    var version = document.getElementById("version");
    version.textContent = v.version_line || "";
    version.hidden = !v.version_line;
    var select = document.getElementById("preset");
    if (v.coach) {
      var custom = document.getElementById("preset-custom");
      if (v.coach.preset) {
        if (custom) custom.remove();
        select.value = v.coach.preset;
      } else if (!custom) {
        custom = el("option", "", "Custom");
        custom.id = "preset-custom";
        custom.disabled = true;
        custom.selected = true;
        select.insertBefore(custom, select.firstChild);
      }
    }
    presetHelp(v, select.value);
  }

  // presetHelp says in one line what the chosen preset does, from the
  // daemon's preset definitions (GET /api/coach presets).
  function presetHelp(v, chosen) {
    var help = document.getElementById("preset-help");
    var presets = (v.coach && v.coach.presets) || [];
    var p = presets.filter(function (x) { return x.name === chosen; })[0];
    var text = "";
    if (p) text = p.summary.charAt(0).toUpperCase() + p.summary.slice(1) + ".";
    else if (v.coach && !v.coach.preset && presets.length) text = "Tuned by hand: `tokenops coach` shows each power.";
    help.textContent = "";
    withCode(help, text);
    help.hidden = !text;
  }

  function show(v) { state.view = v; render(); }

  window.vitra.on("glance.update", show);
  // Rejections are logged; the panel says what happened in words.
  function failed(what, err) {
    if (window.console) console.error(what, err);
  }
  render();
  invoke("glance.follow").then(show, function (err) {
    failed("glance.follow", err);
    show({ error: "Your usage couldn't be fetched just now. TokenOps will try again in a minute." });
  });
  document.getElementById("preset").addEventListener("change", function (e) {
    presetHelp(state.view || {}, e.target.value);
    invoke("coach.preset", { preset: e.target.value }).then(show, function (err) {
      failed("coach.preset", err);
      state.view = state.view || {};
      state.view.error = "The coach setting wasn't changed. Try again in a moment.";
      render();
    });
  });
  // Refresh asks the daemon's readers to poll now; re-reading alone would
  // return the readings the daemon already had.
  function refresh() {
    if (state.refreshing || (state.view && state.view.refreshing)) return;
    state.refreshing = true;
    refreshButton();
    invoke("sources.refresh").then(function (v) {
      state.refreshing = false;
      show(v);
    }, function (err) {
      failed("sources.refresh", err);
      state.refreshing = false;
      state.view = state.view || {};
      state.view.error = "Refresh didn't go through. TokenOps refreshes on its own every minute.";
      render();
    });
  }
  document.getElementById("refresh").addEventListener("click", refresh);
  document.getElementById("close").addEventListener("click", function () { invoke("panel.close"); });
  document.addEventListener("keydown", function (e) {
    if (e.key === "Escape") invoke("panel.close");
    if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "r") {
      e.preventDefault();
      refresh();
    }
  });
})();
