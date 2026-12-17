// Renders the tray panel (frontend/panel.js) against a glance read from
// stdin, in a minimal DOM, and prints the selected plan's pane as text: one
// line per element that holds text, indented by depth. stdin is a glance, or
// a whole view (with "glance", "costs", "findings" and so on). With
// RENDER_JSON=1 it prints what the tests check by structure instead: the
// stat tiles, the tabs, the pane's role and the reading's age.
// RENDER_STYLES=1 adds each bar's drawn width and tick to the text;
// RENDER_AGE_MIN sets how many minutes old the reading is. render_test.go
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
    addEventListener() {},
    focus() {},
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
};

// stdin is a glance, or a whole view ({"glance": …, "costs": …}) when the
// pane's usage tiles are under test. RENDER_AGE_MIN sets how many minutes
// old the reading is.
const input = JSON.parse(fs.readFileSync(0, "utf8"));
const view = Object.assign({}, input.glance ? input : { glance: input },
  { updated: new Date(Date.now() - (+process.env.RENDER_AGE_MIN || 0) * 60000).toISOString() });
// RENDER_STYLES=1 also prints each bar's width and tick position, and the
// tabs' bars, so a test can see what the meters draw.
const styles = process.env.RENDER_STYLES === "1";
const window = {
  TOKENOPS_PROVIDERS: {},
  vitra: {
    on() {},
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
  if (!leaf) e.children.forEach((c) => dump(c, depth + 1, out));
}

function all(e, cls, out) {
  if (e.className.split(" ").includes(cls)) out.push(e);
  e.children.forEach((c) => all(c, cls, out));
  return out;
}

function structure() {
  const detail = document.getElementById("detail");
  const one = (e, cls) => all(e, cls, [])[0];
  return {
    tiles: all(detail, "stat", []).map((s) => {
      const value = one(s, "stat-value");
      return { label: one(s, "stat-label").textContent, value: value.textContent, title: value.title || "" };
    }),
    tabs: document.getElementById("tabs").children.map((b) => {
      const fill = one(b, "mini-fill");
      return {
        name: one(b, "tab-name").ownText, label: b.attrs["aria-label"] || "", controls: b.attrs["aria-controls"] || "",
        id: b.id, tabindex: b.attrs.tabindex || "", mini: { className: fill.className, width: fill.style.width || "" },
      };
    }),
    pane: { role: detail.attrs.role || "", labelledby: detail.attrs["aria-labelledby"] || "" },
    updated: (one(detail, "updated") || { textContent: "", className: "" }).textContent,
    updatedClass: (one(detail, "updated") || { className: "" }).className,
  };
}

setImmediate(() => {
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
