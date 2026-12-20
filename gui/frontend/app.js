/* AI-R GUI frontend — plain JS, no build step. Calls Go via window.go.main.App.* */

const G = () => window.go.main.App;

const state = {
  root: "",
  version: "0.1.0",
  settings: null,
  python: null,
  tasks: [],
  selectedTask: null,
  selectedFile: null,
  mcpRunning: false,
  mcpPoll: null,
  showToken: false,
  rawConfig: "",
  rawToken: "",
  theme: "system",
  accent: "#1B2340",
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
function applyTheme(theme, accent) {
  const root = document.documentElement;
  const sysDark = window.matchMedia && window.matchMedia("(prefers-color-scheme: dark)").matches;
  const eff = theme === "system" ? (sysDark ? "dark" : "light") : theme;
  root.setAttribute("data-theme", eff);
  if (accent) root.style.setProperty("--accent", accent);
  state.theme = theme;
  state.accent = accent || state.accent;
}
if (window.matchMedia) {
  window.matchMedia("(prefers-color-scheme: dark)").addEventListener("change", () => {
    if (state.theme === "system") applyTheme("system", state.accent);
  });
}

/* ---------------- navigation ---------------- */
function showPage(name) {
  $$(".nav-item").forEach((b) => b.classList.toggle("active", b.dataset.page === name));
  $$(".page").forEach((p) => p.classList.toggle("active", p.id === "page-" + name));
  const titles = { files: "任务文件", run: "运行 R", agent: "接入 Agent", settings: "设置", about: "关于与更新" };
  $("#pageTitle").textContent = titles[name] || name;
  if (name === "run") refreshScripts();
  if (name === "agent") refreshAgentPage();
}

/* ---------------- modal ---------------- */
function openModal({ title, body, actions }) {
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
function closeModal() { $("#modalMask").classList.add("hidden"); }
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

/* ---------------- state / init ---------------- */
async function init() {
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
  applyTheme(st.settings.theme || "system", st.settings.accent || "#1B2340");
  fillSettingsForm(st.settings);
  await refreshTasks();
  setupEvents();
  bindEvents();
  refreshRStatus().catch(() => {});
  refreshPythonStatus().catch(() => {});
  setupSplitters();
  bindWindowControls();
  bindCmdPalette();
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

function updateFooterSelection() {
  const f = currentFile();
  const label = $("#selFileName");
  const has = !!(f && state.selectedTask);
  if (label) {
    label.textContent = has ? `已选：${f.name.split("/").pop()}` : "未选中文件（先点一个文件）";
    label.title = has ? f.name : "";
    label.classList.toggle("has-selection", has);
  }
  for (const id of ["#btnFileOpen", "#btnFileRename", "#btnFileDelete"]) {
    const b = $(id);
    if (b) b.disabled = !has;
  }
}

function renderTaskDetail(t) {
  $("#taskTitle").textContent = "任务：" + t.name;
  $("#btnTaskNewFolder").disabled = false;
  $("#btnTaskImport").disabled = false;
  $("#btnTaskReveal").disabled = false;
  const body = $("#fileTableBody");
  body.innerHTML = "";
  for (const f of t.files) {
    const tr = document.createElement("tr");
    if (state.selectedFile === f.name) tr.classList.add("selected");
    tr.innerHTML = `
      <td><div class="file-name-cell"><span class="file-icon">${kindIcon(f.kind)}</span><span>${esc(f.name)}</span></div></td>
      <td><span class="kind-badge kind-${esc(f.kind)}">${esc(kindLabel(f.kind))}</span></td>
      <td>${fmtSize(f.size)}</td>
      <td class="file-time">${esc(f.modified || "")}</td>`;
    const rel = t.path + "/" + f.name;
    tr.onclick = () => {
      state.selectedFile = f.name;
      body.querySelectorAll("tr").forEach((x) => x.classList.remove("selected"));
      tr.classList.add("selected");
      updateFooterSelection();
      previewFile(rel, f);
    };
    body.appendChild(tr);
  }
  if (state.selectedFile) {
    const f = t.files.find((x) => x.name === state.selectedFile);
    if (f) previewFile(t.path + "/" + f.name, f);
  } else {
    $("#previewPane").innerHTML = `<div class="empty-hint">点击左侧文件以预览（图片 / 文本 / R 脚本 / CSV / Markdown）</div>`;
  }
  updateFooterSelection();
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
const SWATCHES = ["#1B2340", "#2B3760", "#3E5C76", "#1F8A5B", "#B77B06", "#C94040"];

function renderSwatches(active) {
  const sw = $("#swatches");
  if (!sw) return;
  const list = Array.from(new Set([...(SWATCHES), ...(active ? [active] : [])]));
  sw.innerHTML = list
    .map((c) => `<button class="swatch${c.toLowerCase() === String(active || "").toLowerCase() ? " active" : ""}" data-color="${c}" style="background:${c}" title="${c}" aria-label="强调色 ${c}"></button>`)
    .join("");
}

function fillSettingsForm(s) {
  $("#rscriptPath").value = s.rscriptPath || "";
  $("#pythonPath").value = s.pythonPath || "";
  $("#projectRoot").value = s.projectRoot || state.root || "";
  $("#updateOwner").value = s.updateOwner || "";
  $("#updateRepo").value = s.updateRepo || "";
  $("#accentColor").value = s.accent || "#1B2340";
  renderSwatches(s.accent || "#1B2340");
  $$("#themeSeg button").forEach((b) => b.classList.toggle("active", b.dataset.theme === (s.theme || "system")));
  $("#mcpPort").value = s.mcpPort || 8765;
  $("#mcpToken").value = s.mcpToken || "";
  setTransportUI(s.mcpTransport || "stdio");
}

function collectSettings() {
  const s = { ...state.settings };
  s.theme = state.theme;
  s.accent = $("#accentColor").value;
  s.rscriptPath = $("#rscriptPath").value.trim();
  s.pythonPath = $("#pythonPath").value.trim();
  s.updateOwner = $("#updateOwner").value.trim();
  s.updateRepo = $("#updateRepo").value.trim();
  s.mcpTransport = state.settings.mcpTransport || "stdio";
  s.mcpPort = parseInt($("#mcpPort").value || "8765", 10);
  s.mcpToken = $("#mcpToken").value.trim();
  return s;
}

/* ---------------- events ---------------- */
function bindEvents() {
  $$(".nav-item").forEach((b) => (b.onclick = () => showPage(b.dataset.page)));
  $("#btnTheme").onclick = async () => {
    const order = ["light", "dark", "system"];
    const next = order[(order.indexOf(state.theme) + 1) % order.length];
    applyTheme(next, state.accent);
    state.settings.theme = next;
    $$("#themeSeg button").forEach((b) => b.classList.toggle("active", b.dataset.theme === next));
    await call("SaveSettings", collectSettings());
    toast("主题：" + ({ light: "浅色", dark: "深色", system: "跟随系统" }[next]));
  };
  $("#btnChooseRoot").onclick = chooseRoot;
  $("#btnSettingsChooseRoot").onclick = chooseRoot;

  // files
  $("#btnRefreshTasks").onclick = () => refreshFiles(true);
  $("#btnRefreshFiles").onclick = () => refreshFiles(true);
  $("#btnPromptGen").onclick = openPromptModal;

  // footer actions work on the currently selected file
  const selRel = () => {
    const f = currentFile();
    if (!f) { toast("先点一个文件"); return null; }
    return { f, rel: currentTask().path + "/" + f.name };
  };
  $("#btnFileOpen").onclick = async () => {
    const cur = selRel();
    if (cur) { try { await call("OpenPath", cur.rel); } catch (e) { toast("打开失败：" + e); } }
  };
  $("#btnFileRename").onclick = async () => {
    const cur = selRel();
    if (!cur) return;
    const oldName = cur.f.name;
    const nn = await promptModal("重命名", oldName, "新名称");
    if (nn && nn.trim() && nn !== oldName) {
      try { await call("RenamePath", cur.rel, nn.trim()); toast("已重命名"); await refreshTasks(true); }
      catch (e) { toast("重命名失败：" + e); }
    }
  };
  $("#btnFileDelete").onclick = () => {
    const cur = selRel();
    if (!cur) return;
    const fullName = cur.f.name;
    openModal({
      title: "确认删除",
      body: `确定删除 <b>${esc(fullName)}</b> 吗？该操作不可撤销。`,
      actions: [
        { label: "取消" },
        { label: "删除", primary: true, onClick: async () => {
          try { await call("DeletePath", cur.rel); toast("已删除"); state.selectedFile = null; await refreshFiles(true); }
          catch (e) { toast("删除失败：" + e); }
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

  // prompt modal data files (multi-select)
  const pgDataEl = $("#pgDataFiles");
  if (pgDataEl) pgDataEl.addEventListener("change", () => { generatePrompt(); });

  // settings
  $$("#themeSeg button").forEach((b) => (b.onclick = async () => {
    applyTheme(b.dataset.theme, state.accent);
    state.settings.theme = b.dataset.theme;
    $$("#themeSeg button").forEach((x) => x.classList.toggle("active", x === b));
    await call("SaveSettings", collectSettings());
  }));
  $("#swatches").addEventListener("click", (e) => {
    const b = e.target.closest(".swatch");
    if (!b) return;
    const c = b.dataset.color;
    $("#accentColor").value = c;
    applyTheme(state.theme, c);
    state.accent = c;
    if (state.settings) state.settings.accent = c;
    renderSwatches(c);
    call("SaveSettings", collectSettings()).catch(() => {});
  });
  $("#btnSaveSettings").onclick = async () => {
    try {
      const saved = await call("SaveSettings", collectSettings());
      state.settings = saved; state.root = saved.projectRoot || state.root;
      applyTheme(saved.theme, saved.accent);
      $("#projectRoot").value = saved.projectRoot || state.root;
      $("#rootPath").textContent = state.root.split(/[\\/]/).filter(Boolean).pop();
      $("#rootPath").title = state.root;
      toast("设置已保存");
    } catch (e) { toast("保存失败：" + e); }
  };

  // about
  $("#btnCheckUpdate").onclick = async () => {
    const st = await call("CheckUpdate");
    $("#updateStatus").textContent = st.message;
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
    window.runtime.EventsOn("mcp:auto-attached", () => {
      refreshMCPStatus().catch(() => {});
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
  $("#modalTitle").textContent = "关闭 AI-R";
  $("#modalBody").innerHTML = `<div class="confirm-warn">关闭前请选择：最小化、仅关闭界面（不关闭 MCP 服务），或完全退出。</div>`;
  const ac = $("#modalActions");
  ac.innerHTML = "";
  const list = document.createElement("div");
  list.className = "choice-list";
  const mkBtn = (title, desc, cls, fn) => {
    const b = document.createElement("button");
    b.className = "choice-btn" + (cls ? " " + cls : "");
    b.innerHTML = `<span class="choice-title">${esc(title)}</span><span class="choice-desc">${esc(desc)}</span>`;
    b.onclick = async () => { closeModal(); try { await fn(); } catch (e) { toast(String(e)); } };
    return b;
  };
  list.appendChild(mkBtn("最小化到任务栏", "窗口最小化，MCP 服务继续运行。", "", () => call("MinimizeWindow")));
  list.appendChild(mkBtn("仅关闭界面（不关闭 MCP 服务）", "隐藏窗口，AI-R 在后台继续运行。", "", () => call("HideWindowToTray")));
  list.appendChild(mkBtn("完全退出", "停止 MCP 服务并退出 AI-R。", "danger-outline", () => call("ExitApp")));
  ac.appendChild(list);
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
    ["任务文件", "files"], ["运行 R", "run"], ["接入 Agent", "agent"],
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

window.addEventListener("DOMContentLoaded", init);
