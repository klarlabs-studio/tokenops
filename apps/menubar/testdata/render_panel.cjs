// Renders the tray panel (frontend/panel.js) against a glance read from
// stdin, in a minimal DOM, and prints the selected plan's pane as text: one
// line per element that holds text, indented by depth. stdin is a glance, or
// a whole view (with "glance", "costs", "findings" and so on). With
// RENDER_JSON=1 it prints what the tests check by structure instead: the
// stat tiles, the tabs, the pane's role and the reading's age.
// RENDER_STYLES=1 adds each bar's drawn width and tick to the text;
// RENDER_AGE_MIN sets how many minutes old the reading is, and
// RENDER_UNFOLD_DAILY unfolds the table of days before one more reading.
// render_test.go
// runs it with node; it is not shipped.
"use strict";

const fs = require("fs");
const path = require("path");

function element(tag) {
  const e = {
    tagName: tag, children: [], parentNode: null, attrs: {}, style: {}, ownText: "",
    className: "", hidden: false, disabled: false, selected: false, value: "", id: "",
    classList: {
      add(c) { if (!e.className.split(" ").includes(c)) e.className = (e.className + " " + c).trim(); },
      remove(c) { e.className = e.className.split(" ").filter((x) => x !== c).join(" "); },
      toggle(c, on) { (on === undefined ? !this.contains(c) : on) ? this.add(c) : this.remove(c); },
      contains(c) { return e.className.split(" ").includes(c); },
    },
    appendChild(c) { c.parentNode = e; e.children.push(c); return c; },
    insertBefore(c, ref) {
      const i = e.children.indexOf(ref);
      c.parentNode = e;
      e.children.splice(i < 0 ? e.children.length : i, 0, c);
      return c;
    },
    remove() { if (e.parentNode) e.parentNode.children = e.parentNode.children.filter((x) => x !== e); },
    setAttribute(k, v) { e.attrs[k] = String(v); },
    getAttribute(k) { return e.attrs[k]; },
    removeAttribute(k) { delete e.attrs[k]; },
    listeners: {},
    addEventListener(type, fn) { e.listeners[type] = fn; },
    focus() { document.activeElement = e; },
    get firstChild() { return e.children[0] || null; },
    get textContent() { return e.ownText + e.children.map((c) => c.textContent).join(""); },
    set textContent(t) { e.children = []; e.ownText = t == null ? "" : String(t); },
  };
  return e;
}

const byId = {};
const document = {
  createElement: element,
  createTextNode(t) { const n = element("#text"); n.ownText = String(t); return n; },
  getElementById(id) { if (!byId[id]) { byId[id] = element("div"); byId[id].id = id; } return byId[id]; },
  addEventListener() {},
  querySelector(selector) {
    const find = (e) => e.id && "#" + e.id === selector ? e : e.children.map(find).find(Boolean);
    return find(panel) || null;
  },
};
const panel = element("div");
const html = fs.readFileSync(path.join(__dirname, "..", "frontend", "index.html"), "utf8");
for (const [, tag, id, attrs] of html.matchAll(/<(\w+) id="(boundary-waits|tabs|detail)"([^>]*)>/g)) {
  const node = document.getElementById(id);
  node.tagName = tag;
  for (const [, key, value] of attrs.matchAll(/([\w-]+)="([^"]*)"/g)) node.setAttribute(key, value);
  node.className = node.attrs.class || "";
  node.hidden = /\bhidden\b/.test(attrs);
  panel.appendChild(node);
}

// stdin is a glance, or a whole view ({"glance": …, "costs": …}) when the
// pane's usage tiles are under test. RENDER_AGE_MIN sets how many minutes
// old the reading is.
const input = JSON.parse(fs.readFileSync(0, "utf8"));
if (process.env.RENDER_NOW) Date.now = () => Date.parse(process.env.RENDER_NOW);
const view = Object.assign({}, input.glance ? input : { glance: input },
  { updated: new Date(Date.now() - (+process.env.RENDER_AGE_MIN || 0) * 60000).toISOString() });
if (process.env.RENDER_SECOND_PLAN) {
  view.glance.plan_headroom.reports.push({ provider: "second-plan" });
}
if (process.env.RENDER_PINNED) view.ring = process.env.RENDER_PINNED;
if (process.env.RENDER_PRESENCE) {
  view.boundaries.presence = { key_id: "test-key", state: "enforced", approval: "presence-strict" };
}
if (process.env.RENDER_MODEL) view.costs.fireworks.top_model = process.env.RENDER_MODEL;
// RENDER_STYLES=1 also prints each bar's width and tick position, and the
// tabs' bars, so a test can see what the meters draw.
const styles = process.env.RENDER_STYLES === "1";
let update;
const window = {
  TOKENOPS_PROVIDERS: {},
  vitra: {
    on(_, fn) { update = fn; },
    invoke(command) {
      if (command === "glance.follow") return Promise.resolve(view);
      return new Promise(() => {});
    },
  },
};
// panel.js is a browser script: it reads window, document and localStorage as
// globals. Provide them, then load it as Node loads any module of this repo.
Object.assign(globalThis, {
  window, document,
  localStorage: { getItem() { return null; }, setItem() {} },
});
if (process.env.RENDER_JSON) require(path.join(__dirname, "..", "frontend", "providers.js"));
require(path.join(__dirname, "..", "frontend", "panel.js"));

function dump(e, depth, out) {
  if (e.hidden) return;
  const leaf = e.children.every((c) => c.tagName === "#text");
  const own = leaf ? e.textContent : e.ownText;
  if (own.trim()) out.push("  ".repeat(depth) + own.trim());
  if (styles) {
    const drawn = ["width", "left", "height"].filter((k) => e.style[k] !== undefined).map((k) => k + "=" + e.style[k]);
    if (drawn.length) out.push("  ".repeat(depth) + "[" + e.className + " " + drawn.join(" ") + "]");
  }
  if (e.tagName === "details" && !e.open) {
    if (e.firstChild) dump(e.firstChild, depth + 1, out);
    return;
  }
  if (!leaf) e.children.forEach((c) => dump(c, depth + 1, out));
}

function all(e, cls, out) {
  if (e.className.split(" ").includes(cls)) out.push(e);
  e.children.forEach((c) => all(c, cls, out));
  return out;
}

function tags(e, tag) {
  return (e.tagName === tag ? [e] : []).concat(e.children.flatMap((c) => tags(c, tag)));
}

function structure() {
  const detail = document.getElementById("detail");
  const nav = document.getElementById("tabs");
  const one = (e, cls) => all(e, cls, [])[0];
  const model = one(detail, "top-model");
  const chart = one(detail, "chart");
  const data = one(detail, "chart-data");
  const waits = one(panel, "waits");
  const ring = one(detail, "ring-choice");
  const unpin = ring && one(ring, "link");
  return {
    tiles: all(detail, "stat", []).map((s) => {
      const value = one(s, "stat-value");
      return { label: one(s, "stat-label").textContent, value: value.textContent, title: value.title || "" };
    }),
    tabs: nav.children.map((b) => {
      const fill = one(b, "mini-fill");
      return {
        name: one(b, "tab-name").ownText, label: b.attrs["aria-label"] || "", controls: b.attrs["aria-controls"] || "",
        id: b.id, tabindex: b.attrs.tabindex || "", mini: { className: fill.className, width: fill.style.width || "" },
      };
    }),
    tabsHidden: nav.hidden,
    pane: { role: detail.attrs.role || "", labelledby: detail.attrs["aria-labelledby"] || "",
      firstTag: detail.firstChild && detail.firstChild.tagName },
    order: panel.children.filter((c) => !c.hidden).map((c) => c.id),
    waits: waits && !waits.hidden ? {
      label: waits.attrs["aria-labelledby"],
      headingID: waits.firstChild.id,
      heading: waits.firstChild.ownText,
      notes: all(waits, "wait", []).map((w) => w.children[2].textContent),
    } : undefined,
    model: model && {
      text: model.children.length ? model.ownText + model.firstChild.textContent : model.textContent,
      title: (model.firstChild || model).title,
      spokenID: (one(model, "visually-hidden") || {}).textContent,
    },
    chart: chart && {
      label: chart.attrs["aria-label"],
      today: chart.children.at(-1).title,
      rows: data && tags(data, "tbody").flatMap((b) => b.children.map((r) => r.children.map((c) => c.textContent))),
      open: !!(data && data.open),
      focused: !!(data && document.activeElement === data.firstChild),
      disclosure: data && data.tagName === "details" && data.firstChild.tagName === "summary",
    },
    unpin: unpin && { text: unpin.textContent, name: unpin.attrs["aria-label"] || unpin.textContent },
    updated: (one(detail, "updated") || { textContent: "", className: "" }).textContent,
    updatedClass: (one(detail, "updated") || { className: "" }).className,
  };
}

setImmediate(() => {
  // RENDER_UNFOLD_DAILY=1 opens the table of days, then a new reading comes.
  if (process.env.RENDER_UNFOLD_DAILY) {
    const data = all(document.getElementById("detail"), "chart-data", [])[0];
    data.open = true;
    data.listeners.toggle();
    data.firstChild.focus();
    update(view);
  }
  if (process.env.RENDER_JSON) {
    process.stdout.write(JSON.stringify(structure(), null, 1) + "\n", () => process.exit(0));
    return;
  }
  const out = [];
  if (styles) document.getElementById("tabs").children.forEach((c) => dump(c, 0, out));
  // The pane's head carries the reading's age, which changes each run.
  document.getElementById("detail").children.filter((c) => c.tagName !== "header").forEach((c) => dump(c, 0, out));
  process.stdout.write(out.join("\n") + "\n", () => process.exit(0));
});
