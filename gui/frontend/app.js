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
  theme: "system",
  accent: "#2f6fed",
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
function kindIcon(k) {
  return { image: "🖼", text: "📄", r: "📜", spreadsheet: "📊", other: "📦" }[k] || "📄";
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
  $("#rootPath").textContent = st.root || "(未找到)";
  $("#versionPill").textContent = "v" + st.version;
  $("#aboutVersion").textContent = st.version;
  $("#aboutRoot").textContent = st.root;
  applyTheme(st.settings.theme || "system", st.settings.accent || "#2f6fed");
  fillSettingsForm(st.settings);
  await refreshTasks();
  setupEvents();
  bindEvents();
}

/* ---------------- tasks / files ---------------- */
async function refreshTasks() {
  state.tasks = await call("ListTasks");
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
  }
}

function selectTask(name) {
  state.selectedTask = name;
  state.selectedFile = null;
  $$(".task-card").forEach((c) => c.classList.toggle("active", c.querySelector(".task-name").textContent === name));
  const t = state.tasks.find((x) => x.name === name);
  if (t) renderTaskDetail(t);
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
      <td>${esc(f.kind)}</td>
      <td>${fmtSize(f.size)}</td>
      <td>${esc(f.modified || "")}</td>
      <td><div class="file-actions">
        <button class="btn small ghost" data-act="run" title="运行">▶</button>
        <button class="btn small ghost" data-act="open" title="用默认程序打开">打开</button>
        <button class="btn small ghost" data-act="rename" title="重命名">改名</button>
        <button class="btn small ghost danger" data-act="delete" title="删除">删除</button>
      </div></td>`;
    const rel = t.path + "/" + f.name;
    const act = async (a) => {
      state.selectedFile = f.name;
      body.querySelectorAll("tr").forEach((x) => x.classList.remove("selected"));
      tr.classList.add("selected");
      if (a === "open") await call("OpenPath", rel);
      if (a === "run") {
        await runScript(rel);
        showPage("run");
      }
      if (a === "rename") {
        const nn = await promptModal("重命名", f.name, "新名称");
        if (nn && nn.trim() && nn !== f.name) {
          try { await call("RenamePath", rel, nn.trim()); toast("已重命名"); await refreshTasks(); }
          catch (e) { toast("重命名失败：" + e); }
        }
      }
      if (a === "delete") {
        openModal({
          title: "确认删除",
          body: `确定删除 <b>${esc(f.name)}</b> 吗？该操作不可撤销。`,
          actions: [
            { label: "取消" },
            { label: "删除", primary: true, onClick: async () => {
              try { await call("DeletePath", rel); toast("已删除"); await refreshTasks(); }
              catch (e) { toast("删除失败：" + e); }
            } },
          ],
        });
      }
    };
    tr.querySelector(".file-name-cell").onclick = () => previewFile(rel, f);
    tr.querySelectorAll("[data-act]").forEach((b) => (b.onclick = (ev) => { ev.stopPropagation(); act(b.dataset.act); }));
    body.appendChild(tr);
  }
  if (state.selectedFile) {
    const f = t.files.find((x) => x.name === state.selectedFile);
    if (f) previewFile(t.path + "/" + f.name, f);
  } else {
    $("#previewPane").innerHTML = `<div class="empty-hint">点击文件以预览（图片 / 文本 / R 脚本 / CSV / Markdown）</div>`;
  }
}

async function previewFile(rel, f) {
  const pane = $("#previewPane");
  if (f.kind === "image") {
    try {
      const img = await call("ReadImage", rel);
      pane.innerHTML = `<div class="preview-title">${esc(rel)}</div><img src="${img.data}" alt="${esc(f.name)}" />`;
    } catch (e) {
      pane.innerHTML = `<div class="empty-hint">无法预览图片：${esc(e)}</div>`;
    }
  } else if (f.kind === "text" || f.kind === "r") {
    try {
      const txt = await call("ReadText", rel);
      pane.innerHTML = `<div class="preview-title">${esc(rel)}${txt.truncated ? "（已截断）" : ""}</div><pre>${esc(txt.content)}</pre>`;
    } catch (e) {
      pane.innerHTML = `<div class="empty-hint">无法读取文本：${esc(e)}</div>`;
    }
  } else {
    pane.innerHTML = `<div class="empty-hint">该类型（${esc(f.kind)}）不支持内嵌预览，可点击“打开”用默认程序查看。</div>`;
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
    o.value = s; o.textContent = s;
    sel.appendChild(o);
  }
  if (prev) sel.value = prev;
  $("#runScriptPath").textContent = sel.value || "";
}

async function runScript(scriptRel) {
  if (!scriptRel) return;
  const timeout = parseInt($("#runTimeout").value || "300", 10);
  const btn = $("#runBtn");
  btn.disabled = true; btn.textContent = "运行中…";
  try {
    const r = await call("RunScript", scriptRel, timeout);
    renderRunResult(r);
  } catch (e) {
    renderRunResult({ ok: false, error: String(e), exitCode: -1, stdout: "", stderr: "", timedOut: false, durationMs: 0 });
  } finally {
    btn.disabled = false; btn.textContent = "▶ 运行";
  }
}

function renderRunResult(r) {
  $("#runResult").classList.remove("hidden");
  const badges = [];
  badges.push(`<span class="badge ${r.ok ? "ok" : "err"}">${r.ok ? "成功" : (r.timedOut ? "超时" : "失败")}</span>`);
  badges.push(`退出码 ${r.exitCode ?? "-"}`);
  badges.push(`耗时 ${r.durationMs ?? 0} ms`);
  if (r.scriptPath) badges.push(`脚本 ${esc(r.scriptPath)}`);
  $("#runSummary").innerHTML = badges.join("<span class='muted'>·</span>");
  $("#runStdout").textContent = r.stdout || "(空)";
  $("#runStderr").textContent = (r.stderr || "") + (r.error ? "\n[错误] " + r.error : "");
}

/* ---------------- agent page ---------------- */
async function refreshAgentPage() {
  const cfg = await call("GenerateClientConfig");
  $("#clientConfig").textContent = cfg;
  const prompt = await call("GetAgentPrompt");
  $("#agentPrompt").textContent = prompt;
  const st = await call("GetSettings");
  $("#mcpPort").value = st.mcpPort || 8765;
  $("#mcpToken").value = st.mcpToken || "";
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
  $("#pythonStatusText").innerHTML = ready
    ? `✅ 环境就绪：${esc(p.venvPython || p.systemPython)}`
    : `⚠ ${esc(p.message || "Python 环境未就绪")}<br/><span class="muted">未创建 .venv 不影响文件浏览、运行 R、设置等功能。</span>`;
  $("#btnSetupVenv").disabled = !p.systemOk;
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
function fillSettingsForm(s) {
  $("#rscriptPath").value = s.rscriptPath || "";
  $("#pythonPath").value = s.pythonPath || "";
  $("#projectRoot").value = s.projectRoot || state.root || "";
  $("#updateOwner").value = s.updateOwner || "";
  $("#updateRepo").value = s.updateRepo || "";
  $("#accentColor").value = s.accent || "#2f6fed";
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
  $("#btnRefreshTasks").onclick = refreshTasks;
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
    try { const r = await call("ImportFile", parent); if (r) { toast("已导入：" + r); await refreshTasks(); } }
    catch (e) { toast("导入失败：" + e); }
  };
  $("#btnTaskReveal").onclick = async () => {
    try { await call("RevealPath", "working_place/" + state.selectedTask); } catch (e) { toast("打开失败：" + e); }
  };

  // run
  $("#runRefreshScripts").onclick = refreshScripts;
  $("#runScriptSelect").onchange = () => ($("#runScriptPath").textContent = $("#runScriptSelect").value);
  $("#runBtn").onclick = () => runScript($("#runScriptSelect").value);

  // agent
  $$("#transportSeg button").forEach((b) => (b.onclick = async () => {
    setTransportUI(b.dataset.transport);
    await call("SaveSettings", collectSettings());
    await refreshAgentPage();
  }));
  $("#btnGenToken").onclick = async () => { $("#mcpToken").value = await call("GenerateToken"); await refreshAgentPage(); };
  $("#btnStartMCP").onclick = async () => {
    await call("SaveSettings", collectSettings());
    ensurePythonThen(async () => {
      try { await call("StartMCP"); await refreshMCPStatus(); toast("MCP 服务已启动"); }
      catch (e) { toast("启动失败：" + e); await refreshMCPStatus(); }
    });
  };
  $("#btnStopMCP").onclick = async () => { await call("StopMCP"); await refreshMCPStatus(); toast("已停止"); };
  $("#btnCopyConfig").onclick = async () => {
    const ok = await call("CopyText", $("#clientConfig").textContent);
    toast(ok ? "配置已复制到剪贴板" : "复制失败");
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

  // settings
  $$("#themeSeg button").forEach((b) => (b.onclick = async () => {
    applyTheme(b.dataset.theme, state.accent);
    state.settings.theme = b.dataset.theme;
    $$("#themeSeg button").forEach((x) => x.classList.toggle("active", x === b));
    await call("SaveSettings", collectSettings());
  }));
  $("#accentColor").oninput = () => applyTheme(state.theme, $("#accentColor").value);
  const swatches = ["#2f6fed", "#7c5cff", "#0ea5a4", "#e0653a", "#c23a66", "#4b5563"];
  const sw = $("#swatches");
  sw.innerHTML = swatches.map((c) => `<button class="swatch" data-color="${c}" style="background:${c};width:18px;height:18px;border-radius:50%;border:none;cursor:pointer;margin-right:4px"></button>`).join("");
  sw.querySelectorAll(".swatch").forEach((b) => (b.onclick = () => { $("#accentColor").value = b.dataset.color; applyTheme(state.theme, b.dataset.color); }));
  $("#btnSaveSettings").onclick = async () => {
    try {
      const saved = await call("SaveSettings", collectSettings());
      state.settings = saved; state.root = saved.projectRoot || state.root;
      applyTheme(saved.theme, saved.accent);
      $("#projectRoot").value = saved.projectRoot || state.root;
      $("#rootPath").textContent = state.root;
      toast("设置已保存");
    } catch (e) { toast("保存失败：" + e); }
  };

  // about
  $("#btnCheckUpdate").onclick = async () => {
    const st = await call("CheckUpdate");
    $("#updateStatus").textContent = st.message;
  };

  // python log event from Go
  if (window.runtime && window.runtime.EventsOn) {
    window.runtime.EventsOn("python:log", (line) => {
      const logs = $("#pythonLogs");
      logs.classList.remove("hidden");
      logs.textContent += line + "\n";
      logs.scrollTop = logs.scrollHeight;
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
}

window.addEventListener("DOMContentLoaded", init);
