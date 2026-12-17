// Renders the tray panel (frontend/panel.js) against a glance read from
// stdin, in a minimal DOM, and prints the selected plan's pane as text: one
// line per element that holds text, indented by depth. render_test.go runs
// it with node; it is not shipped.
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
// pane's usage tiles are under test.
const input = JSON.parse(fs.readFileSync(0, "utf8"));
const view = Object.assign({ updated: new Date().toISOString() }, input.glance ? input : { glance: input });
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

setImmediate(() => {
  const out = [];
  if (styles) document.getElementById("tabs").children.forEach((c) => dump(c, 0, out));
  // The pane's head carries the reading's age, which changes each run.
  document.getElementById("detail").children.filter((c) => c.tagName !== "header").forEach((c) => dump(c, 0, out));
  process.stdout.write(out.join("\n") + "\n", () => process.exit(0));
});
