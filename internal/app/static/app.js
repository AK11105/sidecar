// The Sidecar app. Plain JavaScript, no build step: Sidecar serves this file
// itself, and it talks to Sidecar's own API with your token.
"use strict";

const TOKEN_KEY = "sidecar_token";
const S = { token: null, page: "overview", cfg: null, status: null, models: [], stopped: false };

// ---------- tiny DOM helper (text is always set as text, never as HTML) ----------
function h(tag, attrs, ...kids) {
  const el = document.createElement(tag);
  for (const [k, v] of Object.entries(attrs || {})) {
    if (v === null || v === undefined || v === false) continue;
    if (k.startsWith("on")) el.addEventListener(k.slice(2), v);
    else if (k === "class") el.className = v;
    else if (k === "value") el.value = v;
    else if (k === "checked") el.checked = !!v;
    else el.setAttribute(k, v === true ? "" : v);
  }
  for (const kid of kids.flat()) {
    if (kid === null || kid === undefined || kid === false) continue;
    el.append(kid instanceof Node ? kid : document.createTextNode(String(kid)));
  }
  return el;
}
const $ = (sel, root = document) => root.querySelector(sel);

function toast(msg, bad) {
  let box = $("#toasts");
  if (!box) { box = h("div", { id: "toasts" }); document.body.append(box); }
  const t = h("div", { class: "toast" + (bad ? " bad" : "") }, msg);
  box.append(t);
  setTimeout(() => t.remove(), bad ? 7000 : 3200);
}

async function copy(text, what) {
  try { await navigator.clipboard.writeText(text); toast((what || "Text") + " copied"); }
  catch { toast("Couldn't copy. Select it and copy it by hand.", true); }
}

// ---------- API ----------
class ApiError extends Error { constructor(msg, status) { super(msg); this.status = status; } }

async function api(method, path, body) {
  let resp;
  try {
    resp = await fetch(path, {
      method,
      headers: Object.assign({ Authorization: "Bearer " + S.token }, body !== undefined ? { "Content-Type": "application/json" } : {}),
      body: body !== undefined ? JSON.stringify(body) : undefined,
    });
  } catch {
    throw new ApiError("Sidecar isn't answering.", 0);
  }
  const text = await resp.text();
  let data = null;
  try { data = text ? JSON.parse(text) : null; } catch { data = text; }
  if (!resp.ok) {
    const msg = (data && data.error && (data.error.message || data.error)) || (typeof data === "string" && data) || resp.statusText;
    if (resp.status === 401) { showLogin("That token didn't work. It may have changed."); }
    throw new ApiError(String(msg).trim(), resp.status);
  }
  return { data, headers: resp.headers };
}
const get = (p) => api("GET", p).then((r) => r.data);

async function waitForSidecar(seconds) {
  for (let i = 0; i < seconds * 2; i++) {
    await new Promise((r) => setTimeout(r, 500));
    try { await get("/sidecar/health"); return true; } catch {}
  }
  return false;
}

// ---------- startup ----------
function readToken() {
  const m = location.hash.match(/token=([^&]+)/);
  if (m) {
    localStorage.setItem(TOKEN_KEY, decodeURIComponent(m[1]));
    history.replaceState(null, "", location.pathname);
  }
  return localStorage.getItem(TOKEN_KEY);
}

async function start() {
  S.token = readToken();
  if (!S.token) return showLogin();
  try {
    await refresh();
    render();
    setInterval(pollStatus, 10000);
  } catch (e) {
    if (e.status !== 401) showDown(e.message);
  }
}

async function refresh() {
  const [cfg, status] = await Promise.all([get("/sidecar/admin/config"), get("/sidecar/status")]);
  S.cfg = cfg; S.status = status;
}

async function pollStatus() {
  if (S.stopped) return;
  try { S.status = await get("/sidecar/status"); const f = $("#foot"); if (f) f.replaceWith(footer()); }
  catch { /* shown on the next action */ }
}

function showLogin(why) {
  localStorage.removeItem(TOKEN_KEY);
  const input = h("input", { type: "password", placeholder: "sc-…", autocomplete: "off" });
  const go = () => {
    const v = input.value.trim();
    if (!v) return;
    localStorage.setItem(TOKEN_KEY, v);
    location.reload();
  };
  input.addEventListener("keydown", (e) => { if (e.key === "Enter") go(); });
  $("#root").replaceChildren(h("div", { class: "center" }, h("div", { class: "card login stack" },
    h("img", { src: "logo.svg", alt: "" }),
    h("h1", {}, "Sidecar"),
    h("p", { class: "muted" }, why || "Paste your Sidecar token to open the app."),
    input,
    h("button", { class: "b primary", onclick: go }, "Open"),
    h("p", { class: "hint" }, "Run ", h("code", {}, "sidecar token"), " in a terminal to see it, or open the app with ", h("code", {}, "sidecar app"), ", which signs you in for you."),
  )));
  input.focus();
}

function showDown(msg, stopped) {
  S.stopped = true;
  $("#root").replaceChildren(h("div", { class: "center" }, h("div", { class: "card login stack" },
    h("img", { src: "logo.svg", alt: "" }),
    h("h1", {}, stopped ? "Sidecar is stopped" : "Sidecar isn't answering"),
    h("p", { class: "muted" }, stopped ? "Your projects can't reach it until it starts again." : (msg || "")),
    h("p", {}, "Start it again with ", h("code", {}, "sidecar app"), " or ", h("code", {}, "sidecar start"), "."),
    h("button", { class: "b", onclick: () => location.reload() }, "Try again"),
  )));
}

async function handover(title, note) {
  const box = h("div", { class: "overlay" }, h("div", { class: "modal stack" },
    h("h2", {}, h("span", { class: "spin" }), "  ", title), h("p", { class: "muted" }, note)));
  document.body.append(box);
  await new Promise((r) => setTimeout(r, 1200));
  const ok = await waitForSidecar(25);
  box.remove();
  if (!ok) return showDown("Sidecar didn't come back. Its log may say why.");
  await refresh(); render();
}

// ---------- shell ----------
const PAGES = [
  ["overview", "◉", "Overview"],
  ["providers", "⇄", "Providers"],
  ["try", "▶", "Try it"],
  ["presets", "☰", "Presets"],
  ["sessions", "❝", "Sessions"],
  ["usage", "▤", "Usage"],
  ["connect", "</>", "Connect a project"],
  ["settings", "⚙", "Settings"],
];

function footer() {
  const st = S.status || {};
  const paused = (st.adapters || []).filter((a) => a.cooling_until).length;
  return h("div", { class: "foot", id: "foot" },
    h("div", {}, h("span", { class: "dot", style: "color:#4ade80" }), "Running · ", st.version || ""),
    h("div", {}, location.host),
    paused ? h("div", { style: "color:#fbbf24" }, paused + " provider" + (paused > 1 ? "s" : "") + " paused") : null);
}

function render() {
  const nav = h("div", { class: "nav" }, PAGES.map(([id, ico, label]) =>
    h("button", { class: S.page === id ? "on" : "", onclick: () => go(id) }, h("span", { class: "ico" }, ico), label)));
  const main = h("main", {});
  $("#root").replaceChildren(h("div", { class: "shell" },
    h("aside", { class: "side" }, h("div", { class: "brand" }, h("img", { src: "logo.svg", alt: "" }), "Sidecar"), nav, footer()),
    main));
  const page = { overview, providers, tryIt, presets, sessions, usage, connect, settings }[S.page === "try" ? "tryIt" : S.page];
  page(main).catch((e) => main.append(h("div", { class: "banner warn" }, e.message)));
}

function go(id) { S.page = id; history.replaceState(null, "", "#" + id); render(); window.scrollTo(0, 0); }

function header(title, sub) { return [h("h1", {}, title), sub ? h("p", { class: "sub" }, sub) : null]; }

function modal(title, body, actions) {
  const close = () => box.remove();
  const box = h("div", { class: "overlay", onclick: (e) => { if (e.target === box) close(); } },
    h("div", { class: "modal" }, h("h2", {}, title), body, h("div", { class: "row end" }, actions(close))));
  document.body.append(box);
  const first = box.querySelector("input, textarea, select");
  if (first) first.focus();
  return close;
}

async function busy(btn, fn) {
  const label = btn.textContent;
  btn.disabled = true; btn.replaceChildren(h("span", { class: "spin" }), " ", label);
  try { return await fn(); }
  catch (e) { toast(e.message, true); }
  finally { btn.disabled = false; btn.textContent = label; }
}

function codeBox(text) {
  return h("div", { class: "codebox" }, h("pre", { class: "code" }, text),
    h("button", { class: "b sm copy", onclick: () => copy(text, "Code") }, "Copy"));
}

function field(label, input, hint) { return h("div", {}, h("label", { class: "f" }, label), input, hint ? h("div", { class: "hint" }, hint) : null); }

// ---------- overview ----------
async function overview(main) {
  const cfg = S.cfg, st = S.status;
  main.append(...header("Overview", "Sidecar is running. Your projects reach your AI plans through it."));
  if (!cfg.adapters.length) {
    main.append(h("div", { class: "banner accent" },
      h("div", { style: "flex:1" }, h("b", {}, "Add your first provider. "), "Connect Claude Code, Codex, a local model or an API key, and Sidecar is ready to use."),
      h("button", { class: "b primary", onclick: () => go("providers") }, "Add a provider")));
  }
  st.adapters = st.adapters || []; st.presets = st.presets || [];
  const paused = st.adapters.filter((a) => a.cooling_until);
  for (const a of paused) {
    main.append(h("div", { class: "banner warn" }, h("span", { class: "pill warn" }, "Paused"),
      h("span", {}, a.name + " hit its plan's usage limit. Sidecar tries it again at " + new Date(a.cooling_until).toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" }) + "; other providers keep working.")));
  }
  const base = location.origin;
  const tokenCode = h("code", {}, "•".repeat(24));
  let shown = false;
  const showBtn = h("button", { class: "b sm", onclick: () => { shown = !shown; tokenCode.textContent = shown ? S.token : "•".repeat(24); showBtn.textContent = shown ? "Hide" : "Show"; } }, "Show");
  main.append(h("div", { class: "grid g3" },
    h("div", { class: "card" }, h("div", { class: "muted small" }, "Status"), h("div", { class: "big", style: "color:var(--ok)" }, "Running"),
      h("div", { class: "muted small" }, "Up " + dur(cfg.uptime_s) + " · " + (cfg.as_service ? "started at login" : cfg.log_file ? "in the background" : "in a terminal"))),
    h("div", { class: "card" }, h("div", { class: "muted small" }, "Providers"), h("div", { class: "big" }, String(cfg.adapters.length)),
      h("div", { class: "muted small" }, cfg.default_adapter ? "Default: " + cfg.default_adapter : "None yet")),
    h("div", { class: "card" }, h("div", { class: "muted small" }, "Presets and sessions"), h("div", { class: "big" }, st.presets.length + " · " + st.sessions),
      h("div", { class: "muted small" }, "Saved setups · conversations"))));
  main.append(h("div", { class: "card" }, h("h2", {}, "Your local API"),
    h("dl", { class: "kv" },
      h("dt", {}, "Base URL"), h("dd", {}, h("div", { class: "secret" }, h("code", {}, base), h("button", { class: "b sm", onclick: () => copy(base, "Base URL") }, "Copy"))),
      h("dt", {}, "Token"), h("dd", {}, h("div", { class: "secret" }, tokenCode, showBtn, h("button", { class: "b sm", onclick: () => copy(S.token, "Token") }, "Copy")))),
    h("p", { class: "hint" }, "Use the token as the API key in the Anthropic or OpenAI SDK. ", h("a", { href: "#connect", onclick: (e) => { e.preventDefault(); go("connect"); } }, "See code for your project"), ".")));
  if (st.adapters.length) {
    main.append(h("div", { class: "card" }, h("div", { class: "row between" }, h("h2", {}, "Providers"), h("button", { class: "b sm", onclick: () => go("providers") }, "Manage")),
      h("table", {}, h("tbody", {}, st.adapters.map((a) => h("tr", {},
        h("td", {}, h("b", {}, a.name), a.name === cfg.default_adapter ? h("span", { class: "pill accent", style: "margin-left:8px" }, "default") : null),
        h("td", { class: "muted" }, typeLabel(adapterType(a.name))),
        h("td", { class: "num" }, a.cooling_until ? h("span", { class: "pill warn" }, "Paused") : h("span", { class: "pill ok" }, h("span", { class: "dot" }), "Ready"))))))));
  }
}

function dur(s) {
  if (s < 60) return s + "s";
  if (s < 3600) return Math.floor(s / 60) + " min";
  if (s < 86400) return Math.floor(s / 3600) + " h " + Math.floor((s % 3600) / 60) + " min";
  return Math.floor(s / 86400) + " d " + Math.floor((s % 86400) / 3600) + " h";
}
function adapterType(name) { const a = S.cfg.adapters.find((x) => x.name === name); return a ? a.type : ""; }
function typeLabel(t) { return { "claude-code": "Claude Code · your Claude plan", codex: "Codex · your ChatGPT plan", "openai-compatible": "OpenAI-compatible API" }[t] || t; }

// ---------- providers ----------
async function providers(main) {
  main.append(...header("Providers", "Where Sidecar sends requests. Model names start with the provider's name, like claude-code/sonnet."));
  const list = h("div", {});
  const cfg = S.cfg;
  if (!cfg.adapters.length) list.append(h("div", { class: "card empty" }, h("div", { class: "big" }, "No providers yet"), "Pick one below to get started."));
  for (const a of cfg.adapters) {
    const st = (S.status.adapters || []).find((x) => x.name === a.name) || {};
    const result = h("div", { class: "hint" });
    const testBtn = h("button", { class: "b sm", onclick: () => busy(testBtn, async () => {
      result.textContent = "Sending one short request…";
      const { data } = await api("POST", "/sidecar/admin/adapters/" + encodeURIComponent(a.name) + "/test");
      result.replaceChildren(h("span", { class: "pill " + (data.ok ? "ok" : "bad") }, data.ok ? "Works" : "Failed"), " ", data.result);
    }) }, "Test");
    const logoCls = { "claude-code": "cc", codex: "cx" }[a.type] || (/127\.0\.0\.1|localhost/.test(a.base_url || "") ? "lo" : "oa");
    list.append(h("div", { class: "card" }, h("div", { class: "prov" },
      h("div", { class: "logo " + logoCls }, a.name.slice(0, 2).toUpperCase()),
      h("div", { class: "body" },
        h("div", { class: "row" }, h("h3", { style: "margin:0" }, a.name),
          a.default ? h("span", { class: "pill accent" }, "default") : null,
          st.cooling_until ? h("span", { class: "pill warn" }, "Paused") : h("span", { class: "pill ok" }, h("span", { class: "dot" }), "Ready")),
        h("div", { class: "muted small" }, typeLabel(a.type)),
        h("div", { class: "small mono muted", style: "margin-top:4px;overflow-wrap:anywhere" }, a.path || a.base_url || ""),
        h("div", { class: "small muted" }, "Model names: ", h("code", {}, a.name + "/" + exampleModel(a)), " · up to " + a.concurrency + " at once",
          a.warm ? " · " + a.warm + " kept warm" : "", a.key ? " · key from " + (a.key === "keychain" ? "your keychain" : a.key.replace("env:", "$")) : ""),
        result),
      h("div", { class: "actions" },
        testBtn,
        h("button", { class: "b sm", onclick: () => editProvider(a) }, "Edit"),
        a.default ? null : h("button", { class: "b sm", onclick: (e) => busy(e.currentTarget, async () => { await api("PUT", "/sidecar/admin/settings", { default_adapter: a.name }); toast(a.name + " is now the default"); await refresh(); render(); }) }, "Make default"),
        h("button", { class: "b sm danger", onclick: () => removeProvider(a) }, "Remove")))));
  }
  main.append(list);
  main.append(h("h2", { style: "margin-top:28px" }, "Add a provider"));
  const add = h("div", { class: "grid g2" }, h("div", { class: "card muted" }, h("span", { class: "spin" }), " Looking for what's on this computer…"));
  main.append(add);
  const d = await get("/sidecar/admin/detect");
  add.replaceChildren(
    cliCard("Claude Code", "claude-code", "cc", "Use your Claude Pro or Max plan.", d.claude_code),
    cliCard("Codex", "codex", "cx", "Use your ChatGPT Plus or Pro plan.", d.codex),
    localCard(d),
    apiCard("Gemini", "gemini", "https://generativelanguage.googleapis.com/v1beta/openai", "Google's Gemini models with an API key from Google AI Studio.", "https://aistudio.google.com/apikey"),
    apiCard("Other API", "", "", "OpenAI, Groq, OpenRouter, vLLM or anything that speaks the OpenAI API.", null));
}

function exampleModel(a) { return { "claude-code": "sonnet", codex: "default" }[a.type] || "<model>"; }

function cliCard(title, type, cls, blurb, info) {
  const exists = S.cfg.adapters.some((a) => a.type === type);
  const tool = type === "codex" ? "codex" : "claude";
  const again = h("button", { class: "b sm", onclick: (e) => busy(e.currentTarget, async () => { render(); }) }, "Check again");
  let state, action = null;
  if (exists) state = h("span", { class: "pill ok" }, "Added");
  else if (!info.found) {
    state = h("span", { class: "pill" }, "Not installed");
    action = h("div", { class: "stack" },
      h("div", { class: "hint" }, "Sidecar can run " + title + "'s official installer for you, in a terminal window you can watch."),
      h("div", { class: "row" },
        h("button", { class: "b primary", onclick: (e) => busy(e.currentTarget, () => runTool(tool, "install", title)) }, "Install " + title),
        again),
      cmdLine(info.install));
  } else {
    state = info.signed_in ? h("span", { class: "pill ok" }, "Found · signed in") : h("span", { class: "pill warn" }, "Found · not signed in");
    action = h("div", { class: "stack" },
      info.signed_in ? null : h("div", { class: "hint" }, "Sign in with your " + (type === "codex" ? "ChatGPT" : "Claude") + " account first. " + title + " does this itself, in your browser; Sidecar never sees your login."),
      h("div", { class: "row" },
        info.signed_in ? null : h("button", { class: "b", onclick: (e) => busy(e.currentTarget, () => runTool(tool, "signin", title)) }, "Sign in"),
        info.signed_in ? null : again,
        h("button", { class: "b primary", onclick: () => addCli(title, type, info) }, "Add " + title)));
  }
  return h("div", { class: "card" }, h("div", { class: "prov" }, h("div", { class: "logo " + cls }, title.slice(0, 2).toUpperCase()),
    h("div", { class: "body stack" }, h("div", { class: "row between" }, h("h3", { style: "margin:0" }, title), state), h("div", { class: "muted small" }, blurb), action)));
}

function cmdLine(cmd) {
  return h("div", { class: "secret small" }, h("code", {}, cmd), h("button", { class: "b sm", onclick: () => copy(cmd, "Command") }, "Copy"));
}

// runTool opens a terminal window running the tool's own installer or sign-in.
async function runTool(tool, action, title) {
  const r = (await api("POST", "/sidecar/admin/tools/" + tool + "/" + action)).data;
  if (r.opened) {
    toast(action === "install" ? "A terminal window opened with " + title + "'s installer. When it finishes, press Check again."
      : "A terminal window opened. Sign in there, then press Check again.");
    return;
  }
  modal(action === "install" ? "Install " + title : "Sign in to " + title,
    h("div", { class: "stack" },
      h("p", { class: "muted" }, "Sidecar couldn't open a terminal window here, so run this in a terminal yourself:"),
      cmdLine(r.command),
      h("p", { class: "muted small" }, "Then come back and press Check again.")),
    (close) => [h("button", { class: "b primary", onclick: close }, "OK")]);
}

function addCli(title, type, info) {
  const ok = h("input", { type: "checkbox" });
  const name = h("input", { type: "text", value: type });
  const warm = h("input", { type: "checkbox", checked: type === "claude-code" });
  const body = h("div", { class: "stack" },
    h("p", { class: "muted" }, "Sidecar runs the official " + (type === "codex" ? "codex" : "claude") + " program at " + info.path + ". It never reads your login."),
    h("div", { class: "terms" }, info.terms),
    h("label", { class: "check" }, ok, h("span", {}, "I understand, and I'll use this for my own projects only.")),
    field("Name", name, "Model names will start with this, like " + type + "/" + (type === "codex" ? "default" : "sonnet") + "."),
    type === "claude-code" ? h("label", { class: "check" }, warm, h("span", {}, "Keep one Claude Code process ready, so answers start faster")) : null);
  modal("Add " + title, body, (close) => [
    h("button", { class: "b", onclick: close }, "Cancel"),
    h("button", { class: "b primary", onclick: (e) => busy(e.currentTarget, async () => {
      if (!ok.checked) throw new Error("Tick the box to confirm first.");
      await api("PUT", "/sidecar/admin/adapters/" + encodeURIComponent(name.value.trim()), { type, path: info.path, accept_terms: true, warm: warm.checked ? 1 : 0 });
      close(); toast(title + " added"); await refresh(); render();
    }) }, "Add")]);
}

function localCard(d) {
  const found = d.ollama.found ? ["Ollama", d.ollama.base_url] : d.lmstudio.found ? ["LM Studio", d.lmstudio.base_url] : null;
  const exists = S.cfg.adapters.some((a) => /127\.0\.0\.1:(11434|1234)/.test(a.base_url || ""));
  return h("div", { class: "card" }, h("div", { class: "prov" }, h("div", { class: "logo lo" }, "LO"),
    h("div", { class: "body stack" },
      h("div", { class: "row between" }, h("h3", { style: "margin:0" }, "Local models"),
        exists ? h("span", { class: "pill ok" }, "Added") : found ? h("span", { class: "pill ok" }, "Found " + found[0]) : h("span", { class: "pill" }, "None running")),
      h("div", { class: "muted small" }, "Ollama or LM Studio on this computer. Free, and private to you."),
      exists ? null : found
        ? h("button", { class: "b primary", onclick: () => providerForm({ name: "local", type: "openai-compatible", base_url: found[1] }, "Add " + found[0]) }, "Add " + found[0])
        : h("div", { class: "hint" }, "Start Ollama or LM Studio's local server, then reload this page."))));
}

function apiCard(title, name, url, blurb, keyLink) {
  return h("div", { class: "card" }, h("div", { class: "prov" }, h("div", { class: "logo oa" }, title.slice(0, 2).toUpperCase()),
    h("div", { class: "body stack" }, h("h3", { style: "margin:0" }, title), h("div", { class: "muted small" }, blurb),
      keyLink ? h("div", { class: "hint" }, "Get a key at ", h("a", { href: keyLink, target: "_blank", rel: "noopener" }, "Google AI Studio"), ".") : null,
      h("button", { class: "b", onclick: () => providerForm({ name, type: "openai-compatible", base_url: url }, "Add " + title) }, "Add " + title))));
}

function providerForm(a, title, editing) {
  const name = h("input", { type: "text", value: a.name || "", disabled: editing || null });
  const url = h("input", { type: "text", value: a.base_url || "", placeholder: "https://api.example.com/v1" });
  const key = h("input", { type: "password", placeholder: editing && a.key ? "Leave empty to keep the saved key" : "Paste the key, if it needs one", autocomplete: "off" });
  const env = h("input", { type: "text", value: a.key && a.key.startsWith("env:") ? a.key.slice(4) : "", placeholder: "for example GROQ_API_KEY" });
  const conc = h("input", { type: "number", min: 1, max: 64, value: a.concurrency || 8 });
  const native = h("input", { type: "checkbox", checked: a.native_schema !== false });
  const body = h("div", { class: "fields" },
    field("Name", name, "Model names start with this, like " + (a.name || "groq") + "/<model>."),
    field("Base URL", url, "Usually ends in /v1."),
    field("API key", key, "Saved in your system keychain, never in a file."),
    h("details", {}, h("summary", { class: "small muted", style: "cursor:pointer" }, "More options"),
      h("div", { class: "fields", style: "margin-top:12px" },
        field("Or read the key from an environment variable", env, "Use this if your system has no keychain."),
        field("Requests at once", conc),
        h("label", { class: "check" }, native, h("span", {}, "This server understands JSON Schema in response_format")))));
  modal(title, body, (close) => [
    h("button", { class: "b", onclick: close }, "Cancel"),
    h("button", { class: "b primary", onclick: (e) => busy(e.currentTarget, async () => {
      const n = name.value.trim();
      if (!n) throw new Error("Give it a short name.");
      await api("PUT", "/sidecar/admin/adapters/" + encodeURIComponent(n), {
        type: "openai-compatible", base_url: url.value.trim(), api_key: key.value, key_env: key.value ? "" : env.value.trim(),
        concurrency: Number(conc.value) || 0, native_schema: native.checked ? null : false });
      close(); toast(n + (editing ? " saved" : " added")); await refresh(); render();
    }) }, editing ? "Save" : "Add")]);
}

function editProvider(a) {
  if (a.type === "openai-compatible") return providerForm(a, "Edit " + a.name, true);
  const path = h("input", { type: "text", value: a.path || "" });
  const conc = h("input", { type: "number", min: 1, max: 16, value: a.concurrency });
  const warm = h("input", { type: "number", min: 0, max: 4, value: a.warm || 0 });
  const iuc = h("input", { type: "checkbox", checked: a.ignore_user_config });
  const body = h("div", { class: "fields" },
    field("Program", path, "Full path to " + (a.type === "codex" ? "codex" : "claude") + "."),
    field("Requests at once", conc),
    a.type === "claude-code" ? field("Processes kept ready", warm, "Each one makes the next answer start faster. 0 turns this off.") : null,
    a.type === "codex" ? h("label", { class: "check" }, iuc, h("span", {}, "Don't load my own Codex config (MCP servers, profiles)")) : null);
  modal("Edit " + a.name, body, (close) => [
    h("button", { class: "b", onclick: close }, "Cancel"),
    h("button", { class: "b primary", onclick: (e) => busy(e.currentTarget, async () => {
      await api("PUT", "/sidecar/admin/adapters/" + encodeURIComponent(a.name), { type: a.type, path: path.value.trim(), concurrency: Number(conc.value) || 0, warm: Number(warm.value) || 0, ignore_user_config: iuc.checked });
      close(); toast(a.name + " saved"); await refresh(); render();
    }) }, "Save")]);
}

function removeProvider(a) {
  modal("Remove " + a.name + "?", h("p", {}, "Requests for " + a.name + "/… will stop working. Its sign-in and any saved key stay where they are, so you can add it back later."), (close) => [
    h("button", { class: "b", onclick: close }, "Cancel"),
    h("button", { class: "b primary", onclick: (e) => busy(e.currentTarget, async () => {
      await api("DELETE", "/sidecar/admin/adapters/" + encodeURIComponent(a.name)); close(); toast(a.name + " removed"); await refresh(); render();
    }) }, "Remove")]);
}

// ---------- try it ----------
async function tryIt(main) {
  main.append(...header("Try it", "Send a prompt through Sidecar, the same way your projects do."));
  if (!S.cfg.adapters.length) { main.append(h("div", { class: "card empty" }, h("div", { class: "big" }, "Add a provider first"), h("button", { class: "b primary", onclick: () => go("providers") }, "Add a provider"))); return; }
  const models = (await get("/v1/models")).data.map((m) => m.id);
  const mode = { compare: false };
  const pick = h("select", {}, models.map((m) => h("option", { value: m }, m)));
  const def = models.find((m) => m.startsWith(S.cfg.default_adapter + "/")); if (def) pick.value = def;
  const multi = h("div", { class: "row" }, models.map((m) => h("label", { class: "check" }, h("input", { type: "checkbox", value: m }), h("span", { class: "mono" }, m))));
  multi.style.display = "none";
  const prompt = h("textarea", { class: "prose", placeholder: "Ask anything…" });
  const system = h("textarea", { class: "prose", style: "min-height:60px", placeholder: "Optional instructions for the model" });
  const schema = h("textarea", { placeholder: '{"type": "array", "items": {"type": "string"}}' });
  const session = h("input", { type: "text", placeholder: "Optional, like my-chat" });
  const useCache = h("input", { type: "checkbox" });
  const out = h("div", {});
  const tabs = h("div", { class: "tabs" });
  const setMode = (c) => {
    mode.compare = c; pick.style.display = c ? "none" : ""; multi.style.display = c ? "" : "none";
    tabs.replaceChildren(h("button", { class: c ? "" : "on", onclick: () => setMode(false) }, "One model"), h("button", { class: c ? "on" : "", onclick: () => setMode(true) }, "Compare models"));
  };
  setMode(false);
  const send = h("button", { class: "b primary", onclick: () => busy(send, run) }, "Send");
  prompt.addEventListener("keydown", (e) => { if (e.key === "Enter" && (e.metaKey || e.ctrlKey)) send.click(); });
  async function run() {
    if (!prompt.value.trim()) throw new Error("Write a prompt first.");
    let sch;
    if (schema.value.trim()) { try { sch = JSON.parse(schema.value); } catch { throw new Error("The schema isn't valid JSON."); } }
    out.replaceChildren(h("div", { class: "card muted" }, h("span", { class: "spin" }), " Waiting for the answer…"));
    const t0 = performance.now();
    if (mode.compare) {
      const chosen = [...multi.querySelectorAll("input:checked")].map((i) => i.value);
      if (chosen.length < 2 || chosen.length > 4) { out.replaceChildren(); throw new Error("Pick 2 to 4 models to compare."); }
      const { data } = await api("POST", "/sidecar/compare", { models: chosen, prompt: prompt.value, system: system.value || undefined, schema: sch, use_cache: useCache.checked });
      out.replaceChildren(h("div", { class: "grid g2" }, data.results.map((r) => h("div", { class: "card stack" },
        h("div", { class: "row between" }, h("b", { class: "mono" }, r.model), h("span", { class: "pill " + (r.error ? "bad" : "ok") }, r.error ? "Failed" : (r.ms / 1000).toFixed(1) + " s")),
        h("div", { class: "out" }, r.error ? r.error.message : r.json ? JSON.stringify(r.json, null, 2) : r.text),
        r.usage ? h("div", { class: "hint" }, r.usage.input_tokens + " in · " + r.usage.output_tokens + " out") : null))));
      return;
    }
    const { data, headers } = await api("POST", "/sidecar/run", { model: pick.value, prompt: prompt.value, system: system.value || undefined, schema: sch, session: session.value.trim() || undefined, use_cache: useCache.checked });
    const secs = ((performance.now() - t0) / 1000).toFixed(1);
    const text = data && data.text !== undefined && !sch ? data.text : JSON.stringify(data, null, 2);
    const meta = [secs + " s", "answered by " + (headers.get("x-sidecar-adapter") || "?")];
    if (headers.get("x-sidecar-attempts") && headers.get("x-sidecar-attempts") !== "1") meta.push(headers.get("x-sidecar-attempts") + " tries to fit the schema");
    if (headers.get("x-sidecar-cache")) meta.push("cache " + headers.get("x-sidecar-cache"));
    if (headers.get("x-sidecar-ignored")) meta.push("ignored: " + headers.get("x-sidecar-ignored"));
    out.replaceChildren(h("div", { class: "card stack" }, h("div", { class: "row between" }, h("b", {}, "Answer"), h("button", { class: "b sm", onclick: () => copy(text, "Answer") }, "Copy")),
      h("div", { class: "out" }, text), h("div", { class: "hint" }, meta.join(" · "))));
  }
  main.append(h("div", { class: "card" }, tabs, h("div", { class: "fields" },
    field("Model", h("div", {}, pick, multi)),
    field("Prompt", prompt, "Ctrl+Enter sends."),
    h("details", {}, h("summary", { class: "small muted", style: "cursor:pointer" }, "Instructions, JSON shape, session and cache"),
      h("div", { class: "fields", style: "margin-top:12px" },
        field("Instructions", system),
        field("JSON Schema", schema, "Sidecar returns JSON that matches it, asking the model again if it misses."),
        h("div", { class: "fields two" }, field("Session", session, "Keeps the conversation under this name."), h("label", { class: "check", style: "align-self:center" }, useCache, h("span", {}, "Reuse a saved answer if this exact request was sent before"))))),
    h("div", { class: "row" }, send))), out);
}

// ---------- presets ----------
async function presets(main) {
  main.append(...header("Presets", "Save a model, instructions and a JSON shape under one name, then call it as preset/<name>."));
  main.append(h("div", { class: "row", style: "margin-bottom:14px" }, h("button", { class: "b primary", onclick: () => presetForm({}) }, "New preset")));
  if (!S.cfg.presets.length) { main.append(h("div", { class: "card empty" }, h("div", { class: "big" }, "No presets yet"), "A preset turns a prompt you use often into a one-word model name.")); return; }
  for (const p of S.cfg.presets) {
    main.append(h("div", { class: "card" }, h("div", { class: "row between" },
      h("div", {}, h("h3", {}, p.name), h("div", { class: "small muted" }, "Model ", h("code", {}, "preset/" + p.name), " → ", h("code", {}, p.model), p.schema || p.schema_file ? " · returns JSON" : "")),
      h("div", { class: "actions row" }, h("button", { class: "b sm", onclick: () => presetForm(p) }, "Edit"),
        h("button", { class: "b sm danger", onclick: (e) => busy(e.currentTarget, async () => { await api("DELETE", "/sidecar/admin/presets/" + encodeURIComponent(p.name)); toast(p.name + " deleted"); await refresh(); render(); }) }, "Delete"))),
      p.system ? h("p", { class: "small", style: "margin:10px 0 0;white-space:pre-wrap" }, p.system) : null));
  }
}

async function presetForm(p) {
  const models = (await get("/v1/models")).data.map((m) => m.id).filter((m) => !m.startsWith("preset/"));
  const name = h("input", { type: "text", value: p.name || "", disabled: p.name ? true : null, placeholder: "action-items" });
  const model = h("select", {}, models.map((m) => h("option", { value: m }, m)));
  if (p.model) { if (!models.includes(p.model)) model.append(h("option", { value: p.model }, p.model)); model.value = p.model; }
  const system = h("textarea", { class: "prose", value: p.system || "", placeholder: "Pull out the action items from the text you are given." });
  const schema = h("textarea", { value: p.schema || "", placeholder: '{"type":"object","properties":{"items":{"type":"array","items":{"type":"string"}}},"required":["items"]}' });
  const body = h("div", { class: "fields" }, field("Name", name), field("Model", model), field("Instructions", system),
    field("JSON Schema (optional)", schema, p.schema_file ? "This preset reads its schema from " + p.schema_file + "; a schema here replaces it." : "Leave empty for plain text answers."));
  modal(p.name ? "Edit " + p.name : "New preset", body, (close) => [
    h("button", { class: "b", onclick: close }, "Cancel"),
    h("button", { class: "b primary", onclick: (e) => busy(e.currentTarget, async () => {
      const n = name.value.trim();
      if (!n) throw new Error("Give the preset a name.");
      await api("PUT", "/sidecar/admin/presets/" + encodeURIComponent(n), { model: model.value, system: system.value, schema: schema.value });
      close(); toast("Saved preset/" + n); await refresh(); render();
    }) }, "Save")]);
}

// ---------- sessions ----------
async function sessions(main) {
  main.append(...header("Sessions", "Conversations Sidecar remembers. Send \"session\": \"<name>\" with a request to add to one."));
  const list = (await get("/sidecar/sessions")).data;
  if (!list.length) { main.append(h("div", { class: "card empty" }, h("div", { class: "big" }, "No sessions yet"), "Name a session in a request, or in Try it, and it shows up here.")); return; }
  main.append(h("div", { class: "card" }, h("table", {},
    h("thead", {}, h("tr", {}, h("th", {}, "Name"), h("th", {}, "Provider"), h("th", { class: "num" }, "Turns"), h("th", {}, "Last used"), h("th", {}))),
    h("tbody", {}, list.map((s) => h("tr", {},
      h("td", {}, h("b", {}, s.name)), h("td", { class: "muted" }, s.adapter), h("td", { class: "num" }, s.turns),
      h("td", { class: "muted" }, new Date(s.updated).toLocaleString()),
      h("td", { class: "num" }, h("button", { class: "b sm", onclick: () => viewSession(s.name) }, "View"), " ",
        h("button", { class: "b sm danger", onclick: (e) => busy(e.currentTarget, async () => { await api("DELETE", "/sidecar/sessions/" + encodeURIComponent(s.name)); toast("Session " + s.name + " ended"); await refresh(); render(); }) }, "End"))))))));
}

async function viewSession(name) {
  const s = await get("/sidecar/sessions/" + encodeURIComponent(name));
  const turns = (s.history || []).map((m) => h("div", { class: "stack", style: "margin-bottom:12px" },
    h("span", { class: "pill " + (m.role === "user" ? "" : "accent") }, m.role === "user" ? "You" : "Model"),
    h("div", { class: "out" }, (m.content || []).map((b) => b.text || "").join("\n"))));
  modal("Session " + name, h("div", {}, turns.length ? turns : h("p", { class: "muted" }, "No turns yet.")), (close) => [h("button", { class: "b", onclick: close }, "Close")]);
}

// ---------- usage ----------
async function usage(main, days) {
  days = days || 7;
  main.append(...header("Usage", "Requests through Sidecar. Your plans' own limits still apply."));
  const sel = h("select", { style: "width:auto" }, [1, 7, 30, 90].map((d) => h("option", { value: d }, d === 1 ? "Last 24 hours" : "Last " + d + " days")));
  sel.value = days;
  sel.addEventListener("change", () => { main.replaceChildren(); usage(main, Number(sel.value)); });
  const { rows } = await get("/sidecar/admin/usage?days=" + days);
  main.append(h("div", { class: "row", style: "margin-bottom:14px" }, sel));
  if (!rows.length) { main.append(h("div", { class: "card empty" }, h("div", { class: "big" }, "No requests yet"), "Send one from Try it, or from your project.")); return; }
  const max = Math.max(...rows.map((r) => r.requests));
  const total = rows.reduce((a, r) => a + r.requests, 0);
  main.append(h("div", { class: "grid g3" },
    h("div", { class: "card" }, h("div", { class: "muted small" }, "Requests"), h("div", { class: "big" }, total.toLocaleString())),
    h("div", { class: "card" }, h("div", { class: "muted small" }, "Tokens in · out"), h("div", { class: "big" }, fmt(rows.reduce((a, r) => a + r.input_tokens, 0)) + " · " + fmt(rows.reduce((a, r) => a + r.output_tokens, 0)))),
    h("div", { class: "card" }, h("div", { class: "muted small" }, "Answered from the cache"), h("div", { class: "big" }, rows.reduce((a, r) => a + r.cache_hits, 0).toLocaleString()))));
  main.append(h("div", { class: "card" }, h("table", {},
    h("thead", {}, h("tr", {}, h("th", {}, "Provider"), h("th", {}), h("th", { class: "num" }, "Requests"), h("th", { class: "num" }, "Errors"), h("th", { class: "num" }, "Tokens in"), h("th", { class: "num" }, "Tokens out"), h("th", { class: "num" }, "Avg time"))),
    h("tbody", {}, rows.map((r) => h("tr", {},
      h("td", {}, h("b", {}, r.adapter)), h("td", { style: "width:30%" }, h("div", { class: "bar", style: "width:" + Math.max(3, (r.requests / max) * 100) + "%" })),
      h("td", { class: "num" }, r.requests.toLocaleString()), h("td", { class: "num" }, r.errors ? h("span", { style: "color:var(--bad)" }, r.errors) : "0"),
      h("td", { class: "num" }, fmt(r.input_tokens)), h("td", { class: "num" }, fmt(r.output_tokens)), h("td", { class: "num" }, (r.avg_ms / 1000).toFixed(1) + " s")))))));
}
function fmt(n) { return n >= 1e6 ? (n / 1e6).toFixed(1) + "M" : n >= 1e4 ? (n / 1e3).toFixed(0) + "k" : n.toLocaleString(); }

// ---------- connect ----------
async function connect(main) {
  main.append(...header("Connect a project", "Point your code at Sidecar. Your token is filled in."));
  const base = location.origin, tok = S.token;
  const def = S.cfg.default_adapter;
  const model = !def ? "claude-code/sonnet" : adapterType(def) === "claude-code" ? def + "/sonnet" : adapterType(def) === "codex" ? def + "/default" : def + "/<model>";
  const snippets = {
    "Python · Anthropic": `import anthropic\n\nclient = anthropic.Anthropic(base_url="${base}", api_key="${tok}")\nmsg = client.messages.create(\n    model="${model}",\n    max_tokens=1024,\n    messages=[{"role": "user", "content": "Hello"}],\n)\nprint(msg.content[0].text)`,
    "Python · OpenAI": `from openai import OpenAI\n\nclient = OpenAI(base_url="${base}/v1", api_key="${tok}")\nr = client.chat.completions.create(\n    model="${model}",\n    messages=[{"role": "user", "content": "Hello"}],\n)\nprint(r.choices[0].message.content)`,
    "JavaScript": `import Anthropic from "@anthropic-ai/sdk";\n\nconst client = new Anthropic({ baseURL: "${base}", apiKey: "${tok}" });\nconst msg = await client.messages.create({\n  model: "${model}",\n  max_tokens: 1024,\n  messages: [{ role: "user", content: "Hello" }],\n});\nconsole.log(msg.content[0].text);`,
    "curl": `curl ${base}/v1/messages \\\n  -H "x-api-key: ${tok}" -H "content-type: application/json" \\\n  -d '{"model":"${model}","max_tokens":1024,"messages":[{"role":"user","content":"Hello"}]}'`,
    "Environment": `# Many tools read these, so they use Sidecar without code changes.\nANTHROPIC_BASE_URL=${base}\nANTHROPIC_API_KEY=${tok}\nOPENAI_BASE_URL=${base}/v1\nOPENAI_API_KEY=${tok}`,
  };
  const box = h("div", {}), tabs = h("div", { class: "tabs" });
  const show = (k) => { tabs.replaceChildren(...Object.keys(snippets).map((n) => h("button", { class: n === k ? "on" : "", onclick: () => show(n) }, n))); box.replaceChildren(codeBox(snippets[k])); };
  show("Python · Anthropic");
  main.append(h("div", { class: "card" }, tabs, box,
    h("p", { class: "hint" }, "Any model name from Try it works here, including preset/<name>. Add ", h("code", {}, 'extra_body={"sidecar": {"session": "my-chat"}}'), " to keep a conversation.")));
}

// ---------- settings ----------
async function settings(main) {
  const cfg = S.cfg;
  main.append(...header("Settings", "How Sidecar runs on this computer."));
  const svc = await get("/sidecar/admin/service");
  const login = h("input", { type: "checkbox", checked: svc.enabled });
  login.addEventListener("change", async () => {
    login.disabled = true;
    try {
      const { data } = await api("PUT", "/sidecar/admin/service", { enabled: login.checked });
      if (data.handover) await handover(login.checked ? "Handing over to the login copy" : "Switching to a background copy", "Sidecar restarts once, in a few seconds. This page reconnects by itself.");
      else toast(login.checked ? "Sidecar will start when you log in" : "Sidecar won't start at login");
    } catch (e) { toast(e.message, true); login.checked = !login.checked; }
    finally { login.disabled = false; }
  });
  const defSel = h("select", {}, h("option", { value: "" }, "None"), cfg.adapters.map((a) => h("option", { value: a.name }, a.name)));
  defSel.value = cfg.default_adapter || "";
  defSel.addEventListener("change", async () => { try { await api("PUT", "/sidecar/admin/settings", { default_adapter: defSel.value }); toast("Default provider saved"); await refresh(); } catch (e) { toast(e.message, true); } });
  const ttl = h("input", { type: "text", value: cfg.cache_ttl, style: "max-width:140px" });
  main.append(h("div", { class: "card stack" }, h("h2", {}, "Running"),
    h("div", { class: "row between" }, h("div", {}, h("b", {}, "Start when I log in"), h("div", { class: "hint" }, "Sidecar runs quietly in the background, with no window to keep open.")),
      h("label", { class: "switch" }, login, h("span", {}))),
    h("hr"),
    h("div", { class: "row between" }, h("div", {}, h("b", {}, "Restart Sidecar"), h("div", { class: "hint" }, "Picks up changes that need a restart, like the cache time.")),
      h("button", { class: "b", onclick: async (e) => { try { await api("POST", "/sidecar/admin/restart"); await handover("Restarting Sidecar", "This page reconnects by itself."); } catch (err) { toast(err.message, true); } } }, "Restart")),
    h("div", { class: "row between" }, h("div", {}, h("b", {}, "Stop Sidecar"), h("div", { class: "hint" }, "Your projects can't use it until you start it again with sidecar app or sidecar start.")),
      h("button", { class: "b danger", onclick: () => modal("Stop Sidecar?", h("p", {}, "Projects using Sidecar will get errors until it starts again."), (close) => [
        h("button", { class: "b", onclick: close }, "Cancel"),
        h("button", { class: "b primary", onclick: async () => { close(); try { await api("POST", "/sidecar/admin/shutdown"); } catch {} showDown("", true); } }, "Stop")]) }, "Stop"))));
  main.append(h("div", { class: "card fields" }, h("h2", {}, "Defaults"),
    field("Default provider", defSel, "Bare model names, like sonnet, go here."),
    field("Keep saved answers for", h("div", { class: "row" }, ttl, h("button", { class: "b sm", onclick: (e) => busy(e.currentTarget, async () => {
      const { data } = await api("PUT", "/sidecar/admin/settings", { cache_ttl: ttl.value.trim() }); toast(data.restart_needed ? "Saved. It applies after a restart." : "Saved"); await refresh(); }) }, "Save"),
      h("button", { class: "b sm", onclick: (e) => busy(e.currentTarget, async () => { await api("POST", "/sidecar/admin/cache/clear"); toast("Saved answers cleared"); }) }, "Clear saved answers")),
      "Like 168h (a week), 24h or 30m. The cache is only used by requests that ask for it.")));
  main.append(h("div", { class: "card stack" }, h("h2", {}, "Token"),
    h("p", { class: "muted", style: "margin:0" }, "Projects send this to use Sidecar. A new token stops the old one working at once, so update your projects after."),
    h("div", { class: "row" }, h("button", { class: "b", onclick: () => modal("Make a new token?", h("p", {}, "Every project using the current token will need the new one."), (close) => [
      h("button", { class: "b", onclick: close }, "Cancel"),
      h("button", { class: "b primary", onclick: async (e) => { const { data } = await api("POST", "/sidecar/admin/token/rotate"); S.token = data.token; localStorage.setItem(TOKEN_KEY, data.token); close(); toast("New token made. It's on Overview and Connect a project."); } }, "Make a new token")]) }, "Make a new token"))));
  const logBox = h("pre", { class: "code", style: "max-height:320px" }, "Loading…");
  main.append(h("div", { class: "card stack" }, h("div", { class: "row between" }, h("h2", { style: "margin:0" }, "Log"), h("button", { class: "b sm", onclick: () => loadLog(logBox) }, "Refresh")), logBox,
    h("dl", { class: "kv small" }, h("dt", {}, "Config file"), h("dd", { class: "mono" }, cfg.config_path), h("dt", {}, "Data folder"), h("dd", { class: "mono" }, cfg.data_dir),
      cfg.log_file ? [h("dt", {}, "Log file"), h("dd", { class: "mono" }, cfg.log_file)] : null, h("dt", {}, "Version"), h("dd", {}, cfg.version))));
  loadLog(logBox);
}

async function loadLog(box) {
  try {
    const d = await get("/sidecar/admin/logs");
    box.textContent = d.lines.length ? d.lines.join("\n") : (d.note || "Nothing logged yet.");
    box.scrollTop = box.scrollHeight;
  } catch (e) { box.textContent = e.message; }
}

// ---------- go ----------
const initial = location.hash.replace("#", "");
if (PAGES.some(([id]) => id === initial)) S.page = initial;
start();
