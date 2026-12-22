// Runs the served target-dialog.js against the few DOM parts it uses. Usage: node target-dialog.test.js SCRIPT
"use strict";
const assert = require("node:assert");
const fs = require("node:fs");
const vm = require("node:vm");

const source = fs.readFileSync(process.argv[2], "utf8");

class El {
  constructor(tag, attrs = {}) {
    Object.assign(this, { tag, children: [], parent: null, listeners: {}, dataset: {}, value: "", hidden: false });
    Object.keys(attrs).forEach((k) => this.setAttribute(k, attrs[k]));
  }
  setAttribute(k, v) {
    this[k === "class" ? "className" : k] = String(v);
  }
  set textContent(t) { this.text = t; this.children = []; }
  get textContent() { return (this.text || "") + this.children.map((c) => c.textContent).join(""); }
  appendChild(c) { c.parent = this; this.children.push(c); return c; }
  replaceChildren() { this.text = ""; this.children = []; }
  after(n) {
    n.parent = this.parent;
    this.parent.children.splice(this.parent.children.indexOf(this) + 1, 0, n);
  }
  addEventListener(type, fn) { this.listeners[type] = fn; }
  all() { return this.children.flatMap((c) => [c, ...c.all()]); }
  matches(sel) {
    return sel[0] === "." ? (this.className || "").split(" ").includes(sel.slice(1)) : this.tag === sel;
  }
  closest(sel) { return this.matches(sel) ? this : this.parent && this.parent.closest(sel); }
  querySelectorAll(sel) { return this.all().filter((n) => n.matches(sel)); }
  get elements() { return this.all().filter((n) => n.tag === "input" && n.name); }
}

const entries = ["a", "b", "c"].map((n) => (
  { target: "shelf/" + n, name: "Shelf " + n, kind: "shelf", excludable: true }));

// open builds the form, runs the script and opens the panel with the list of the provider.
async function open(targets, exclude, multiple = true, refusal = null) {
  const form = new El("form");
  const fields = {};
  for (const [name, value] of [["targets", targets], ["exclude", exclude]]) {
    const field = form.appendChild(new El("div", { class: "field" }));
    fields[name] = field.appendChild(new El("input", { id: name, name }));
    fields[name].value = value;
  }
  const root = form.appendChild(new El("div", { id: "target-dialog" }));
  Object.assign(root.dataset, { excludes: "true", multiple: String(multiple), levels: '{"":["shelf"]}', listUrl: "/run/list",
    overviewUrl: "/run/" });
  vm.runInNewContext(source, {
    document: {
      getElementById: (id) => form.all().find((n) => n.id === id) || null,
      createElement: (tag) => new El(tag),
      createTextNode: (text) => Object.assign(new El("#text"), { text }),
    },
    fetch: async () => ({ ok: !refusal, headers: { get: () => "application/json" },
      json: async () => (refusal ? { error: refusal } : { entries }) }),
    URLSearchParams, setTimeout, clearTimeout,
  });
  const buttons = (text) => root.all().filter((n) => n.tag === "button" && n.textContent === text);
  const page = {
    root, form, targets: fields.targets, exclude: fields.exclude,
    click: (text, row = 0) => buttons(text)[row].listeners.click(),
    tick: (row) => {
      const box = root.all().filter((n) => n.type === "checkbox")[row];
      box.checked = true;
      box.listeners.change();
    },
  };
  page.click("Choose target from the provider");
  await new Promise(setImmediate);
  if (!refusal) assert.strictEqual(buttons("Add").length, entries.length, "the list is shown");
  return page;
}

(async () => {
  let p = await open("", "");
  p.click("Add", 1);
  assert.strictEqual(p.targets.value, "shelf/b", "Add takes one target");
  assert.strictEqual(p.form.elements.find((f) => f.name === "label_shelf/b").value, "Shelf b");

  p = await open("shelf/a", "");
  p.tick(0);
  p.tick(2);
  p.click("Add selected");
  assert.strictEqual(p.targets.value, "shelf/a, shelf/c", "Add selected keeps an entry once");

  p = await open("shelf/a, shelf/b", "");
  p.click("Add as exclusion", 0);
  assert.strictEqual(p.exclude.value, "shelf/a", "Add as exclusion takes one exclusion");
  assert.strictEqual(p.targets.value, "shelf/b", "an exclusion leaves the targets");

  p = await open("", "shelf/b");
  p.tick(1);
  p.tick(2);
  p.click("Add selected as exclusions");
  assert.strictEqual(p.exclude.value, "shelf/b, shelf/c", "Add selected as exclusions keeps an entry once");

  p = await open("shelf/a", "", false);
  p.click("Add", 1);
  assert.strictEqual(p.targets.value, "shelf/b", "a single target is replaced");

  p = await open("", "", true, { code: "admin-required", message: "no approval" });
  const link = p.root.all().find((n) => n.tag === "a");
  assert.strictEqual(link.href, "/run/", "the hint links the overview of this run");
})().catch((err) => {
  console.error(err);
  process.exit(1);
});
