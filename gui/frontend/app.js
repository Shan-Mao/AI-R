/* AI-R GUI frontend — plain JS, no build step. Calls Go via window.go.main.App.* */

const G = () => window.go.main.App;

const state = {
  root: "",
  version: "0.1.1",
  settings: null,
  python: null,
  tasks: [],
  selectedTask: null,
  selectedFile: null,
  selectedFiles: new Set(),
  lastFileIdx: -1,
  mcpRunning: false,
  mcpPoll: null,
  showToken: false,
  rawConfig: "",
  rawToken: "",
  theme: "system",
  themePreset: "classic-r",
  accent: "#276DC3",
  customTheme: null,
  pkgLoaded: false,
  pkgOptions: null,
  pkgInstalled: [],
  pkgInstalledSet: new Set(),
  pkgStoreItems: [],
  pkgCategory: "全部",
  pkgPage: 1,
  pkgPageSize: 36,
  pkgTotal: 0,
  pkgTotalPages: 1,
  pkgRunning: false,
  pkgSearchTimer: null,
  localRVersion: "",
};

/* ---------------- helpers ---------------- */
const $ = (sel) => document.querySelector(sel);
const $$ = (sel) => Array.from(document.querySelectorAll(sel));

function esc(s) {
  return String(s ?? "").replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));
}
function fmtSize(n) {
  if (n === undefined || n === null) return "";
  if (n < 1024) return n + " B";
  if (n < 1024 * 1024) return (n / 1024).toFixed(1) + " KB";
  return (n / 1024 / 1024).toFixed(1) + " MB";
}
function toast(msg, ms = 2200) {
  const t = $("#toast");
  t.textContent = msg;
  t.classList.remove("hidden");
  clearTimeout(toast._t);
  toast._t = setTimeout(() => t.classList.add("hidden"), ms);
}
function kindLabel(k) {
  return { image: "图片", text: "文本", r: "R 脚本", spreadsheet: "表格", other: "其他" }[k] || "其他";
}

// Decode literal \uXXXX escapes (e.g. "\u6750\u6599") for display only.
function decodeUnicodeEscapes(text) {
  if (!text || !/\\u[0-9a-fA-F]{4}/.test(text)) return text;
  return text.replace(/\\u([0-9a-fA-F]{4})/g, (_, hex) => String.fromCharCode(parseInt(hex, 16)));
}

function kindIcon(k) {
  const svg = (inner) => `<svg class="file-svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">${inner}</svg>`;
  switch (k) {
    case "image": return svg('<rect x="3" y="4" width="18" height="16" rx="2"/><circle cx="8.5" cy="9.5" r="1.5"/><path d="M21 15l-5-5L5 20"/>');
    case "r": return svg('<path d="M6 4v16"/><path d="M6 5h8a4 4 0 0 1 0 8H6"/><path d="M12 13l6 7"/>');
    case "spreadsheet": return svg('<rect x="3" y="4" width="18" height="16" rx="2"/><path d="M3 10h18M3 15h18M9 4v16M15 4v16"/>');
    case "text": return svg('<path d="M6 3h9l3 3v15H6z"/><path d="M9 9h6M9 13h6M9 17h4"/>');
    default: return svg('<path d="M6 3h9l3 3v15H6z"/>');
  }
}

async function call(method, ...args) {
  try {
    return await G()[method](...args);
  } catch (e) {
    console.error(method, e);
    throw e;
  }
}

/* ---------------- theme ---------------- */
// Built-in presets. Each holds a light and a dark palette:
// text/text2 = 正文/次级文字, bg/card = 背景/卡片, primary/aux/emphasis = 主色/辅助/强调.
const THEME_PRESETS = [
  {
    id: "classic-r",
    name: "经典 R",
    desc: "呼应 R 语言官方蓝 #276DC3，最耐看、辨识度最高。",
    swatch: ["#276DC3", "#0EA5E9"],
    light: { text: "#0F172A", text2: "#64748B", bg: "#F8FAFC", card: "#FFFFFF", primary: "#276DC3", aux: "#E2E8F0", emphasis: "#0EA5E9" },
    dark: { text: "#F1F5F9", text2: "#94A3B8", bg: "#0F172A", card: "#171F33", primary: "#3B82F6", aux: "#1E293B", emphasis: "#38BDF8" },
  },
  {
    id: "amber-gold",
    name: "琥珀金",
    desc: "类似 Raycast / 精品独立开发软件的克制暖金色，和蓝、绿、紫拉开明显区分度。",
    swatch: ["#B45309", "#F59E0B"],
    light: { text: "#1C1917", text2: "#78716C", bg: "#FFFDF9", card: "#FFFFFF", primary: "#B45309", aux: "#FEF3C7", emphasis: "#F59E0B" },
    dark: { text: "#FAFAF9", text2: "#A8A29E", bg: "#141210", card: "#1D1A17", primary: "#D97706", aux: "#292014", emphasis: "#FBBF24" },
  },
  {
    id: "aurora-indigo",
    name: "极光靛",
    desc: "偏 Linear / Cursor 质感，突出 AI 协作与现代化工具属性。",
    swatch: ["#6366F1", "#A855F7"],
    light: { text: "#18181B", text2: "#6B6B76", bg: "#FAFAFC", card: "#FFFFFF", primary: "#6366F1", aux: "#E0E7FF", emphasis: "#A855F7" },
    dark: { text: "#F4F4F5", text2: "#A1A1AA", bg: "#0D0E14", card: "#15161F", primary: "#818CF8", aux: "#1E1B4B", emphasis: "#C084FC" },
  },
  {
    id: "warm-clay",
    name: "暖纸陶土",
    desc: "柔和低蓝光，适合以 AI 对话、文档解读和论文分析为主的面板。",
    swatch: ["#C25934", "#D97706"],
    light: { text: "#1C1917", text2: "#78716C", bg: "#FAF8F5", card: "#FFFFFF", primary: "#C25934", aux: "#F0E6DC", emphasis: "#D97706" },
    dark: { text: "#F5F5F4", text2: "#A8A29E", bg: "#181615", card: "#211E1C", primary: "#D97757", aux: "#292524", emphasis: "#F59E0B" },
  },
  {
    id: "forest-green",
    name: "林松绿",
    desc: "自然清爽，与代码高亮和报错红/警告黄区分度极佳。",
    swatch: ["#15803D", "#0D9488"],
    light: { text: "#14261C", text2: "#5F7368", bg: "#F6FAF7", card: "#FFFFFF", primary: "#15803D", aux: "#DCFCE7", emphasis: "#0D9488" },
    dark: { text: "#ECFDF5", text2: "#8CA79A", bg: "#0B130E", card: "#101B14", primary: "#22C55E", aux: "#14291D", emphasis: "#2DD4BF" },
  },
  {
    id: "slate-gray",
    name: "石板灰",
    desc: "适合面板内有大量彩色 ggplot2 / Plotly 图表的场景，界面本身尽量“隐形”。",
    swatch: ["#334155", "#2563EB"],
    light: { text: "#0F172A", text2: "#64748B", bg: "#FFFFFF", card: "#F8FAFC", primary: "#334155", aux: "#F1F5F9", emphasis: "#2563EB" },
    dark: { text: "#F8FAFC", text2: "#94A3B8", bg: "#09090B", card: "#131316", primary: "#475569", aux: "#18181B", emphasis: "#3B82F6" },
  },
  {
    id: "gradient-mosaic",
    name: "渐变马赛克",
    special: true,
    desc: "特殊样式：流光像素马赛克质感，界面高亮与左上角图标联动呈现棱镜砖块。",
    swatch: ["#276DC3", "#A855F7"],
    light: { text: "#0F172A", text2: "#5B6478", bg: "#F6F7FC", card: "#FFFFFF", primary: "#4F46E5", aux: "#E4E7F5", emphasis: "#06B6D4" },
    dark: { text: "#F1F5F9", text2: "#94A3B8", bg: "#0B1020", card: "#141B2F", primary: "#6366F1", aux: "#1E2642", emphasis: "#22D3EE" },
  },
];
const CUSTOM_PRESET_ID = "custom";
const DEFAULT_CUSTOM_THEME = {
  light: { ...THEME_PRESETS[0].light },
  dark: { ...THEME_PRESETS[0].dark },
};
const THEME_TOKEN_KEYS = ["text", "text2", "bg", "card", "primary", "aux", "emphasis"];
const CUSTOM_COLOR_FIELDS = [
  { key: "bg", label: "背景" },
  { key: "card", label: "卡片" },
  { key: "text", label: "正文" },
  { key: "text2", label: "次级文字" },
  { key: "primary", label: "主色" },
  { key: "aux", label: "辅助色" },
  { key: "emphasis", label: "强调色" },
];

const THEME_PRESET_ALIASES = { "research-teal": "amber-gold" };
function normalizePresetId(id) {
  return THEME_PRESET_ALIASES[id] || id;
}
function findPreset(id) {
  return THEME_PRESETS.find((p) => p.id === normalizePresetId(id)) || THEME_PRESETS[0];
}

function hexToRgb(hex) {
  const h = String(hex || "").replace("#", "").trim();
  const full = h.length === 3 ? h.split("").map((c) => c + c).join("") : h;
  if (!/^[0-9a-fA-F]{6}$/.test(full)) return [128, 128, 128];
  return [0, 2, 4].map((i) => parseInt(full.slice(i, i + 2), 16));
}
function rgbToHex(r, g, b) {
  const c = (v) => Math.max(0, Math.min(255, Math.round(v))).toString(16).padStart(2, "0");
  return "#" + c(r) + c(g) + c(b);
}
function mixHex(a, b, t) {
  const x = hexToRgb(a), y = hexToRgb(b);
  return rgbToHex(x[0] + (y[0] - x[0]) * t, x[1] + (y[1] - x[1]) * t, x[2] + (y[2] - x[2]) * t);
}
function luminance(hex) {
  const [r, g, b] = hexToRgb(hex).map((v) => {
    const s = v / 255;
    return s <= 0.03928 ? s / 12.92 : Math.pow((s + 0.055) / 1.055, 2.4);
  });
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}
function readableOn(hex) {
  return luminance(hex) > 0.48 ? "#0B1220" : "#FFFFFF";
}

function normalizeCustomTheme(src) {
  const out = { light: {}, dark: {} };
  for (const mode of ["light", "dark"]) {
    const base = DEFAULT_CUSTOM_THEME[mode];
    const given = (src && src[mode]) || {};
    for (const k of THEME_TOKEN_KEYS) {
      out[mode][k] = /^#[0-9a-fA-F]{6}$/.test(String(given[k] || "")) ? String(given[k]).toUpperCase() : base[k].toUpperCase();
    }
  }
  return out;
}

function getActivePalette(mode) {
  if (state.themePreset === CUSTOM_PRESET_ID) {
    return normalizeCustomTheme(state.customTheme)[mode];
  }
  return findPreset(state.themePreset)[mode];
}

// Apply a semantic palette as CSS custom properties. Everything in style.css
// is derived from these, so presets / custom colors affect every surface.
function applyPalette(palette, mode) {
  const root = document.documentElement;
  const p = palette;
  const dark = mode === "dark";
  const set = (k, v) => root.style.setProperty(k, v);
  const onAccent = readableOn(p.primary);
  const accentSoft = mixHex(p.primary, p.card, dark ? 0.82 : 0.86);
  const accentSoft2 = mixHex(p.primary, p.card, dark ? 0.7 : 0.72);
  const text2 = p.text2 || mixHex(p.text, p.bg, 0.35);
  const text3 = mixHex(text2, p.bg, dark ? 0.3 : 0.32);
  const border = dark ? mixHex(p.text, p.bg, 0.88) : mixHex(p.text, p.card, 0.9);
  const borderSoft = dark ? mixHex(p.text, p.bg, 0.93) : mixHex(p.text, p.card, 0.94);

  set("--accent", p.primary);
  set("--accent-2", mixHex(p.primary, dark ? "#FFFFFF" : "#000000", dark ? 0.16 : 0.14));
  set("--accent-soft", accentSoft);
  set("--accent-soft-2", accentSoft2);
  set("--on-accent", onAccent);

  set("--bg", p.bg);
  set("--bg-2", p.card);
  set("--bg-3", dark ? mixHex(p.aux, p.card, 0.35) : mixHex(p.aux, p.card, 0.4));
  set("--block", dark ? mixHex(p.card, p.bg, 0.45) : mixHex(p.aux, p.card, 0.55));
  set("--sidebar-bg", dark ? mixHex(p.card, p.bg, 0.4) : mixHex(p.aux, p.card, 0.58));
  set("--aux", p.aux);
  set("--emphasis", p.emphasis);
  set("--theme-color", p.primary);

  set("--text", p.text);
  set("--text-2", text2);
  set("--text-3", text3);
  set("--border", border);
  set("--border-soft", borderSoft);
  set("--code-bg", dark ? mixHex(p.bg, "#000000", 0.22) : mixHex(p.bg, p.text, 0.045));

  const shadowTint = dark ? "0, 0, 0" : String(hexToRgb(p.text).join(", "));
  set("--shadow-sm", `0 1px 2px rgba(${shadowTint}, ${dark ? .35 : .05}), 0 1px 6px rgba(${shadowTint}, ${dark ? .30 : .04})`);
  set("--shadow", `0 1px 2px rgba(${shadowTint}, ${dark ? .40 : .06}), 0 8px 24px rgba(${shadowTint}, ${dark ? .42 : .06})`);
  set("--shadow-lg", `0 2px 6px rgba(${shadowTint}, ${dark ? .45 : .08}), 0 20px 48px rgba(${shadowTint}, ${dark ? .55 : .14})`);

  // Status colors: keep semantic red/amber/green, tuned for light/dark legibility.
  set("--ok", dark ? "#56C796" : "#1F8A5B");
  set("--warn", dark ? "#E0B050" : "#B77B06");
  set("--err", dark ? "#FF7B7B" : "#C94040");
  set("--danger-bg", dark ? mixHex("#FF9B9B", p.card, 0.86) : mixHex("#B3261E", p.card, 0.9));
  set("--danger-text", dark ? "#FF9B9B" : "#B3261E");
  set("--danger-border", dark ? "color-mix(in srgb, #FF9B9B 38%, transparent)" : "color-mix(in srgb, #B3261E 30%, transparent)");

  // Terminal (R output) tinted by the active primary color.
  set("--term-bg", mixHex(p.primary, p.card, dark ? 0.92 : 0.93));
  set("--term-head", mixHex(p.primary, p.card, dark ? 0.86 : 0.87));
  set("--term-body", mixHex(p.primary, p.bg, dark ? 0.94 : 0.95));
  set("--term-prompt", dark ? mixHex(p.emphasis, p.text, 0.25) : mixHex(p.primary, "#000000", 0.15));
  set("--term-stderr", dark ? "#FF9B9B" : "#B3261E");
  set("--term-text", dark ? "#F2F4F8" : mixHex(p.text, p.bg, 0.08));

  // Buttons that sit on the primary color, and the close-button hover red.
  set("--close-hover", dark ? "#E5484D" : "#E5484D");
}

function applyTheme(theme, accent, preset, customTheme) {
  const root = document.documentElement;
  const sysDark = window.matchMedia && window.matchMedia("(prefers-color-scheme: dark)").matches;
  const eff = theme === "system" ? (sysDark ? "dark" : "light") : theme;
  root.setAttribute("data-theme", eff);
  state.theme = theme || state.theme;
  if (preset) state.themePreset = normalizePresetId(preset);
  root.setAttribute("data-theme-preset", state.themePreset);
  if (customTheme) state.customTheme = normalizeCustomTheme(customTheme);
  if (accent) state.accent = accent;
  const pal = getActivePalette(eff);
  applyPalette(pal, eff);
  try {
    localStorage.setItem("ai-r-splash-theme", JSON.stringify({
      eff,
      bg: pal.bg,
      accent: pal.primary,
      preset: state.themePreset,
    }));
  } catch (_) {}
}
if (window.matchMedia) {
  window.matchMedia("(prefers-color-scheme: dark)").addEventListener("change", () => {
    if (state.theme === "system") applyTheme("system", state.accent, state.themePreset, state.customTheme);
  });
}

/* ---------------- navigation ---------------- */
function showPage(name) {
  $$(".nav-item").forEach((b) => b.classList.toggle("active", b.dataset.page === name));
  $$(".page").forEach((p) => p.classList.toggle("active", p.id === "page-" + name));
  const titles = { files: "任务文件", run: "运行 R", packages: "R 包", agent: "接入 Agent", settings: "设置", about: "关于与更新" };
  $("#pageTitle").textContent = titles[name] || name;
  if (name === "run") refreshScripts();
  if (name === "packages") initPackagesPage();
  if (name === "settings") ensurePkgOptions().then(() => { if (state.settings) fillSettingsForm(state.settings); });
  if (name === "agent") refreshAgentPage();
}

/* ---------------- modal ---------------- */
function openModal({ title, body, actions }) {
  const m = $("#modalMask .modal");
  if (m) m.classList.remove("close-dialog");
  $("#modalTitle").textContent = title || "";
  $("#modalBody").innerHTML = body || "";
  const ac = $("#modalActions");
  ac.innerHTML = "";
  (actions || []).forEach((a) => {
    const b = document.createElement("button");
    b.className = "btn " + (a.primary ? "primary" : "ghost");
    b.textContent = a.label;
    b.onclick = () => { const r = a.onClick && a.onClick(); if (r !== false) closeModal(); };
    ac.appendChild(b);
  });
  $("#modalMask").classList.remove("hidden");
}
function closeModal() {
  const m = $("#modalMask .modal");
  if (m) m.classList.remove("close-dialog");
  $("#modalMask").classList.add("hidden");
}
$("#modalMask").addEventListener("click", (e) => { if (e.target.id === "modalMask") closeModal(); });

function promptModal(title, value, placeholder) {
  return new Promise((resolve) => {
    openModal({
      title,
      body: `<input class="modal-input" id="modalInput" value="${esc(value || "")}" placeholder="${esc(placeholder || "")}" />`,
      actions: [
        { label: "取消", onClick: () => resolve(null) },
        { label: "确定", primary: true, onClick: () => resolve($("#modalInput").value) },
      ],
    });
    setTimeout(() => { const i = $("#modalInput"); if (i) { i.focus(); i.select(); } }, 30);
  });
}

/* ---------------- launch splash ---------------- */
let __splashDismissed = false;
function setSplashStatus(text) {
  const el = $("#splashStatus");
  if (el) el.textContent = text;
}
function dismissSplash() {
  if (__splashDismissed) return;
  __splashDismissed = true;
  const overlay = $("#splashOverlay");
  const appEl = $("#app");
  if (overlay) overlay.classList.add("splash-exit");
  if (appEl) {
    appEl.classList.remove("app-pre-enter");
    appEl.classList.add("app-enter");
  }
  setTimeout(() => {
    if (overlay) overlay.classList.add("hidden");
    // Remove transform after enter animation so position:fixed modals align to viewport.
    if (appEl) appEl.classList.remove("app-enter");
  }, 480);
}

/* ---------------- state / init ---------------- */
async function init() {
  const splashStart = performance.now();
  const splashFallback = setTimeout(dismissSplash, 2400);
  try {
    setSplashStatus("正在启动工作区…");
    const st = await call("GetState");
    state.root = st.root;
    state.version = st.version;
    state.settings = st.settings;
    state.python = st.python;
    $("#rootPath").textContent = st.root ? st.root.split(/[\\/]/).filter(Boolean).pop() : "(未找到)";
    $("#rootPath").title = st.root || "";
    $("#versionPill").textContent = "v" + st.version;
    $("#aboutVersion").textContent = st.version;
    $("#aboutRoot").textContent = st.root ? st.root.split(/[\\/]/).filter(Boolean).pop() : "-";
    $("#aboutRoot").title = st.root || "";
    applyTheme(st.settings.theme || "system", st.settings.accent || "#276DC3", st.settings.themePreset || "classic-r", st.settings.customTheme);
    setupEvents();
    bindEvents();
    setupSplitters();
    bindWindowControls();
    bindCmdPalette();
    fillSettingsForm(st.settings);

    // Load local tasks and env statuses asynchronously in the background;
    // do NOT fetch any package mirrors or R-universe API on app startup.
    setSplashStatus("正在进入工作区…");
    refreshTasks().catch(() => {});
    refreshRStatus().catch(() => {});
    refreshPythonStatus().catch(() => {});

    const elapsed = performance.now() - splashStart;
    const minDuration = 1480;
    if (elapsed < minDuration) {
      await new Promise((r) => setTimeout(r, minDuration - elapsed));
    }
    setSplashStatus("已就绪");
  } catch (e) {
    console.error("init failed", e);
  } finally {
    clearTimeout(splashFallback);
    dismissSplash();
  }
  setTimeout(async () => {
    try {
      const u = await call("CheckUpdate");
      if (u && u.hasUpdate) renderUpdateStatus(u);
    } catch (e) {}
  }, 1500);
}

/* ---------------- tasks / files ---------------- */
let __tasksSig = "";
function tasksSignature(tasks) {
  return tasks.map((t) => t.name + ":" + t.fileCount + ":" + t.files.map((f) => f.name + ":" + f.size + ":" + f.modified).join(",")).join("|");
}

async function refreshTasks(force) {
  state.tasks = await call("ListTasks");
  const sig = tasksSignature(state.tasks);
  if (!force && sig === __tasksSig) return false; // nothing changed: keep UI stable
  __tasksSig = sig;
  const list = $("#taskList");
  list.innerHTML = "";
  for (const t of state.tasks) {
    const div = document.createElement("div");
    div.className = "task-card" + (state.selectedTask === t.name ? " active" : "");
    div.innerHTML = `<div class="task-name">${esc(t.name)}</div>
      <div class="task-meta">${t.fileCount} 个文件 · ${esc(t.updated || "")}</div>`;
    div.onclick = () => selectTask(t.name);
    list.appendChild(div);
  }
  if (!state.selectedTask && state.tasks.length) selectTask(state.tasks[0].name);
  else if (state.selectedTask) {
    const t = state.tasks.find((x) => x.name === state.selectedTask);
    if (t) renderTaskDetail(t);
    else if (state.tasks.length) { state.selectedTask = state.tasks[0].name; selectTask(state.tasks[0].name); }
  }
  return true;
}

async function refreshFiles(showToast) {
  const btn = $("#btnRefreshFiles");
  if (btn) { btn.disabled = true; btn.innerHTML = '<svg class="ico-svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M21 12a9 9 0 1 1-2.6-6.4"/><polyline points="21 3 21 9 15 9"/></svg> 刷新中…'; }
  try {
    const changed = await refreshTasks(true);
    if (showToast) toast(changed ? "已刷新文件列表" : "文件列表已是最新");
  } finally {
    if (btn) { btn.disabled = false; btn.innerHTML = '<svg class="ico-svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M21 12a9 9 0 1 1-2.6-6.4"/><polyline points="21 3 21 9 15 9"/></svg> 刷新文件'; }
  }
}

function selectTask(name) {
  state.selectedTask = name;
  state.selectedFile = null;
  state.selectedFiles.clear();
  state.lastFileIdx = -1;
  $$(".task-card").forEach((c) => c.classList.toggle("active", c.querySelector(".task-name").textContent === name));
  const t = state.tasks.find((x) => x.name === name);
  if (t) renderTaskDetail(t);
  updateFooterSelection();
}

function currentTask() {
  return (state.tasks || []).find((x) => x.name === state.selectedTask) || null;
}

function currentFile() {
  const t = currentTask();
  if (!t || !state.selectedFile) return null;
  return t.files.find((f) => f.name === state.selectedFile) || null;
}

function currentSelectedFiles() {
  const t = currentTask();
  if (!t) return [];
  return t.files.filter((f) => state.selectedFiles.has(f.name));
}

function syncFileSelectionUI() {
  const t = currentTask();
  const rows = $$("#fileTableBody tr");
  rows.forEach((tr) => {
    const name = tr.dataset.fileName;
    const isSel = state.selectedFiles.has(name);
    tr.classList.toggle("selected", isSel);
    const cb = tr.querySelector(".file-row-check");
    if (cb) cb.checked = isSel;
  });
  const selectAll = $("#fileSelectAll");
  if (selectAll) {
    const total = t ? t.files.length : 0;
    const count = t ? currentSelectedFiles().length : 0;
    selectAll.disabled = total === 0;
    selectAll.checked = total > 0 && count === total;
    selectAll.indeterminate = count > 0 && count < total;
  }
  updateFooterSelection();
}

function updateFooterSelection() {
  const selList = currentSelectedFiles();
  const count = selList.length;
  const label = $("#selFileName");
  if (label) {
    if (count === 0) {
      label.textContent = "未选中文件（支持勾选、Ctrl/Shift 多选）";
      label.title = "";
    } else if (count === 1) {
      label.textContent = `已选：${selList[0].name.split("/").pop()}`;
      label.title = selList[0].name;
    } else {
      label.textContent = `已选 ${count} 个文件`;
      label.title = selList.map((f) => f.name).join("\n");
    }
    label.classList.toggle("has-selection", count > 0);
  }
  const openBtn = $("#btnFileOpen");
  const renameBtn = $("#btnFileRename");
  const delBtn = $("#btnFileDelete");
  if (openBtn) openBtn.disabled = count === 0;
  if (renameBtn) renameBtn.disabled = count !== 1;
  if (delBtn) delBtn.disabled = count === 0;
}

function renderTaskDetail(t) {
  $("#taskTitle").textContent = "任务：" + t.name;
  $("#btnTaskNewFolder").disabled = false;
  $("#btnTaskImport").disabled = false;
  $("#btnTaskReveal").disabled = false;

  // Prune stale selections that no longer exist in this task.
  const validNames = new Set(t.files.map((f) => f.name));
  for (const name of Array.from(state.selectedFiles)) {
    if (!validNames.has(name)) state.selectedFiles.delete(name);
  }
  if (state.selectedFile && !validNames.has(state.selectedFile)) {
    state.selectedFile = null;
  }

  const body = $("#fileTableBody");
  body.innerHTML = "";
  t.files.forEach((f, idx) => {
    const tr = document.createElement("tr");
    tr.dataset.fileName = f.name;
    const isSel = state.selectedFiles.has(f.name);
    if (isSel) tr.classList.add("selected");
    tr.innerHTML = `
      <td class="file-check-col"><input type="checkbox" class="file-row-check" aria-label="选择 ${esc(f.name)}" ${isSel ? "checked" : ""} /></td>
      <td><div class="file-name-cell"><span class="file-icon">${kindIcon(f.kind)}</span><span>${esc(f.name)}</span></div></td>
      <td><span class="kind-badge kind-${esc(f.kind)}">${esc(kindLabel(f.kind))}</span></td>
      <td>${fmtSize(f.size)}</td>
      <td class="file-time">${esc(f.modified || "")}</td>`;
    const rel = t.path + "/" + f.name;

    const cb = tr.querySelector(".file-row-check");
    if (cb) {
      cb.onclick = (e) => {
        e.stopPropagation();
        if (cb.checked) {
          state.selectedFiles.add(f.name);
          state.selectedFile = f.name;
          previewFile(rel, f);
        } else {
          state.selectedFiles.delete(f.name);
        }
        state.lastFileIdx = idx;
        syncFileSelectionUI();
      };
    }

    tr.onclick = (e) => {
      if (e.shiftKey && state.lastFileIdx >= 0 && state.lastFileIdx < t.files.length) {
        const start = Math.min(state.lastFileIdx, idx);
        const end = Math.max(state.lastFileIdx, idx);
        if (!e.ctrlKey && !e.metaKey) state.selectedFiles.clear();
        for (let i = start; i <= end; i++) state.selectedFiles.add(t.files[i].name);
      } else if (e.ctrlKey || e.metaKey) {
        if (state.selectedFiles.has(f.name)) state.selectedFiles.delete(f.name);
        else state.selectedFiles.add(f.name);
      } else {
        state.selectedFiles.clear();
        state.selectedFiles.add(f.name);
      }
      state.selectedFile = f.name;
      state.lastFileIdx = idx;
      syncFileSelectionUI();
      previewFile(rel, f);
    };
    body.appendChild(tr);
  });

  if (state.selectedFile) {
    const f = t.files.find((x) => x.name === state.selectedFile);
    if (f) previewFile(t.path + "/" + f.name, f);
  } else {
    $("#previewPane").innerHTML = `<div class="empty-hint">点击左侧文件以预览（图片 / 文本 / R 脚本 / CSV / Markdown）</div>`;
  }
  syncFileSelectionUI();
}

async function previewFile(rel, f) {
  const pane = $("#previewPane");
  if (f.kind === "image") {
    try {
      const img = await call("ReadImage", rel);
      pane.innerHTML = `<div class="preview-title">${esc(f.name)}</div><img src="${img.data}" alt="${esc(f.name)}" />`;
    } catch (e) {
      pane.innerHTML = `<div class="empty-hint">无法预览图片：${esc(e)}</div>`;
    }
  } else if (f.kind === "text" || f.kind === "r") {
    try {
      const txt = await call("ReadText", rel);
      const shown = decodeUnicodeEscapes(txt.content);
      pane.innerHTML = `<div class="preview-title">${esc(f.name)}${txt.truncated ? "（已截断）" : ""}</div><pre>${esc(shown)}</pre>`;
    } catch (e) {
      pane.innerHTML = `<div class="empty-hint">无法读取文本：${esc(e)}</div>`;
    }
  } else {
    pane.innerHTML = `<div class="empty-hint">该类型（${esc(kindLabel(f.kind))}）不支持内嵌预览，可点击底部“打开”用默认程序查看。</div>`;
  }
}

/* ---------------- run R ---------------- */
async function refreshScripts() {
  const scripts = await call("AllScripts");
  const sel = $("#runScriptSelect");
  const prev = sel.value;
  sel.innerHTML = "";
  for (const s of scripts) {
    const o = document.createElement("option");
    o.value = s;
    o.textContent = s.replace(/^working_place\//, "");
    sel.appendChild(o);
  }
  if (prev) sel.value = prev;
  $("#runScriptPath").textContent = "";
}

async function runScript(scriptRel) {
  if (!scriptRel) return;
  const timeout = parseInt($("#runTimeout").value || "300", 10);
  const btn = $("#runBtn");
  btn.disabled = true; btn.textContent = "运行中…";
  termReset();
  termAppend("$ Rscript " + scriptRel.split("/").pop() + "\n", "term-prompt");
  try {
    const r = await call("RunScript", scriptRel, timeout);
    renderRunResult(r);
  } catch (e) {
    renderRunResult({ ok: false, error: String(e), exitCode: -1, stdout: "", stderr: "", timedOut: false, durationMs: 0 });
  } finally {
    btn.disabled = false;
    btn.innerHTML = '<svg class="ico-svg" viewBox="0 0 24 24" fill="currentColor"><polygon points="6 4 20 12 6 20 6 4"/></svg> 运行';
  }
}

let __termRaw = "";
function termAppend(text, cls) {
  const pre = $("#runTerminal");
  if (!pre) return;
  const span = document.createElement("span");
  if (cls) span.className = cls;
  span.textContent = text;
  pre.appendChild(span);
  pre.scrollTop = pre.scrollHeight;
  __termRaw += text;
}
function termReset() {
  __termRaw = "";
  const pre = $("#runTerminal");
  if (pre) pre.textContent = "";
}
function renderRunResult(r) {
  const badges = [];
  badges.push(`<span class="badge ${r.ok ? "ok" : "err"}">${r.ok ? "成功" : (r.timedOut ? "超时" : "失败")}</span>`);
  badges.push(`退出码 ${r.exitCode ?? "-"}`);
  badges.push(`耗时 ${r.durationMs ?? 0} ms`);
  if (r.scriptPath) badges.push(`脚本 ${esc(String(r.scriptPath).split(/[\\/]/).pop())}`);
  $("#runSummary").innerHTML = badges.join("<span class='muted'>·</span>");
  // 如果流式回调没有输出过（例如脚本未启动），把结果里的文本补进终端
  if (!__termRaw.trim()) {
    const out = r.stdout || "";
    const err = (r.stderr || "") + (r.error ? "\n[错误] " + r.error : "");
    if (out) termAppend(out, "");
    if (err) termAppend(err, "term-stderr");
  } else if (r.error && !__termRaw.includes(r.error)) {
    termAppend("\n[错误] " + r.error, "term-stderr");
  }
}

/* ---------------- agent page ---------------- */
function renderAgentConfig() {
  const el = $("#clientConfig");
  if (!el) return;
  const raw = state.rawConfig || "";
  const token = state.rawToken || "";
  el.textContent = (!state.showToken && token) ? raw.split(token).join("••••••••••••••••") : raw;
  const inp = $("#mcpToken");
  if (inp) {
    inp.type = state.showToken ? "text" : "password";
    if (state.rawToken !== undefined) inp.value = state.rawToken || "";
  }
}

async function refreshAgentPage() {
  const cfg = await call("GenerateClientConfig");
  state.rawConfig = cfg;
  const prompt = await call("GetAgentPrompt");
  $("#agentPrompt").textContent = prompt;
  const st = await call("GetSettings");
  state.rawToken = st.mcpToken || "";
  state.settings = { ...(state.settings || {}), ...st };
  $("#mcpPort").value = st.mcpPort || 8765;
  $("#mcpToken").value = st.mcpToken || "";
  renderAgentConfig();
  setTransportUI(st.mcpTransport || "stdio");
  await refreshMCPStatus();
  await refreshPythonStatus();
}

function setTransportUI(t) {
  $$("#transportSeg button").forEach((b) => b.classList.toggle("active", b.dataset.transport === t));
  state.settings.mcpTransport = t;
  $("#httpRow").style.opacity = t === "streamable-http" ? "1" : "0.55";
}

async function refreshPythonStatus() {
  const p = await call("DetectPython");
  state.python = p;
  const ready = p.depsOk;
  const el = $("#pythonStatusText");
  if (el) {
    el.innerHTML = ready
      ? `<span class="env-ok">环境就绪</span>：${esc(p.venvPython || p.systemPython)}`
      : `<span class="env-warn">未就绪</span> ${esc(p.message || "Python 环境未就绪")}<br/><span class="muted">未创建 .venv 不影响文件浏览、运行 R、设置等功能；MCP 需要 Python。</span>`;
  }
  const b = $("#btnSetupVenv");
  if (b) b.disabled = !p.systemOk;
}

async function refreshRStatus() {
  try {
    const r = await call("DetectR");
    state.r = r;
    if (r && r.installed && r.version) {
      const m = String(r.version).match(/(\d+\.\d+(?:\.\d+)?)/);
      if (m) state.localRVersion = m[1];
    }
    updateLocalRVersionBadges();
    const el = $("#rStatusText");
    if (el) {
      el.innerHTML = r.installed
        ? `<span class="env-ok">R 环境就绪</span>：${esc(r.version || r.rscriptPath || "")}`
        : `<span class="env-warn">未检测到 R</span> ${esc(r.message || "")}`;
    }
  } catch (e) {
    const el = $("#rStatusText");
    if (el) el.innerHTML = `<span class="env-warn">检测失败</span> ${esc(String(e))}`;
  }
}

async function refreshMCPStatus() {
  const st = await call("MCPStatus");
  state.mcpRunning = st.running;
  $("#mcpStatusDot").classList.toggle("on", st.running);
  $("#mcpStatusText").textContent = st.running
    ? `运行中 · ${st.url || ""}${st.uptimeSec ? " · " + st.uptimeSec + "s" : ""}`
    : (st.lastError || "未启动");
  $("#mcpLogs").textContent = (st.logs || []).join("\n") || "(无日志)";
  $("#btnStartMCP").disabled = st.running;
  $("#btnStopMCP").disabled = !st.running;
}

function ensurePythonThen(fn) {
  const p = state.python || {};
  if (p.depsOk) return fn();
  openModal({
    title: "需要 Python 环境（仅 MCP 需要）",
    body: `当前未检测到可用的 Python / .venv（${esc(p.message || "")}）。<br/>你可以选择：<br/>① 打开 Python 官方下载页手动安装；<br/>② 一键安装 Python 并自动创建 .venv、安装 core/requirements.txt。`,
    actions: [
      { label: "取消" },
      { label: "打开下载页", onClick: () => call("OpenPythonDownload") },
      { label: "一键安装并创建环境", primary: true, onClick: () => installPythonFlow() },
    ],
  });
}

async function installPythonFlow() {
  const logs = $("#pythonLogs");
  logs.classList.remove("hidden");
  logs.textContent = "";
  const append = (s) => { logs.textContent += s + "\n"; logs.scrollTop = logs.scrollHeight; };
  try {
    if (!state.python || !state.python.systemOk) {
      append("未检测到系统 Python，尝试通过 winget 安装…");
      await call("InstallPython");
      append("Python 安装命令完成，重新检测…");
    }
    append("创建 .venv 并安装依赖…");
    await call("SetupVenv");
    append("完成。");
    await refreshPythonStatus();
  } catch (e) {
    append("失败：" + e);
    await refreshPythonStatus();
  }
}

/* ---------------- settings ---------------- */
function effectiveMode() {
  if (state.theme === "light" || state.theme === "dark") return state.theme;
  const sysDark = window.matchMedia && window.matchMedia("(prefers-color-scheme: dark)").matches;
  return sysDark ? "dark" : "light";
}

function themePreviewHTML(pal, isMosaic = false) {
  return `
        <span class="theme-card-preview${isMosaic ? " mosaic-preview" : ""}" style="background:${pal.bg};border-color:${pal.aux}">
          <span class="theme-card-side" style="background:${pal.card};border-color:${pal.aux}">
            <i style="background:${pal.primary}"></i>
            <i style="background:${pal.text2}"></i>
            <i style="background:${pal.text2}"></i>
          </span>
          <span class="theme-card-main">
            <span class="theme-card-line" style="background:${pal.text}"></span>
            <span class="theme-card-line short" style="background:${pal.text2}"></span>
            <span class="theme-card-chips">
              <b style="background:${pal.primary}"></b>
              <b style="background:${pal.emphasis}"></b>
              <b style="background:${pal.aux};border:1px solid ${pal.text2}33"></b>
            </span>
          </span>
        </span>`;
}

function renderThemePresets() {
  const wrap = $("#themePresets");
  if (!wrap) return;
  const activeId = state.themePreset;
  const cards = THEME_PRESETS.map((p) => {
    const pal = p[effectiveMode()];
    const selected = p.id === activeId;
    const isMosaic = Boolean(p.special);
    return `
      <button class="theme-card${selected ? " active" : ""}${isMosaic ? " theme-card-mosaic" : ""}" data-preset="${p.id}" title="${esc(p.desc)}" aria-label="主题预设 ${esc(p.name)}">
        ${themePreviewHTML(pal, isMosaic)}
        <span class="theme-card-head">
          <span class="theme-card-name">${esc(p.name)}</span>
          ${isMosaic ? '<span class="theme-card-badge">特殊</span>' : ""}
        </span>
        <span class="theme-card-desc">${esc(p.desc)}</span>
      </button>`;
  }).join("");
  const custom = normalizeCustomTheme(state.customTheme);
  const cpal = custom[effectiveMode()];
  const customSelected = activeId === CUSTOM_PRESET_ID;
  const customCard = `
    <button class="theme-card theme-card-custom${customSelected ? " active" : ""}" data-preset="${CUSTOM_PRESET_ID}" title="自定义各部分的主题色" aria-label="自定义主题">
      ${themePreviewHTML(cpal)}
      <span class="theme-card-name">自定义</span>
      <span class="theme-card-desc">自由修改背景、卡片、文字与强调色，浅色/深色各配一套。</span>
    </button>`;
  wrap.innerHTML = cards + customCard;
  $$("#themePresets .theme-card").forEach((b) => {
    b.onclick = () => selectThemePreset(b.dataset.preset);
  });
  renderCustomThemePanel();
}

function renderCustomThemePanel() {
  const panel = $("#customThemePanel");
  if (!panel) return;
  const show = state.themePreset === CUSTOM_PRESET_ID;
  panel.classList.toggle("hidden", !show);
  if (!show) return;
  const custom = normalizeCustomTheme(state.customTheme);
  const mode = effectiveMode();
  const pal = custom[mode];
  const grid = $("#customThemeFields");
  if (!grid) return;
  grid.innerHTML = CUSTOM_COLOR_FIELDS.map((f) => `
    <label class="custom-color-row">
      <input type="color" data-mode="${mode}" data-key="${f.key}" value="${pal[f.key]}" aria-label="自定义${f.label}" />
      <span class="custom-color-label">${f.label}</span>
      <code class="custom-color-hex">${pal[f.key]}</code>
    </label>`).join("");
  $$("#customThemeFields input[type=color]").forEach((inp) => {
    inp.oninput = () => {
      const m = inp.dataset.mode, k = inp.dataset.key;
      const next = normalizeCustomTheme(state.customTheme);
      next[m][k] = inp.value.toUpperCase();
      state.customTheme = next;
      const hexEl = inp.parentElement && inp.parentElement.querySelector(".custom-color-hex");
      if (hexEl) hexEl.textContent = next[m][k];
      applyTheme(state.theme, state.accent, state.themePreset, state.customTheme);
      // Update the custom preset preview in place (re-rendering the whole list
      // would destroy the color input while the native picker is open).
      const preview = document.querySelector("#themePresets .theme-card-custom .theme-card-preview");
      if (preview) preview.outerHTML = themePreviewHTML(next[m]);
      if (state.settings) state.settings.customTheme = state.customTheme;
      call("SaveSettings", collectSettings()).catch(() => {});
    };
  });
  const modeLabel = $("#customThemeModeLabel");
  if (modeLabel) modeLabel.textContent = mode === "dark" ? "当前正在编辑：深色" : "当前正在编辑：浅色";
}

async function selectThemePreset(id) {
  state.themePreset = id;
  if (id === CUSTOM_PRESET_ID) state.customTheme = normalizeCustomTheme(state.customTheme);
  if (state.settings) state.settings.themePreset = id;
  applyTheme(state.theme, state.accent, id, state.customTheme);
  renderThemePresets();
  try { await call("SaveSettings", collectSettings()); } catch (e) {}
  const name = id === CUSTOM_PRESET_ID ? "自定义" : findPreset(id).name;
  toast("主题：" + name);
}

function fillSettingsForm(s) {
  $("#rscriptPath").value = s.rscriptPath || "";
  $("#pythonPath").value = s.pythonPath || "";
  $("#projectRoot").value = s.projectRoot || state.root || "";
  state.theme = s.theme || "system";
  state.themePreset = normalizePresetId(s.themePreset || "classic-r");
  state.customTheme = normalizeCustomTheme(s.customTheme || state.customTheme);
  renderThemePresets();
  $$("#themeSeg button").forEach((b) => b.classList.toggle("active", b.dataset.theme === (s.theme || "system")));
  $("#mcpPort").value = s.mcpPort || 8765;
  $("#mcpToken").value = s.mcpToken || "";
  setTransportUI(s.mcpTransport || "stdio");
  const mirrorUrl = s.cranMirror || "https://mirrors.tuna.tsinghua.edu.cn/CRAN/";
  const mirrorInp = $("#cranMirrorUrl");
  if (mirrorInp) mirrorInp.value = mirrorUrl;
  syncMirrorPresetSelect(mirrorUrl);
  const srcSel = $("#pkgSearchSource");
  if (srcSel) srcSel.value = s.pkgSearchSource || "auto";
  updatePkgMirrorBadge();
}

function collectSettings() {
  const s = { ...state.settings };
  s.theme = state.theme;
  s.themePreset = state.themePreset;
  s.customTheme = normalizeCustomTheme(state.customTheme);
  s.accent = getActivePalette(effectiveMode()).primary;
  s.rscriptPath = $("#rscriptPath").value.trim();
  s.pythonPath = $("#pythonPath").value.trim();
  s.mcpTransport = state.settings.mcpTransport || "stdio";
  s.mcpPort = parseInt($("#mcpPort").value || "8765", 10);
  s.mcpToken = $("#mcpToken").value.trim();
  const mirrorInp = $("#cranMirrorUrl");
  if (mirrorInp) s.cranMirror = mirrorInp.value.trim() || "https://mirrors.tuna.tsinghua.edu.cn/CRAN/";
  const srcSel = $("#pkgSearchSource");
  if (srcSel) s.pkgSearchSource = srcSel.value || "auto";
  return s;
}

/* ---------------- events ---------------- */
function bindEvents() {
  $$(".nav-item").forEach((b) => (b.onclick = () => showPage(b.dataset.page)));
  $("#btnTheme").onclick = async () => {
    const order = ["light", "dark", "system"];
    const next = order[(order.indexOf(state.theme) + 1) % order.length];
    applyTheme(next, state.accent, state.themePreset, state.customTheme);
    state.settings.theme = next;
    $$("#themeSeg button").forEach((b) => b.classList.toggle("active", b.dataset.theme === next));
    renderThemePresets();
    await call("SaveSettings", collectSettings());
    toast("主题：" + ({ light: "浅色", dark: "深色", system: "跟随系统" }[next]));
  };
  $("#btnChooseRoot").onclick = chooseRoot;
  $("#btnSettingsChooseRoot").onclick = chooseRoot;

  // files
  $("#btnRefreshTasks").onclick = () => refreshFiles(true);
  $("#btnRefreshFiles").onclick = () => refreshFiles(true);
  $("#btnPromptGen").onclick = openPromptModal;

  // select all checkbox in file table header
  const fileSelectAll = $("#fileSelectAll");
  if (fileSelectAll) {
    fileSelectAll.onchange = () => {
      const t = currentTask();
      if (!t) return;
      if (fileSelectAll.checked) {
        t.files.forEach((f) => state.selectedFiles.add(f.name));
      } else {
        state.selectedFiles.clear();
      }
      syncFileSelectionUI();
    };
  }

  // footer actions work on single or multiple selected files
  const selListRel = () => {
    const t = currentTask();
    const list = currentSelectedFiles();
    if (!t || !list.length) { toast("先选择文件"); return []; }
    return list.map((f) => ({ f, rel: t.path + "/" + f.name }));
  };
  $("#btnFileOpen").onclick = async () => {
    const items = selListRel();
    for (const cur of items) {
      try { await call("OpenPath", cur.rel); } catch (e) { toast("打开失败：" + e); }
    }
  };
  $("#btnFileRename").onclick = async () => {
    const items = selListRel();
    if (items.length !== 1) return;
    const cur = items[0];
    const oldName = cur.f.name;
    const nn = await promptModal("重命名", oldName, "新名称");
    if (nn && nn.trim() && nn !== oldName) {
      try { await call("RenamePath", cur.rel, nn.trim()); toast("已重命名"); await refreshTasks(true); }
      catch (e) { toast("重命名失败：" + e); }
    }
  };
  $("#btnFileDelete").onclick = () => {
    const items = selListRel();
    if (!items.length) return;
    const previewNames = items.slice(0, 8).map((x) => `<b>${esc(x.f.name)}</b>`).join("、");
    const more = items.length > 8 ? ` 等共 <b>${items.length}</b> 个文件` : "";
    const msg = items.length === 1
      ? `确定删除 ${previewNames} 吗？该操作不可撤销。`
      : `确定删除 ${previewNames}${more} 吗？该操作不可撤销。`;
    openModal({
      title: items.length === 1 ? "确认删除" : `确认批量删除（${items.length} 个）`,
      body: msg,
      actions: [
        { label: "取消" },
        { label: "删除", primary: true, onClick: async () => {
          let okCount = 0;
          for (const cur of items) {
            try { await call("DeletePath", cur.rel); okCount++; }
            catch (e) { toast(`删除 ${cur.f.name} 失败：` + e); }
          }
          state.selectedFile = null;
          state.selectedFiles.clear();
          state.lastFileIdx = -1;
          toast(items.length === 1 ? "已删除" : `已删除 ${okCount} 个文件`);
          await refreshFiles(true);
        } },
      ],
    });
  };
  $("#btnNewTask").onclick = async () => {
    const name = await promptModal("新建任务文件夹", "", "任务名（即文件主名）");
    if (name && name.trim()) {
      try { await call("CreateDir", "working_place", name.trim()); toast("已创建"); await refreshTasks(); }
      catch (e) { toast("创建失败：" + e); }
    }
  };
  $("#btnTaskNewFolder").onclick = async () => {
    const parent = "working_place/" + state.selectedTask;
    const name = await promptModal("新建文件夹", "", "文件夹名");
    if (name && name.trim()) {
      try { await call("CreateDir", parent, name.trim()); toast("已创建"); await refreshTasks(); }
      catch (e) { toast("创建失败：" + e); }
    }
  };
  $("#btnTaskImport").onclick = async () => {
    const parent = "working_place/" + state.selectedTask;
    try { const r = await call("ImportFile", parent); if (r) { toast("已导入：" + String(r).split("/").pop()); await refreshFiles(true); } }
    catch (e) { toast("导入失败：" + e); }
  };
  $("#btnTaskReveal").onclick = async () => {
    try { await call("RevealPath", "working_place/" + state.selectedTask); } catch (e) { toast("打开失败：" + e); }
  };

  // run
  $("#runRefreshScripts").onclick = refreshScripts;
  $("#runScriptSelect").onchange = () => ($("#runScriptPath").textContent = "");
  $("#runBtn").onclick = () => runScript($("#runScriptSelect").value);

  // agent
  $$("#transportSeg button").forEach((b) => (b.onclick = async () => {
    setTransportUI(b.dataset.transport);
    await call("SaveSettings", collectSettings());
    await refreshAgentPage();
  }));
  $("#btnGenToken").onclick = async () => { $("#mcpToken").value = await call("GenerateToken"); await refreshAgentPage(); };
  const toggleTokenBtn = $("#btnToggleToken");
  if (toggleTokenBtn) toggleTokenBtn.onclick = () => {
    state.showToken = !state.showToken;
    toggleTokenBtn.title = state.showToken ? "隐藏 Token" : "显示 Token";
    renderAgentConfig();
  };
  $("#btnStartMCP").onclick = async () => {
    await call("SaveSettings", collectSettings());
    ensurePythonThen(async () => {
      try { await call("StartMCP"); await refreshMCPStatus(); toast("MCP 服务已启动"); }
      catch (e) { toast("启动失败：" + e); await refreshMCPStatus(); }
    });
  };
  $("#btnStopMCP").onclick = async () => { await call("StopMCP"); await refreshMCPStatus(); toast("已停止"); };
  $("#btnCopyConfig").onclick = async () => {
    const raw = state.rawConfig || $("#clientConfig").textContent;
    const ok = await call("CopyText", raw);
    toast(ok ? "配置已复制到剪贴板（含真实 Token）" : "复制失败");
  };
  $("#btnCopyPrompt").onclick = async () => {
    const ok = await call("CopyText", $("#agentPrompt").textContent);
    toast(ok ? "接入提示已复制到剪贴板" : "复制失败");
  };
  $("#btnSetupVenv").onclick = installPythonFlow;
  $("#btnInstallPython").onclick = async () => {
    const logs = $("#pythonLogs"); logs.classList.remove("hidden"); logs.textContent = "";
    try { await call("InstallPython"); await refreshPythonStatus(); }
    catch (e) { logs.textContent += "\n失败：" + e; }
  };
  $("#btnOpenPython").onclick = () => call("OpenPythonDownload");
  $("#btnDetectPython").onclick = refreshPythonStatus;

  // R env (settings page)
  const btnR = $("#btnDetectR");
  if (btnR) btnR.onclick = refreshRStatus;
  const btnRInstall = $("#btnInstallR");
  if (btnRInstall) btnRInstall.onclick = async () => {
    const logs = $("#rInstallLogs");
    if (logs) { logs.classList.remove("hidden"); logs.textContent = ""; }
    btnRInstall.disabled = true;
    try { await call("InstallR"); await refreshRStatus(); }
    catch (e) { if (logs) logs.textContent += "\n失败：" + e; }
    finally { btnRInstall.disabled = false; }
  };
  const btnRDown = $("#btnOpenRDownload");
  if (btnRDown) btnRDown.onclick = () => call("OpenRDownload");

  // terminal
  const btnClear = $("#btnClearTerminal");
  if (btnClear) btnClear.onclick = termReset;

  // packages page events
  bindPackagesEvents();

  // prompt modal data files (multi-select)
  const pgDataEl = $("#pgDataFiles");
  if (pgDataEl) pgDataEl.addEventListener("change", () => { generatePrompt(); });

  // settings
  $$("#themeSeg button").forEach((b) => (b.onclick = async () => {
    applyTheme(b.dataset.theme, state.accent, state.themePreset, state.customTheme);
    state.settings.theme = b.dataset.theme;
    $$("#themeSeg button").forEach((x) => x.classList.toggle("active", x === b));
    renderThemePresets();
    await call("SaveSettings", collectSettings());
  }));
  $("#btnSaveSettings").onclick = async () => {
    try {
      const saved = await call("SaveSettings", collectSettings());
      state.settings = saved; state.root = saved.projectRoot || state.root;
      state.theme = saved.theme || "system";
      state.themePreset = normalizePresetId(saved.themePreset || "classic-r");
      state.customTheme = normalizeCustomTheme(saved.customTheme);
      applyTheme(state.theme, state.accent, state.themePreset, state.customTheme);
      renderThemePresets();
      $("#projectRoot").value = saved.projectRoot || state.root;
      $("#rootPath").textContent = state.root.split(/[\\/]/).filter(Boolean).pop();
      $("#rootPath").title = state.root;
      syncMirrorPresetSelect(saved.cranMirror);
      updatePkgMirrorBadge();
      const storeSrc = $("#pkgStoreSearchSrc");
      if (storeSrc) storeSrc.value = saved.pkgSearchSource || "auto";
      toast("设置已保存");
    } catch (e) { toast("保存失败：" + e); }
  };

  const versionPill = $("#versionPill");
  if (versionPill) versionPill.onclick = () => showPage("about");

  // about
  $("#btnCheckUpdate").onclick = async () => {
    const btn = $("#btnCheckUpdate");
    btn.disabled = true;
    $("#updateStatus").textContent = "正在检查更新…";
    try {
      const st = await call("CheckUpdate");
      renderUpdateStatus(st);
    } catch (e) {
      $("#updateStatus").textContent = "检查更新失败：" + e;
    } finally {
      btn.disabled = false;
    }
  };
  const btnOpenRelease = $("#btnOpenRelease");
  if (btnOpenRelease) btnOpenRelease.onclick = () => {
    call("OpenReleasePage", (state.updateInfo && state.updateInfo.releaseUrl) || "");
  };
  const btnSkip = $("#btnSkipUpdate");
  if (btnSkip) btnSkip.onclick = () => { $("#updatePanel").classList.add("hidden"); };
  const btnDownload = $("#btnDownloadUpdate");
  if (btnDownload) btnDownload.onclick = () => startUpdateDownload();
  const btnCancelUpdate = $("#btnCancelUpdate");
  if (btnCancelUpdate) btnCancelUpdate.onclick = () => {
    btnCancelUpdate.disabled = true;
    call("CancelUpdateDownload").catch(() => {});
  };

  // close dialog & prompt modal events
  $("#pgClose").onclick = closePromptModal;
  $("#pgRegenerate").onclick = () => generatePrompt();
  $("#pgCopy").onclick = async () => {
    const text = $("#pgOutput").textContent || "";
    if (!text) return toast("请先生成提示词");
    const ok = await call("CopyText", text);
    toast(ok ? "提示词已复制到剪贴板" : "复制失败");
  };
  $("#promptMask").addEventListener("click", (e) => { if (e.target.id === "promptMask") closePromptModal(); });

  // python log event from Go
  if (window.runtime && window.runtime.EventsOn) {
    window.runtime.EventsOn("app:close-requested", showCloseDialog);
    window.runtime.EventsOn("mcp:autostart-failed", (msg) => {
      const st = $("#mcpStatusText");
      if (st) st.textContent = "自动启动失败：" + msg;
    });
    const appendEnvLog = (sel) => (line) => {
      const logs = $(sel);
      if (logs) {
        logs.classList.remove("hidden");
        logs.textContent += line + "\n";
        logs.scrollTop = logs.scrollHeight;
      }
    };
    window.runtime.EventsOn("r:log", appendEnvLog("#rInstallLogs"));
    window.runtime.EventsOn("python:log", appendEnvLog("#pythonLogs"));
    window.runtime.EventsOn("r:output", (payload) => {
      if (!payload) return;
      if (payload.stream === "stderr") termAppend(payload.text + "\n", "term-stderr");
      else termAppend(payload.text + "\n", "");
    });
    window.runtime.EventsOn("rpkg:log", (payload) => {
      if (!payload) return;
      if (payload.stream === "stderr") pkgTermAppend(payload.text + "\n", "term-stderr");
      else pkgTermAppend(payload.text + "\n", "");
    });
    window.runtime.EventsOn("mcp:auto-attached", () => {
      refreshMCPStatus().catch(() => {});
    });
    window.runtime.EventsOn("update:progress", (p) => {
      if (!p) return;
      const bar = $("#updateProgressBar");
      const ptxt = $("#updateProgressText");
      const total = p.total || 0;
      const pct = total > 0 ? Math.min(100, Math.round((p.received / total) * 100)) : 0;
      if (bar) bar.style.width = pct + "%";
      if (ptxt) ptxt.textContent = total > 0
        ? `已下载 ${fmtSize(p.received)} / ${fmtSize(total)}（${pct}%）`
        : `已下载 ${fmtSize(p.received)}`;
    });
  }
}

async function chooseRoot() {
  try {
    const dir = await call("ChooseRoot");
    if (dir) {
      state.root = dir;
      $("#rootPath").textContent = dir;
      $("#projectRoot").value = dir;
      state.settings.projectRoot = dir;
      await refreshTasks();
      await refreshPythonStatus();
      toast("已更换项目根目录");
    }
  } catch (e) { toast(String(e)); }
}

function setupEvents() {
  // periodic MCP status refresh while on agent page
  clearInterval(state.mcpPoll);
  state.mcpPoll = setInterval(() => {
    if ($("#page-agent").classList.contains("active")) refreshMCPStatus().catch(() => {});
  }, 2500);
  // lightweight auto-refresh of the task/file browser so Agent outputs show up
  clearInterval(state.filesPoll);
  state.filesPoll = setInterval(() => {
    if ($("#page-files").classList.contains("active")) {
      refreshTasks(false).catch(() => {});
    }
  }, 4000);
}

/* ---------------- prompt generator ---------------- */
const pg = { selectedOutputs: new Set(), analysis: "", options: null, tasks: [] };

async function openPromptModal() {
  try { pg.tasks = await call("ListTasks"); } catch (e) { pg.tasks = []; }
  if (!pg.options) {
    try { pg.options = await call("PromptOptions"); } catch (e) { pg.options = { outputs: [], analysis: [] }; }
  }
  const taskSel = $("#pgTask");
  taskSel.innerHTML = "";
  for (const t of pg.tasks) {
    const o = document.createElement("option");
    o.value = t.name; o.textContent = t.name;
    taskSel.appendChild(o);
  }
  if (state.selectedTask) taskSel.value = state.selectedTask;
  if (!taskSel.value && pg.tasks.length) taskSel.value = pg.tasks[0].name;
  taskSel.onchange = () => { fillPgDataFiles(); generatePrompt(); };
  fillPgDataFiles();
  renderPgOutputs();
  renderPgAnalysis();
  $("#pgExtra").oninput = () => generatePrompt();
  generatePrompt();
  $("#promptMask").classList.remove("hidden");
}

function closePromptModal() { $("#promptMask").classList.add("hidden"); }

function renderPgOutputs() {
  const outWrap = $("#pgOutputs");
  const cur = Array.from(new Set([...(pg.options.outputs || []), ...pg.selectedOutputs]));
  outWrap.innerHTML = "";
  for (const label of cur) {
    const b = document.createElement("button");
    b.className = "tag" + (pg.selectedOutputs.has(label) ? " active" : "");
    b.textContent = label;
    b.onclick = () => {
      if (pg.selectedOutputs.has(label)) pg.selectedOutputs.delete(label); else pg.selectedOutputs.add(label);
      b.classList.toggle("active");
      generatePrompt();
    };
    outWrap.appendChild(b);
  }
  const inp = document.createElement("input");
  inp.className = "tag-input";
  inp.placeholder = "自定义标签，回车添加";
  inp.onkeydown = (ev) => {
    if (ev.key === "Enter" && inp.value.trim()) {
      ev.preventDefault();
      const v = inp.value.trim();
      pg.selectedOutputs.add(v);
      renderPgOutputs();
      const inp2 = $("#pgOutputs .tag-input");
      if (inp2) inp2.focus();
      generatePrompt();
    }
  };
  outWrap.appendChild(inp);
}

function renderPgAnalysis() {
  const aWrap = $("#pgAnalysis");
  aWrap.innerHTML = "";
  for (const a of (pg.options.analysis || [])) {
    const b = document.createElement("button");
    b.className = "tag" + (pg.analysis === a ? " active" : "");
    b.textContent = a;
    b.onclick = () => {
      pg.analysis = (pg.analysis === a ? "" : a);
      Array.from(aWrap.children).forEach((x) => x.classList.toggle("active", x.textContent === pg.analysis));
      generatePrompt();
    };
    aWrap.appendChild(b);
  }
}

function fillPgDataFiles() {
  const taskName = $("#pgTask").value;
  const t = pg.tasks.find((x) => x.name === taskName);
  const box = $("#pgDataFiles");
  if (!box) return;
  const prev = new Set(Array.from(box.querySelectorAll("input[type=checkbox]:checked")).map((x) => x.value));
  // Pre-check data files that are currently multi-selected in the task file list.
  if (prev.size === 0 && taskName === state.selectedTask && state.selectedFiles && state.selectedFiles.size > 0) {
    for (const full of state.selectedFiles) {
      prev.add(full.split("/").pop());
    }
  }
  box.innerHTML = "";
  if (t) {
    for (const f of t.files) {
      const name = f.name.split("/").pop();
      if (["xlsx", "xls", "csv", "txt", "tsv", "json"].includes((f.ext || "").toLowerCase())) {
        const id = "pgdf_" + Math.random().toString(36).slice(2, 8);
        const label = document.createElement("label");
        label.className = "check-item";
        label.innerHTML = `<input type="checkbox" id="${id}" value="${esc(name)}" ${prev.has(name) ? "checked" : ""}/><span>${esc(name)}</span>`;
        box.appendChild(label);
      }
    }
  }
  if (!box.children.length) {
    box.innerHTML = `<span class="muted">该任务下未发现数据文件（xlsx/csv/txt/tsv/json）</span>`;
  }
}

async function generatePrompt() {
  try {
    const req = {
      taskName: $("#pgTask").value || "",
      dataFiles: Array.from(document.querySelectorAll("#pgDataFiles input[type=checkbox]:checked")).map((x) => x.value),
      outputs: Array.from(pg.selectedOutputs),
      analysis: pg.analysis || "",
      extra: $("#pgExtra").value || "",
    };
    const text = await call("BuildPrompt", req);
    $("#pgOutput").textContent = text;
  } catch (e) {
    $("#pgOutput").textContent = "生成失败：" + e;
  }
}

/* ---------------- close confirmation dialog ---------------- */
function showCloseDialog() {
  const m = $("#modalMask .modal");
  if (m) m.classList.add("close-dialog");

  const titleEl = $("#modalTitle");
  titleEl.innerHTML = `
    <div class="close-head">
      <span class="close-head-ico" aria-hidden="true">
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
          <path d="M18.36 6.64a9 9 0 1 1-12.73 0"/><line x1="12" y1="2" x2="12" y2="12"/>
        </svg>
      </span>
      <div class="close-head-text">
        <div class="close-head-title">关闭 AI-R</div>
        <div class="close-head-sub">选择关闭窗口后的运行方式</div>
      </div>
      <button type="button" class="close-x-btn" id="closeDialogX" title="取消" aria-label="取消">
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round">
          <line x1="6" y1="6" x2="18" y2="18"/><line x1="18" y1="6" x2="6" y2="18"/>
        </svg>
      </button>
    </div>`;
  const xBtn = $("#closeDialogX");
  if (xBtn) xBtn.onclick = closeModal;

  const bodyEl = $("#modalBody");
  bodyEl.innerHTML = "";
  const list = document.createElement("div");
  list.className = "choice-list";

  const chevronSvg = `<svg class="choice-chevron" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><polyline points="9 6 15 12 9 18"/></svg>`;
  const mkBtn = ({ icon, title, badge, desc, cls, fn }) => {
    const b = document.createElement("button");
    b.type = "button";
    b.className = "choice-btn" + (cls ? " " + cls : "");
    b.innerHTML = `
      <span class="choice-ico" aria-hidden="true">${icon}</span>
      <span class="choice-content">
        <span class="choice-title-row">
          <span class="choice-title">${esc(title)}</span>
          ${badge ? `<span class="choice-badge">${esc(badge)}</span>` : ""}
        </span>
        <span class="choice-desc">${esc(desc)}</span>
      </span>
      ${chevronSvg}`;
    b.onclick = async () => { closeModal(); try { await fn(); } catch (e) { toast(String(e)); } };
    return b;
  };

  list.appendChild(mkBtn({
    icon: `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="4" width="18" height="14" rx="2"/><path d="M8 20h8"/><path d="M12 18v2"/><path d="M9 11l3 3 3-3"/></svg>`,
    title: "最小化到托盘",
    badge: "推荐",
    desc: "隐藏窗口到系统托盘，保持 MCP 服务在后台运行，点击托盘图标可随时恢复。",
    cls: "choice-primary",
    fn: () => call("HideWindowToTray"),
  }));
  list.appendChild(mkBtn({
    icon: `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="4" width="18" height="16" rx="2"/><line x1="3" y1="9" x2="21" y2="9"/><line x1="10" y1="13" x2="14" y2="17"/><line x1="14" y1="13" x2="10" y2="17"/></svg>`,
    title: "仅关闭界面（不关闭 MCP 服务）",
    desc: "退出桌面界面释放内存，后台 MCP 服务继续运行，下次打开自动接管。",
    cls: "",
    fn: () => call("CloseUIOnly"),
  }));
  list.appendChild(mkBtn({
    icon: `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round"><path d="M9 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h4"/><polyline points="16 17 21 12 16 7"/><line x1="21" y1="12" x2="9" y2="12"/></svg>`,
    title: "完全退出",
    desc: "停止本地 MCP 服务并完全退出 AI-R。",
    cls: "choice-danger",
    fn: () => call("ExitApp"),
  }));
  bodyEl.appendChild(list);

  const ac = $("#modalActions");
  ac.innerHTML = `<span class="close-foot-hint">按 Esc 或点击空白处取消</span>`;
  const cancelBtn = document.createElement("button");
  cancelBtn.type = "button";
  cancelBtn.className = "btn ghost small";
  cancelBtn.textContent = "取消";
  cancelBtn.onclick = closeModal;
  ac.appendChild(cancelBtn);

  $("#modalMask").classList.remove("hidden");
}


/* ---------------- draggable splitters (proportional / 等比) ---------------- */
function _isColumn(parent) {
  return getComputedStyle(parent).flexDirection === "column";
}

// Apply a proportional split: prev gets `ratio` of the space, next gets the rest.
// Both panes use flex-grow with flex-basis 0 so they scale proportionally when
// the window (or parent) is resized.
function applySplitRatio(prev, next, ratio) {
  ratio = Math.min(0.95, Math.max(0.05, ratio));
  prev.style.flex = ratio.toFixed(5) + " 1 0";
  next.style.flex = (1 - ratio).toFixed(5) + " 1 0";
  prev.style.width = ""; prev.style.height = "";
  next.style.width = ""; next.style.height = "";
  prev.style.maxHeight = "none"; next.style.maxHeight = "none";
  prev.style.maxWidth = "none"; next.style.maxWidth = "none";
  prev.dataset.splitRatio = String(ratio);
}

function clearSplitRatio(prev, next) {
  prev.style.flex = ""; prev.style.width = ""; prev.style.height = "";
  prev.style.maxHeight = ""; prev.style.maxWidth = "";
  delete prev.dataset.splitRatio;
  next.style.flex = ""; next.style.width = ""; next.style.height = "";
  next.style.maxHeight = ""; next.style.maxWidth = "";
}

// Generic splitter: separates prev sibling and next sibling inside `parent`.
// Horizontal parent (row) => drag changes width ratio
// Column parent => drag changes height ratio
function initSplitter(splitter, parent, prev, next, opts) {
  if (!splitter || !parent || !prev || !next) return;
  const MIN_PX = 70;
  let dragging = false, startPos = 0, startSize = 0, startNextSize = 0, column = false;

  const onDown = (e) => {
    if (e.button !== undefined && e.button !== 0) return;
    e.preventDefault();
    dragging = true;
    column = _isColumn(parent);
    splitter.classList.add(column ? "h" : "v");
    splitter.classList.add("dragging");
    startPos = column ? e.clientY : e.clientX;
    const prevRect = prev.getBoundingClientRect();
    const nextRect = next.getBoundingClientRect();
    startSize = column ? prevRect.height : prevRect.width;
    startNextSize = column ? nextRect.height : nextRect.width;
    document.body.style.cursor = column ? "row-resize" : "col-resize";
    document.body.style.userSelect = "none";
    try { splitter.setPointerCapture(e.pointerId); } catch (_) {}
  };

  const onMove = (e) => {
    if (!dragging) return;
    const pos = column ? e.clientY : e.clientX;
    const delta = pos - startPos;
    const total = startSize + startNextSize;
    if (total <= 0) return;
    const minR = Math.min(0.45, MIN_PX / total);
    const maxR = 1 - minR;
    let ratio = (startSize + delta) / total;
    ratio = Math.min(maxR, Math.max(minR, ratio));
    applySplitRatio(prev, next, ratio);
    if (opts && opts.onChange) opts.onChange(ratio);
  };

  const onUp = (e) => {
    if (!dragging) return;
    dragging = false;
    splitter.classList.remove("dragging");
    document.body.style.cursor = "";
    document.body.style.userSelect = "";
    try { splitter.releasePointerCapture(e.pointerId); } catch (_) {}
  };

  splitter.addEventListener("pointerdown", onDown);
  splitter.addEventListener("pointermove", onMove);
  splitter.addEventListener("pointerup", onUp);
  splitter.addEventListener("pointercancel", onUp);

  // double-click: reset to default layout (clear inline flex)
  splitter.addEventListener("dblclick", () => {
    clearSplitRatio(prev, next);
    if (opts && opts.onReset) opts.onReset();
  });
}

function syncSplitterClasses() {
  const pairs = [
    ["#splitTasks", ".files-layout"],
    ["#splitDetail", ".file-detail-body"],
  ];
  for (const [sel, parentSel] of pairs) {
    const sp = $(sel), parent = $(parentSel);
    if (!sp || !parent) continue;
    const col = getComputedStyle(parent).flexDirection === "column";
    sp.classList.toggle("h", col);
    sp.classList.toggle("v", !col);
  }
}

function setupSplitters() {
  const filesLayout = document.querySelector(".files-layout");
  const taskPane = document.querySelector(".task-list-pane");
  const detailPane = document.querySelector(".file-detail-pane");
  const detailBody = document.querySelector(".file-detail-body");
  const tableWrap = document.querySelector(".file-table-wrap");
  const previewPane = document.querySelector("#previewPane");

  initSplitter($("#splitTasks"), filesLayout, taskPane, detailPane);
  initSplitter($("#splitDetail"), detailBody, tableWrap, previewPane);
  syncSplitterClasses();
  window.addEventListener("resize", syncSplitterClasses);
}



/* ---------------- frameless window controls ---------------- */

function bindWindowControls() {

  const min = $("#btnWinMin"), max = $("#btnWinMax"), close = $("#btnWinClose");

  if (min) min.onclick = () => window.runtime.WindowMinimise();

  if (max) max.onclick = () => { window.runtime.WindowToggleMaximise(); setTimeout(syncMaxIcon, 120); };

  if (close) close.onclick = () => window.runtime.Quit();

  window.runtime.EventsOn("wails:unmaximise", syncMaxIcon);

  window.runtime.EventsOn("wails:maximise", syncMaxIcon);

  window.addEventListener("resize", syncMaxIcon);

  syncMaxIcon();

}

function syncMaxIcon() {

  const max = $("#btnWinMax");

  if (!max || !window.runtime || !window.runtime.WindowIsMaximised) return;

  try {

    const isMax = window.runtime.WindowIsMaximised();

    max.title = isMax ? "还原" : "最大化";

    max.innerHTML = isMax

      ? '<svg class="win-ico" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6"><rect x="8" y="8" width="10" height="10" rx="1"/><path d="M6 16V6h10"/></svg>'

      : '<svg class="win-ico" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6"><rect x="6" y="6" width="12" height="12" rx="1"/></svg>';

  } catch (_) {}

}



/* ---------------- command palette (Ctrl+K) ---------------- */
const cmdState = { items: [], filtered: [], sel: 0, open: false };

function cmdCollect() {
  const items = [];
  const pages = [
    ["任务文件", "files"], ["运行 R", "run"], ["R 包", "packages"], ["接入 Agent", "agent"],
    ["设置", "settings"], ["关于与更新", "about"],
  ];
  pages.forEach(([label, page]) => items.push({ group: "页面", label, sub: "", run: () => showPage(page) }));
  (state.tasks || []).forEach((t) => {
    items.push({
      group: "任务", label: t.name, sub: t.fileCount + " 个文件",
      run: () => { showPage("files"); selectTask(t.name); },
    });
    (t.files || []).forEach((f) => {
      const rel = t.path + "/" + f.name;
      items.push({
        group: "文件", label: f.name.split("/").pop(), sub: t.name,
        run: () => {
          showPage("files");
          selectTask(t.name);
          state.selectedFile = f.name;
          state.selectedFiles.clear();
          state.selectedFiles.add(f.name);
          renderTaskDetail(t);
          previewFile(rel, f);
        },
      });
    });
  });
  return items;
}

function openCmdPalette() {
  if (cmdState.open) return;
  cmdState.open = true;
  cmdState.items = cmdCollect();
  cmdState.sel = 0;
  const mask = $("#cmdMask"), input = $("#cmdInput");
  mask.classList.remove("hidden");
  input.value = "";
  renderCmdList("");
  setTimeout(() => input.focus(), 20);
}

function closeCmdPalette() {
  cmdState.open = false;
  $("#cmdMask").classList.add("hidden");
}

function renderCmdList(q) {
  q = (q || "").trim().toLowerCase();
  const items = cmdState.items.filter((it) => !q || it.label.toLowerCase().includes(q) || (it.sub || "").toLowerCase().includes(q));
  cmdState.filtered = items.slice(0, 60);
  if (cmdState.sel >= cmdState.filtered.length) cmdState.sel = 0;
  const list = $("#cmdList");
  list.innerHTML = "";
  if (!cmdState.filtered.length) {
    const d = document.createElement("div");
    d.className = "cmd-empty";
    d.textContent = "没有匹配结果";
    list.appendChild(d);
    return;
  }
  let lastGroup = "";
  cmdState.filtered.forEach((it, idx) => {
    if (it.group !== lastGroup) {
      lastGroup = it.group;
      const g = document.createElement("div");
      g.className = "cmd-group";
      g.textContent = it.group;
      list.appendChild(g);
    }
    const b = document.createElement("button");
    b.className = "cmd-item" + (idx === cmdState.sel ? " sel" : "");
    b.dataset.idx = idx;
    b.innerHTML = `<span>${esc(it.label)}</span>${it.sub ? `<span class="cmd-sub">${esc(it.sub)}</span>` : ""}`;
    b.onmouseenter = () => { cmdState.sel = idx; highlightCmd(); };
    b.onclick = () => { closeCmdPalette(); it.run(); };
    list.appendChild(b);
  });
  highlightCmd();
}

function highlightCmd() {
  $$(".cmd-item").forEach((el) => el.classList.toggle("sel", Number(el.dataset.idx) === cmdState.sel));
}

function bindCmdPalette() {
  const mask = $("#cmdMask"), input = $("#cmdInput");
  if (!mask || !input) return;
  document.addEventListener("keydown", (e) => {
    const mod = e.ctrlKey || e.metaKey;
    if (mod && e.key.toLowerCase() === "k") {
      e.preventDefault();
      cmdState.open ? closeCmdPalette() : openCmdPalette();
      return;
    }
    if (!cmdState.open) return;
    if (e.key === "Escape") { e.preventDefault(); closeCmdPalette(); }
    else if (e.key === "ArrowDown") { e.preventDefault(); if (cmdState.filtered.length) { cmdState.sel = (cmdState.sel + 1) % cmdState.filtered.length; highlightCmd(); } }
    else if (e.key === "ArrowUp") { e.preventDefault(); if (cmdState.filtered.length) { cmdState.sel = (cmdState.sel - 1 + cmdState.filtered.length) % cmdState.filtered.length; highlightCmd(); } }
    else if (e.key === "Enter") {
      e.preventDefault();
      const it = cmdState.filtered[cmdState.sel];
      if (it) { closeCmdPalette(); it.run(); }
    }
  });
  input.addEventListener("input", () => { cmdState.sel = 0; renderCmdList(input.value); });
  mask.addEventListener("click", (e) => { if (e.target === mask) closeCmdPalette(); });
}


/* ---------------- GitHub Releases updater ---------------- */
function updateVersionPill(st) {
  const pill = $("#versionPill");
  if (!pill) return;
  if (st && st.hasUpdate) {
    pill.textContent = "检测到新版本";
    pill.classList.add("has-update");
    pill.title = "发现新版本 v" + (st.latestVersion || "") + "，点击查看并更新";
  } else {
    pill.textContent = "v" + state.version;
    pill.classList.remove("has-update");
    pill.title = "查看版本与更新";
  }
}

function renderUpdateStatus(st) {
  state.updateInfo = st || null;
  updateVersionPill(st);
  const status = $("#updateStatus");
  const panel = $("#updatePanel");
  const openRel = $("#btnOpenRelease");
  if (status) status.textContent = (st && st.message) || "";
  if (openRel) openRel.classList.toggle("hidden", !(st && (st.releaseUrl || st.hasUpdate)));
  if (!st || !st.hasUpdate) {
    if (panel) panel.classList.add("hidden");
    return;
  }
  if (panel) panel.classList.remove("hidden");
  const v = $("#updateVersion");
  if (v) v.textContent = "发现新版本 v" + (st.latestVersion || "");
  const meta = $("#updateMeta");
  if (meta) {
    const bits = [];
    if (st.publishedAt) bits.push("发布于 " + String(st.publishedAt).slice(0, 10));
    if (st.assetName) bits.push(st.assetName);
    if (st.assetSize) bits.push(fmtSize(st.assetSize));
    meta.textContent = bits.join(" · ");
  }
  const notes = $("#updateNotes");
  if (notes) notes.textContent = st.releaseNotes || "（该版本没有发布说明）";
  const prog = $("#updateProgress");
  if (prog) prog.classList.add("hidden");
  const ptxt = $("#updateProgressText");
  if (ptxt) ptxt.textContent = "";
  const btn = $("#btnDownloadUpdate");
  if (btn) { btn.disabled = false; btn.textContent = "下载并安装更新"; }
  const btnCancel = $("#btnCancelUpdate");
  if (btnCancel) { btnCancel.classList.add("hidden"); btnCancel.disabled = false; }
  const btnSkip = $("#btnSkipUpdate");
  if (btnSkip) btnSkip.classList.remove("hidden");
}

async function startUpdateDownload() {
  const st = state.updateInfo;
  if (!st || !st.downloadUrl) return toast("没有可下载的更新");
  const btn = $("#btnDownloadUpdate");
  const btnCancel = $("#btnCancelUpdate");
  const btnSkip = $("#btnSkipUpdate");
  const openRel = $("#btnOpenRelease");
  const ptxt = $("#updateProgressText");
  const prog = $("#updateProgress");
  const bar = $("#updateProgressBar");
  btn.disabled = true;
  btn.textContent = "下载中…";
  if (btnCancel) { btnCancel.classList.remove("hidden"); btnCancel.disabled = false; }
  if (btnSkip) btnSkip.classList.add("hidden");
  if (prog) prog.classList.remove("hidden");
  if (bar) bar.style.width = "0%";
  if (ptxt) ptxt.textContent = "正在连接下载服务器（超时自动切换镜像）…";
  try {
    const file = await call("DownloadUpdate", st.downloadUrl);
    if (bar) bar.style.width = "100%";
    if (ptxt) ptxt.textContent = "下载完成，正在安装并重启…";
    if (btnCancel) btnCancel.classList.add("hidden");
    await call("ApplyUpdate", file);
  } catch (e) {
    const msg = String(e || "");
    const cancelled = msg.includes("已取消");
    if (ptxt) ptxt.textContent = cancelled ? "已取消下载" : msg;
    if (openRel && !cancelled) openRel.classList.remove("hidden");
    toast(cancelled ? "已取消下载" : "下载失败，可重试或打开发布页手动下载", 4500);
    btn.disabled = false;
    btn.textContent = cancelled ? "下载并安装更新" : "重试下载并安装";
    if (btnCancel) { btnCancel.classList.add("hidden"); btnCancel.disabled = false; }
    if (btnSkip) btnSkip.classList.remove("hidden");
  }
}

/* ---------------- R packages & store ---------------- */
function updateLocalRVersionBadges() {
  let ver = state.localRVersion || "";
  if (!ver && state.r && state.r.installed && state.r.version) {
    const m = String(state.r.version).match(/(\d+\.\d+(?:\.\d+)?)/);
    if (m) ver = m[1];
  }
  const text = ver ? `本地 R ${ver}` : "未检测到 R";
  for (const id of ["#pkgLocalRVer1", "#pkgLocalRVer2"]) {
    const el = $(id);
    if (!el) continue;
    el.textContent = text;
    el.classList.toggle("missing", !ver);
    el.title = ver ? `当前本地 R 语言版本：${ver}（不兼容的包版本将标红提示）` : "未检测到本地 R 环境";
  }
}

function getPkgOpts() {
  return state.pkgOptions || { mirrors: [], searchSources: [], categories: ["全部"], localRVersion: "" };
}

function fillPkgSettingsOptions() {
  const opts = getPkgOpts();
  if (opts.localRVersion) state.localRVersion = opts.localRVersion;
  updateLocalRVersionBadges();
  const mp = $("#cranMirrorPreset");
  if (mp) {
    mp.innerHTML = "";
    for (const m of (opts.mirrors || [])) {
      const o = document.createElement("option");
      o.value = m.url;
      o.textContent = `[${m.region}] ${m.name}`;
      mp.appendChild(o);
    }
    const cust = document.createElement("option");
    cust.value = "__custom__";
    cust.textContent = "自定义源 URL";
    mp.appendChild(cust);
  }
  const fillSrcSelect = (el) => {
    if (!el) return;
    el.innerHTML = "";
    for (const s of (opts.searchSources || [])) {
      const o = document.createElement("option");
      o.value = s.id;
      o.textContent = s.name;
      el.appendChild(o);
    }
  };
  fillSrcSelect($("#pkgSearchSource"));
  fillSrcSelect($("#pkgStoreSearchSrc"));
  renderPkgCategories();
}

function syncMirrorPresetSelect(url) {
  const mp = $("#cranMirrorPreset");
  if (!mp) return;
  const norm = (u) => String(u || "").trim().replace(/\/+$/, "").toLowerCase();
  const target = norm(url);
  const found = (getPkgOpts().mirrors || []).find((m) => norm(m.url) === target);
  mp.value = found ? found.url : "__custom__";
}

function updatePkgMirrorBadge() {
  const badge = $("#btnPkgMirrorHint");
  if (!badge) return;
  const url = (state.settings && state.settings.cranMirror) || "https://mirrors.tuna.tsinghua.edu.cn/CRAN/";
  const norm = (u) => String(u || "").trim().replace(/\/+$/, "").toLowerCase();
  const found = (getPkgOpts().mirrors || []).find((m) => norm(m.url) === norm(url));
  let label = "自定义镜像";
  if (found) label = found.name.split("（")[0];
  else {
    try { label = new URL(url).host; } catch (_) {}
  }
  badge.textContent = "下载源：" + label;
}

function renderPkgCategories() {
  const wrap = $("#pkgStoreCats");
  if (!wrap) return;
  wrap.innerHTML = "";
  for (const cat of (getPkgOpts().categories || ["全部"])) {
    const b = document.createElement("button");
    b.type = "button";
    b.className = "tag" + (state.pkgCategory === cat ? " active" : "");
    b.textContent = cat;
    b.onclick = () => {
      state.pkgCategory = cat;
      $$("#pkgStoreCats .tag").forEach((x) => x.classList.toggle("active", x.textContent === cat));
      searchPkgStore(1);
    };
    wrap.appendChild(b);
  }
}

let __pkgOptsPromise = null;
async function ensurePkgOptions() {
  if (state.pkgOptions) return state.pkgOptions;
  if (!__pkgOptsPromise) {
    __pkgOptsPromise = call("GetPkgOptions")
      .then((opts) => {
        state.pkgOptions = opts;
        fillPkgSettingsOptions();
        return opts;
      })
      .catch(() => null)
      .finally(() => { __pkgOptsPromise = null; });
  }
  return __pkgOptsPromise;
}

async function initPackagesPage() {
  await ensurePkgOptions();
  updatePkgMirrorBadge();
  const storeSrc = $("#pkgStoreSearchSrc");
  if (storeSrc && state.settings) storeSrc.value = state.settings.pkgSearchSource || "auto";
  if (!state.pkgLoaded) {
    await refreshInstalledPkgs(false);
    state.pkgLoaded = true;
  }
}

function setPkgTermExpanded(expand) {
  const panel = $("#pkgTerminalPanel");
  const arrow = $("#pkgTermArrow");
  if (!panel) return;
  panel.classList.toggle("collapsed", !expand);
  if (arrow) arrow.textContent = expand ? "▾" : "▸";
}

function pkgTermAppend(text, cls) {
  const pre = $("#pkgTerminal");
  if (!pre) return;
  const span = document.createElement("span");
  if (cls) span.className = cls;
  span.textContent = text;
  pre.appendChild(span);
  pre.scrollTop = pre.scrollHeight;
}

function pkgTermReset() {
  const pre = $("#pkgTerminal");
  if (pre) pre.textContent = "";
}

function setPkgRunningUI(running, statusText) {
  state.pkgRunning = running;
  const cancelBtn = $("#btnPkgCancel");
  if (cancelBtn) cancelBtn.classList.toggle("hidden", !running);
  const st = $("#pkgTermStatus");
  if (st && statusText !== undefined) st.textContent = statusText;
  $$("#pkgStoreGrid .pkg-install-btn").forEach((b) => { b.disabled = running; });
  $$("#pkgInstalledBody .pkg-uninstall-btn").forEach((b) => { b.disabled = running; });
}

async function refreshInstalledPkgs(showToast) {
  const cnt = $("#pkgCountText");
  if (cnt) cnt.textContent = "正在读取…";
  try {
    const list = await call("ListInstalledPackages");
    state.pkgInstalled = Array.isArray(list) ? list : [];
    state.pkgInstalledSet = new Set(state.pkgInstalled.map((p) => p.name));
    renderInstalledPkgs();
    if (state.pkgStoreItems.length) renderPkgStoreGrid();
    if (showToast) toast("已刷新 R 包列表");
  } catch (e) {
    if (cnt) cnt.textContent = "读取失败";
    const body = $("#pkgInstalledBody");
    if (body) body.innerHTML = `<tr><td colspan="6" class="empty-hint">${esc(String(e))}</td></tr>`;
  }
}

function renderInstalledPkgs() {
  const body = $("#pkgInstalledBody");
  if (!body) return;
  const q = ($("#pkgFilterInput") && $("#pkgFilterInput").value || "").trim().toLowerCase();
  const showBuiltin = !!($("#pkgShowBuiltin") && $("#pkgShowBuiltin").checked);
  const all = state.pkgInstalled || [];
  let userCount = 0, builtinCount = 0;
  for (const p of all) { if (p.isBuiltin) builtinCount++; else userCount++; }
  const cnt = $("#pkgCountText");
  if (cnt) cnt.textContent = `用户包 ${userCount} · 系统内置 ${builtinCount}`;

  const filtered = all.filter((p) => {
    if (!showBuiltin && p.isBuiltin) return false;
    if (!q) return true;
    return p.name.toLowerCase().includes(q) || (p.title || "").toLowerCase().includes(q);
  });

  body.innerHTML = "";
  if (!filtered.length) {
    const hint = all.length === 0
      ? "未检测到已安装的 R 包"
      : (!showBuiltin && userCount === 0
          ? "当前暂无用户安装的 R 包，可点击右上角「R 包商店」下载，或勾选「显示系统内置包」。"
          : "没有匹配的 R 包");
    body.innerHTML = `<tr><td colspan="6" class="empty-hint">${esc(hint)}</td></tr>`;
    return;
  }
  for (const p of filtered) {
    const tr = document.createElement("tr");
    const typeBadge = p.isBuiltin
      ? `<span class="pkg-badge builtin">系统内置</span>`
      : `<span class="pkg-badge user">用户包</span>`;
    const actionHtml = p.isBuiltin
      ? `<button class="btn ghost small" disabled>内置</button>`
      : `<button class="btn danger small pkg-uninstall-btn" data-pkg="${esc(p.name)}" data-lib="${esc(p.libPath || "")}" ${state.pkgRunning ? "disabled" : ""}>卸载</button>`;
    const incompat = p.rCompat === false;
    const rverTitle = incompat
      ? `与当前本地 R ${state.localRVersion || ""} 不兼容（要求：${p.rVersion}）`
      : "适配 R 语言版本";
    tr.innerHTML = `
      <td class="pkg-name-bold" title="${esc(p.name)}">${esc(p.name)}</td>
      <td>${esc(p.version)}</td>
      <td>${typeBadge}</td>
      <td title="${esc(p.title || "")}">${esc(p.title || "—")}</td>
      <td><span class="pkg-badge rver${incompat ? " incompat" : ""}" title="${esc(rverTitle)}">${esc(p.rVersion || "通用")}</span></td>
      <td>${actionHtml}</td>`;
    body.appendChild(tr);
  }
  $$("#pkgInstalledBody .pkg-uninstall-btn").forEach((b) => {
    b.onclick = () => confirmUninstallPkg(b.dataset.pkg, b.dataset.lib);
  });
}

function confirmUninstallPkg(name, libPath) {
  openModal({
    title: "卸载 R 包",
    body: `确定要卸载 <b>${esc(name)}</b> 吗？卸载后依赖该包的脚本将无法运行。`,
    actions: [
      { label: "取消" },
      { label: "确定卸载", primary: true, onClick: () => runUninstallPkg(name, libPath) },
    ],
  });
}

async function runUninstallPkg(name, libPath) {
  setPkgTermExpanded(true);
  pkgTermReset();
  pkgTermAppend(`$ 卸载 R 包：${name}\n`, "term-prompt");
  setPkgRunningUI(true, `正在卸载 ${name}…`);
  try {
    const r = await call("UninstallPackage", name, libPath || "");
    if (r.cancelled) {
      pkgTermAppend("\n[已取消] 操作已终止。\n", "term-stderr");
      setPkgRunningUI(false, `已取消卸载 ${name}`);
      toast("已取消卸载");
    } else if (r.ok) {
      setPkgRunningUI(false, `卸载成功：${name}（${r.durationMs || 0} ms）`);
      toast(`已卸载 ${name}`);
      await refreshInstalledPkgs(false);
    } else {
      pkgTermAppend("\n[失败] " + (r.error || "未知错误") + "\n", "term-stderr");
      setPkgRunningUI(false, `卸载失败：${name}`);
      toast("卸载失败，请查看终端日志");
    }
  } catch (e) {
    pkgTermAppend("\n[错误] " + String(e) + "\n", "term-stderr");
    setPkgRunningUI(false, `卸载出错：${name}`);
    toast("卸载出错：" + e);
  }
}

async function runInstallPkg(name, repoURL) {
  name = String(name || "").trim();
  if (!name) return;
  setPkgTermExpanded(true);
  pkgTermReset();
  pkgTermAppend(`$ 安装 R 包：${name}\n`, "term-prompt");
  setPkgRunningUI(true, `正在安装 ${name}…`);
  try {
    const r = await call("InstallPackage", name, repoURL || "");
    if (r.cancelled) {
      pkgTermAppend("\n[已取消] 安装已终止。\n", "term-stderr");
      setPkgRunningUI(false, `已取消安装 ${name}`);
      toast("已取消安装");
    } else if (r.ok) {
      setPkgRunningUI(false, `安装成功：${name}（${r.durationMs || 0} ms）`);
      toast(`安装成功：${name}`);
      await refreshInstalledPkgs(false);
    } else {
      pkgTermAppend("\n[失败] " + (r.error || "未知错误") + "\n", "term-stderr");
      setPkgRunningUI(false, `安装失败：${name}`);
      toast("安装失败，请查看终端日志");
    }
  } catch (e) {
    pkgTermAppend("\n[错误] " + String(e) + "\n", "term-stderr");
    setPkgRunningUI(false, `安装出错：${name}`);
    toast("安装出错：" + e);
  }
}

function showPkgSubView(view) {
  const isStore = view === "store";
  $("#pkgInstalledView").classList.toggle("hidden", isStore);
  $("#pkgStoreView").classList.toggle("hidden", !isStore);
  if (isStore) {
    updatePkgMirrorBadge();
    if (!state.pkgStoreItems.length) searchPkgStore();
  }
}

async function searchPkgStore(page) {
  const targetPage = Math.max(1, parseInt(page || 1, 10) || 1);
  state.pkgPage = targetPage;
  const grid = $("#pkgStoreGrid");
  const wrap = $("#pkgStoreGridWrap");
  const note = $("#pkgStoreNote");
  const pager = $("#pkgStorePager");
  const q = ($("#pkgStoreQuery") && $("#pkgStoreQuery").value || "").trim();
  const srcEl = $("#pkgStoreSearchSrc");
  const src = (srcEl && srcEl.value) || (state.settings && state.settings.pkgSearchSource) || "auto";
  if (note) { note.textContent = "正在搜索…"; note.classList.remove("warn"); }
  if (grid) grid.innerHTML = `<div class="empty-hint">正在检索 R 包仓库…</div>`;
  try {
    const res = await call("SearchPackages", q, state.pkgCategory || "全部", src, targetPage, state.pkgPageSize);
    state.pkgStoreItems = (res && res.items) || [];
    state.pkgTotal = (res && res.total) || state.pkgStoreItems.length;
    state.pkgPage = (res && res.page) || targetPage;
    state.pkgTotalPages = (res && res.totalPages) || 1;
    if (note) {
      let msg = `当前搜索源：${(res && res.usedSource) || src} · 共 ${state.pkgTotal} 项（第 ${state.pkgPage} / ${state.pkgTotalPages} 页）`;
      if (res && res.fallbackNote) {
        msg = `${res.fallbackNote}（${msg}）`;
        note.classList.add("warn");
      }
      note.textContent = msg;
    }
    renderPkgStoreGrid();
    renderPkgPager();
    if (wrap) wrap.scrollTop = 0;
  } catch (e) {
    state.pkgStoreItems = [];
    state.pkgTotal = 0;
    state.pkgTotalPages = 1;
    if (pager) pager.classList.add("hidden");
    if (note) { note.textContent = "搜索失败：" + String(e); note.classList.add("warn"); }
    if (grid) grid.innerHTML = `<div class="empty-hint">无法获取包列表，可在上方切换搜索源，或使用「按包名直装」。</div>`;
  }
}

function renderPkgPager() {
  const pager = $("#pkgStorePager");
  const info = $("#pkgPagerInfo");
  const actions = $("#pkgPagerActions");
  if (!pager || !info || !actions) return;
  if (state.pkgTotalPages <= 1) {
    pager.classList.add("hidden");
    return;
  }
  pager.classList.remove("hidden");
  info.textContent = `第 ${state.pkgPage} / ${state.pkgTotalPages} 页 · 共 ${state.pkgTotal} 项`;
  actions.innerHTML = "";

  const addBtn = (label, page, disabled, active) => {
    const b = document.createElement("button");
    b.type = "button";
    b.className = "btn ghost small pkg-pager-btn" + (active ? " active" : "");
    b.textContent = label;
    b.disabled = !!disabled;
    if (!disabled && !active) b.onclick = () => searchPkgStore(page);
    actions.appendChild(b);
  };

  addBtn("上一页", state.pkgPage - 1, state.pkgPage <= 1, false);
  const start = Math.max(1, state.pkgPage - 2);
  const end = Math.min(state.pkgTotalPages, start + 4);
  const realStart = Math.max(1, end - 4);
  if (realStart > 1) {
    addBtn("1", 1, false, false);
    if (realStart > 2) {
      const dots = document.createElement("span");
      dots.className = "muted";
      dots.textContent = "…";
      actions.appendChild(dots);
    }
  }
  for (let p = realStart; p <= end; p++) {
    addBtn(String(p), p, false, p === state.pkgPage);
  }
  if (end < state.pkgTotalPages) {
    if (end < state.pkgTotalPages - 1) {
      const dots = document.createElement("span");
      dots.className = "muted";
      dots.textContent = "…";
      actions.appendChild(dots);
    }
    addBtn(String(state.pkgTotalPages), state.pkgTotalPages, false, false);
  }
  addBtn("下一页", state.pkgPage + 1, state.pkgPage >= state.pkgTotalPages, false);
}

function renderPkgStoreGrid() {
  const grid = $("#pkgStoreGrid");
  if (!grid) return;
  const items = state.pkgStoreItems || [];
  if (!items.length) {
    grid.innerHTML = `<div class="empty-hint">未找到匹配的 R 包，可换个关键词、切换分类或点击「按包名直装」。</div>`;
    return;
  }
  grid.innerHTML = "";
  for (const p of items) {
    const installed = state.pkgInstalledSet.has(p.name);
    const srcCls = p.source === "CRAN" ? "src-cran" : (p.source === "Bioconductor" ? "src-bioc" : "src-univ");
    const card = document.createElement("div");
    card.className = "pkg-card";
    const incompat = p.rCompat === false;
    const rverTitle = incompat
      ? `与当前本地 R ${state.localRVersion || ""} 不兼容（要求：${p.rVersion}）`
      : "适配 R 语言版本";
    card.innerHTML = `
      <div class="pkg-card-head">
        <span class="pkg-card-name" title="${esc(p.name)}">${esc(p.name)}</span>
        <span class="pkg-card-ver">${esc(p.version || "")}</span>
        <span class="pkg-badge ${srcCls}">${esc(p.source || "CRAN")}</span>
      </div>
      <div class="pkg-card-meta">
        <span class="pkg-badge cat">${esc(p.category || "其他")}</span>
        <span class="pkg-badge rver${incompat ? " incompat" : ""}" title="${esc(rverTitle)}">${esc(p.rVersion || "通用")}</span>
      </div>
      <div class="pkg-card-title" title="${esc(p.title || "")}">${esc(p.title || p.name)}</div>
      <div class="pkg-card-desc" title="${esc(p.description || "")}">${esc(p.description || "暂无简介")}</div>
      <div class="pkg-card-foot">
        <span class="pkg-card-author" title="${esc(p.author || p.license || "")}">${esc(p.author || p.license || "")}</span>
        <button type="button" class="btn ${installed ? "ghost" : "primary"} small pkg-install-btn" data-pkg="${esc(p.name)}" data-repo="${esc(p.repoUrl || "")}" ${state.pkgRunning ? "disabled" : ""}>${installed ? "已安装" : "安装"}</button>
      </div>`;
    grid.appendChild(card);
  }
  $$("#pkgStoreGrid .pkg-install-btn").forEach((b) => {
    b.onclick = () => runInstallPkg(b.dataset.pkg, b.dataset.repo);
  });
}

async function installLocalPkgFlow() {
  if (state.pkgRunning) return toast("当前已有 R 包任务正在执行，请稍候");
  let filePath = "";
  try {
    filePath = await call("ChooseLocalPkgFile");
  } catch (e) {
    return toast("选择文件失败：" + e);
  }
  if (!filePath) return;
  const fileName = String(filePath).split(/[\\/]/).pop();
  setPkgTermExpanded(true);
  pkgTermReset();
  pkgTermAppend(`$ 从本地安装：${fileName}\n`, "term-prompt");
  setPkgRunningUI(true, `正在从本地安装 ${fileName}…`);
  try {
    const r = await call("InstallLocalPackage", filePath);
    if (r.cancelled) {
      pkgTermAppend("\n[已取消] 本地安装已终止。\n", "term-stderr");
      setPkgRunningUI(false, `已取消本地安装 ${fileName}`);
      toast("已取消本地安装");
    } else if (r.ok) {
      setPkgRunningUI(false, `本地安装成功：${r.pkgName || fileName}（${r.durationMs || 0} ms）`);
      toast(`本地安装成功：${r.pkgName || fileName}`);
      await refreshInstalledPkgs(false);
    } else {
      pkgTermAppend("\n[失败] " + (r.error || "未知错误") + "\n", "term-stderr");
      setPkgRunningUI(false, `本地安装失败：${fileName}`);
      toast("本地安装失败，请查看终端日志");
    }
  } catch (e) {
    pkgTermAppend("\n[错误] " + String(e) + "\n", "term-stderr");
    setPkgRunningUI(false, `本地安装出错：${fileName}`);
    toast("本地安装出错：" + e);
  }
}

function bindPackagesEvents() {
  const openStore = $("#btnOpenPkgStore");
  if (openStore) openStore.onclick = () => showPkgSubView("store");
  const backBtn = $("#btnBackToInstalled");
  if (backBtn) backBtn.onclick = () => showPkgSubView("installed");
  const refreshBtn = $("#btnRefreshPkgs");
  if (refreshBtn) refreshBtn.onclick = () => refreshInstalledPkgs(true);
  const localBtn1 = $("#btnPkgInstallLocal");
  if (localBtn1) localBtn1.onclick = installLocalPkgFlow;
  const localBtn2 = $("#btnPkgStoreInstallLocal");
  if (localBtn2) localBtn2.onclick = installLocalPkgFlow;
  const filterInp = $("#pkgFilterInput");
  if (filterInp) filterInp.addEventListener("input", renderInstalledPkgs);
  const showBuiltin = $("#pkgShowBuiltin");
  if (showBuiltin) showBuiltin.addEventListener("change", renderInstalledPkgs);

  const searchBtn = $("#btnPkgStoreSearch");
  if (searchBtn) searchBtn.onclick = () => searchPkgStore(1);
  const queryInp = $("#pkgStoreQuery");
  if (queryInp) {
    queryInp.addEventListener("keydown", (e) => {
      if (e.key === "Enter") { clearTimeout(state.pkgSearchTimer); searchPkgStore(1); }
    });
    queryInp.addEventListener("input", () => {
      clearTimeout(state.pkgSearchTimer);
      state.pkgSearchTimer = setTimeout(() => searchPkgStore(1), 450);
    });
  }
  const directBtn = $("#btnPkgDirectInstall");
  if (directBtn) directBtn.onclick = async () => {
    const name = await promptModal("按包名直装", "", "例如 ggplot2、openxlsx、data.table");
    if (name && name.trim()) runInstallPkg(name.trim(), "");
  };
  const mirrorHint = $("#btnPkgMirrorHint");
  if (mirrorHint) mirrorHint.onclick = () => showPage("settings");

  const storeSrc = $("#pkgStoreSearchSrc");
  if (storeSrc) storeSrc.onchange = async () => {
    if (state.settings) state.settings.pkgSearchSource = storeSrc.value;
    const setSrc = $("#pkgSearchSource");
    if (setSrc) setSrc.value = storeSrc.value;
    try { await call("SaveSettings", collectSettings()); } catch (_) {}
    searchPkgStore(1);
  };

  // settings page mirror preset <-> url sync
  const mp = $("#cranMirrorPreset");
  const mu = $("#cranMirrorUrl");
  if (mp && mu) {
    mp.onchange = () => {
      if (mp.value !== "__custom__") mu.value = mp.value;
    };
    mu.addEventListener("input", () => syncMirrorPresetSelect(mu.value));
  }

  // collapsible terminal controls
  const toggleBtn = $("#btnPkgTermToggle");
  if (toggleBtn) toggleBtn.onclick = () => {
    const panel = $("#pkgTerminalPanel");
    setPkgTermExpanded(panel && panel.classList.contains("collapsed"));
  };
  const clearBtn = $("#btnPkgTermClear");
  if (clearBtn) clearBtn.onclick = pkgTermReset;
  const cancelBtn = $("#btnPkgCancel");
  if (cancelBtn) cancelBtn.onclick = async () => {
    cancelBtn.disabled = true;
    try { await call("CancelPkgTask"); } catch (_) {}
    setTimeout(() => { cancelBtn.disabled = false; }, 600);
  };
}

window.addEventListener("DOMContentLoaded", init);
