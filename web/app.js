const PAGES = ["overview", "versions", "nodes"];
const PAGE_TITLES = { overview: "概览", versions: "版本管理", nodes: "节点管理" };
let currentPage = "overview";

function showPage(page) {
  if (!PAGES.includes(page)) {
    page = "overview";
  }
  currentPage = page;
  document.querySelectorAll(".sidebar a").forEach((a) => {
    a.classList.toggle("active", a.dataset.page === page);
  });
  document.querySelectorAll(".page").forEach((section) => {
    section.classList.toggle("active", section.id === `page-${page}`);
  });
  document.title = `kcptun-panel - ${PAGE_TITLES[page]}`;
}

function route() {
  const page = location.hash.replace(/^#\/?/, "");
  showPage(page);
}

window.addEventListener("hashchange", route);
route();

async function apiJSON(url, options) {
  const res = await fetch(url, options);
  const data = await res.json().catch(() => ({}));
  if (!res.ok) {
    throw new Error(data.error || `请求失败 (${res.status})`);
  }
  return data;
}

const overviewVersion = document.getElementById("overview-version");
const overviewStats = document.getElementById("overview-stats");
const overviewNodeList = document.getElementById("overview-node-list");

function renderOverviewStats(s) {
  overviewVersion.textContent = `服务版本 ${s.service_version}`;
  const cards = [
    { label: "版本数量", value: s.version_count },
    { label: "节点总数", value: s.node_count },
    { label: "自动启动", value: s.enabled_count },
    { label: "运行中", value: s.running_count, tone: s.running_count > 0 ? "ok" : "" },
    { label: "已停止", value: s.stopped_count },
    { label: "重启中", value: s.restarting_count, tone: s.restarting_count > 0 ? "warn" : "" },
    { label: "异常", value: s.error_count, tone: s.error_count > 0 ? "danger" : "" },
  ];
  overviewStats.replaceChildren();
  for (const card of cards) {
    const box = document.createElement("div");
    box.className = "stat-card";
    const label = document.createElement("div");
    label.className = "stat-label";
    label.textContent = card.label;
    const value = document.createElement("div");
    value.className = card.tone ? `stat-value ${card.tone}` : "stat-value";
    value.textContent = String(card.value);
    box.append(label, value);
    overviewStats.append(box);
  }
}

function renderOverviewNodes(nodes) {
  overviewNodeList.replaceChildren();
  if (!nodes.length) {
    const tr = document.createElement("tr");
    const td = document.createElement("td");
    td.colSpan = 7;
    td.className = "empty";
    td.textContent = "暂无节点";
    tr.append(td);
    overviewNodeList.append(tr);
    return;
  }
  for (const n of nodes) {
    const tr = document.createElement("tr");
    for (const text of [n.name, n.remark || "—", versionDisplay(n), `:${n.local_port}`, formatRemote(n), n.enable ? "是" : "否"]) {
      const td = document.createElement("td");
      td.textContent = text;
      tr.append(td);
    }
    const statusTd = document.createElement("td");
    statusTd.append(createStatusBadge(n));
    tr.append(statusTd);
    overviewNodeList.append(tr);
  }
}

async function loadOverview() {
  try {
    const [overview, nodes] = await Promise.all([
      apiJSON("/api/overview"),
      apiJSON("/api/nodes"),
    ]);
    renderOverviewStats(overview);
    renderOverviewNodes(nodes);
  } catch (err) {
    overviewStats.replaceChildren();
    const box = document.createElement("div");
    box.className = "stat-card";
    box.textContent = `加载失败：${err.message}`;
    overviewStats.append(box);
  }
}

const versionPath = document.getElementById("version-path");
const versionName = document.getElementById("version-name");
const versionRemark = document.getElementById("version-remark");
const versionMessage = document.getElementById("version-message");
const versionFormMessage = document.getElementById("version-form-message");
const versionList = document.getElementById("version-list");
const versionModal = document.getElementById("version-modal");
let editingVersionId = null;

function setVersionMessage(text, ok) {
  versionMessage.textContent = text;
  versionMessage.className = ok ? "message ok" : "message error";
}

function setVersionFormMessage(text, ok) {
  versionFormMessage.textContent = text;
  versionFormMessage.className = ok ? "message ok" : "message error";
}

function openVersionModal(version) {
  editingVersionId = version ? version.id : null;
  document.getElementById("version-form").reset();
  setVersionFormMessage("", true);

  const title = document.getElementById("version-modal-title");
  const submit = document.getElementById("version-submit");
  if (version) {
    title.textContent = "编辑版本";
    submit.textContent = "保存";
    versionPath.value = version.path;
    versionName.value = version.name || "";
    versionRemark.value = version.remark || "";
  } else {
    title.textContent = "添加版本";
    submit.textContent = "添加";
  }

  versionModal.classList.remove("hidden");
  versionPath.focus();
}

function closeVersionModal() {
  versionModal.classList.add("hidden");
  editingVersionId = null;
}

function renderVersions(versions) {
  versionList.replaceChildren();
  if (!versions.length) {
    const tr = document.createElement("tr");
    const td = document.createElement("td");
    td.colSpan = 6;
    td.className = "empty";
    td.textContent = "暂无版本";
    tr.append(td);
    versionList.append(tr);
    return;
  }
  for (const v of versions) {
    const tr = document.createElement("tr");
    for (const text of [v.name || "—", v.remark || "—", v.version, v.path, new Date(v.added_at).toLocaleString()]) {
      const td = document.createElement("td");
      td.textContent = text;
      tr.append(td);
    }
    const actionsTd = document.createElement("td");
    const actions = document.createElement("div");
    actions.className = "actions";
    const edit = document.createElement("button");
    edit.type = "button";
    edit.textContent = "编辑";
    edit.addEventListener("click", () => openVersionModal(v));
    actions.append(edit);
    actionsTd.append(actions);
    tr.append(actionsTd);
    versionList.append(tr);
  }
}

async function loadVersions() {
  try {
    const versions = await apiJSON("/api/versions");
    renderVersions(versions);
    updateNodeVersionOptions(versions);
  } catch (err) {
    setVersionMessage(`加载版本失败：${err.message}`, false);
  }
}

document.getElementById("version-test").addEventListener("click", async () => {
  setVersionFormMessage("测试中...", true);
  try {
    const data = await apiJSON("/api/versions/test", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ path: versionPath.value }),
    });
    if (data.ok) {
      if (!versionName.value.trim()) {
        versionName.value = data.version;
      }
      setVersionFormMessage(`测试通过：${data.version}`, true);
    } else {
      setVersionFormMessage(`测试失败：${data.error}`, false);
    }
  } catch (err) {
    setVersionFormMessage(`测试失败：${err.message}`, false);
  }
});

document.getElementById("version-form").addEventListener("submit", async (event) => {
  event.preventDefault();
  const isEdit = editingVersionId !== null;
  setVersionFormMessage(isEdit ? "保存中..." : "添加中...", true);
  try {
    const data = await apiJSON(
      isEdit ? `/api/versions/${editingVersionId}` : "/api/versions",
      {
        method: isEdit ? "PUT" : "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          path: versionPath.value,
          name: versionName.value.trim(),
          remark: versionRemark.value.trim(),
        }),
      }
    );
    closeVersionModal();
    setVersionMessage(`${isEdit ? "已保存" : "已添加"}：${versionName.value.trim() || data.version}`, true);
    await loadVersions();
  } catch (err) {
    setVersionFormMessage(`${isEdit ? "保存" : "添加"}失败：${err.message}`, false);
  }
});

document.getElementById("version-add-btn").addEventListener("click", () => openVersionModal());
document.getElementById("version-cancel").addEventListener("click", closeVersionModal);
document.getElementById("version-modal-close").addEventListener("click", closeVersionModal);
versionModal.addEventListener("mousedown", (event) => {
  if (event.target === versionModal) {
    closeVersionModal();
  }
});

const nodeForm = document.getElementById("node-form");
const nodeMessage = document.getElementById("node-message");
const nodeFormMessage = document.getElementById("node-form-message");
const nodeList = document.getElementById("node-list");
const nodeVersionSelect = document.getElementById("node-version");
const nodeModal = document.getElementById("node-modal");
let editingId = null;
let editingName = "";

const STATUS_TEXT = {
  running: "运行中",
  stopped: "已停止",
  restarting: "重启中",
  error: "异常",
};

function createStatusBadge(n) {
  const wrap = document.createElement("div");
  const badge = document.createElement("span");
  badge.className = `status ${n.status}`;
  badge.textContent = STATUS_TEXT[n.status] || n.status;
  wrap.append(badge);
  if (n.last_error) {
    const err = document.createElement("div");
    err.className = "node-error";
    err.textContent = n.last_error;
    err.title = n.last_error;
    wrap.append(err);
  }
  return wrap;
}

function updateNodeVersionOptions(versions) {
  const previous = nodeVersionSelect.value;
  nodeVersionSelect.replaceChildren();
  if (!versions.length) {
    const option = document.createElement("option");
    option.value = "";
    option.textContent = "请先在版本管理中添加版本";
    nodeVersionSelect.append(option);
    return;
  }
  for (const v of versions) {
    const option = document.createElement("option");
    option.value = v.id;
    option.textContent = `${v.name || v.version} — ${v.path}`;
    nodeVersionSelect.append(option);
  }
  if (versions.some((v) => v.id === previous)) {
    nodeVersionSelect.value = previous;
  }
}

function setNodeMessage(text, ok) {
  nodeMessage.textContent = text;
  nodeMessage.className = ok ? "message ok" : "message error";
}

function setNodeFormMessage(text, ok) {
  nodeFormMessage.textContent = text;
  nodeFormMessage.className = ok ? "message ok" : "message error";
}

function openNodeModal(node) {
  editingId = node ? node.id : null;
  editingName = node ? node.name : "";
  nodeForm.reset();
  setNodeFormMessage("", true);

  const title = document.getElementById("node-modal-title");
  const submit = document.getElementById("node-submit");
  const remove = document.getElementById("node-delete");

  if (node) {
    title.textContent = "编辑节点";
    submit.textContent = "保存";
    remove.classList.remove("hidden");
    document.getElementById("node-name").value = node.name;
    document.getElementById("node-remark").value = node.remark || "";
    nodeVersionSelect.value = node.version_id;
    document.getElementById("node-local-port").value = node.local_port;
    document.getElementById("node-remote-host").value = node.remote_host;
    document.getElementById("node-remote-port").value = node.remote_port;
    document.getElementById("node-key").value = node.key;
    document.getElementById("node-mode").value = node.mode;
    document.getElementById("node-enable").checked = !!node.enable;
  } else {
    title.textContent = "添加节点";
    submit.textContent = "添加";
    remove.classList.add("hidden");
  }

  nodeModal.classList.remove("hidden");
  document.getElementById("node-name").focus();
}

function closeNodeModal() {
  nodeModal.classList.add("hidden");
  editingId = null;
  editingName = "";
}

function formatRemote(n) {
  const host = n.remote_host.includes(":") ? `[${n.remote_host}]` : n.remote_host;
  return `${host}:${n.remote_port}`;
}

function versionDisplay(n) {
  return n.version_name || n.version || "—";
}

function renderNodes(nodes) {
  nodeList.replaceChildren();
  if (!nodes.length) {
    const tr = document.createElement("tr");
    const td = document.createElement("td");
    td.colSpan = 9;
    td.className = "empty";
    td.textContent = "暂无节点";
    tr.append(td);
    nodeList.append(tr);
    return;
  }
  for (const n of nodes) {
    const tr = document.createElement("tr");
    const cells = [
      n.name,
      n.remark || "—",
      versionDisplay(n),
      `:${n.local_port}`,
      formatRemote(n),
      n.mode,
      n.enable ? "是" : "否",
    ];
    for (const text of cells) {
      const td = document.createElement("td");
      td.textContent = text;
      tr.append(td);
    }

    const statusTd = document.createElement("td");
    statusTd.append(createStatusBadge(n));
    tr.append(statusTd);

    const actionsTd = document.createElement("td");
    const actions = document.createElement("div");
    actions.className = "actions";

    const edit = document.createElement("button");
    edit.type = "button";
    edit.textContent = "编辑";
    edit.addEventListener("click", () => openNodeModal(n));

    const running = n.status === "running" || n.status === "restarting";
    const toggle = document.createElement("button");
    toggle.type = "button";
    toggle.textContent = running ? "停止" : "启动";
    toggle.addEventListener("click", async () => {
      toggle.disabled = true;
      const action = running ? "stop" : "start";
      try {
        await apiJSON(`/api/nodes/${n.id}/${action}`, { method: "POST" });
        setNodeMessage(`${n.name} 已${running ? "停止" : "启动"}`, true);
        await loadNodes();
      } catch (err) {
        setNodeMessage(`${running ? "停止" : "启动"}失败：${err.message}`, false);
        toggle.disabled = false;
      }
    });

    const serverCmd = document.createElement("button");
    serverCmd.type = "button";
    serverCmd.textContent = "服务端参数";
    serverCmd.addEventListener("click", () => openServerModal(n));

    actions.append(edit, toggle, serverCmd);
    actionsTd.append(actions);
    tr.append(actionsTd);
    nodeList.append(tr);
  }
}

async function loadNodes() {
  try {
    renderNodes(await apiJSON("/api/nodes"));
  } catch (err) {
    setNodeMessage(`加载节点失败：${err.message}`, false);
  }
}

nodeForm.addEventListener("submit", async (event) => {
  event.preventDefault();
  const payload = {
    name: document.getElementById("node-name").value.trim(),
    remark: document.getElementById("node-remark").value.trim(),
    version_id: nodeVersionSelect.value,
    local_port: document.getElementById("node-local-port").value.trim(),
    remote_host: document.getElementById("node-remote-host").value.trim(),
    remote_port: document.getElementById("node-remote-port").value.trim(),
    key: document.getElementById("node-key").value.trim(),
    mode: document.getElementById("node-mode").value,
    enable: document.getElementById("node-enable").checked,
  };
  if (!payload.version_id) {
    setNodeFormMessage("请先在版本管理中添加版本", false);
    return;
  }
  const isEdit = editingId !== null;
  setNodeFormMessage(isEdit ? "保存中..." : "添加中...", true);
  try {
    const node = await apiJSON(
      isEdit ? `/api/nodes/${editingId}` : "/api/nodes",
      {
        method: isEdit ? "PUT" : "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(payload),
      }
    );
    closeNodeModal();
    if (node.status === "error") {
      setNodeMessage(`${isEdit ? "已保存节点" : "已添加节点"}：${node.name}，启动失败：${node.last_error || "未知错误"}`, false);
    } else if (!isEdit && payload.enable) {
      setNodeMessage(`已添加并启动节点：${node.name}`, true);
    } else {
      setNodeMessage(`${isEdit ? "已保存节点" : "已添加节点"}：${node.name}`, true);
    }
    await loadNodes();
  } catch (err) {
    setNodeFormMessage(`${isEdit ? "保存" : "添加"}失败：${err.message}`, false);
  }
});

function randomInt(max) {
  const limit = Math.floor(0x100000000 / max) * max;
  const buf = new Uint32Array(1);
  let value;
  do {
    crypto.getRandomValues(buf);
    value = buf[0];
  } while (value >= limit);
  return value % max;
}

function randomKey(length = 16) {
  const upper = "ABCDEFGHJKLMNPQRSTUVWXYZ";
  const lower = "abcdefghijkmnpqrstuvwxyz";
  const digits = "23456789";
  const all = upper + lower + digits;
  const pick = (chars) => chars[randomInt(chars.length)];
  const chars = [pick(upper), pick(lower), pick(digits)];
  while (chars.length < length) {
    chars.push(pick(all));
  }
  for (let i = chars.length - 1; i > 0; i--) {
    const j = randomInt(i + 1);
    [chars[i], chars[j]] = [chars[j], chars[i]];
  }
  return chars.join("");
}

document.getElementById("node-key-random").addEventListener("click", () => {
  document.getElementById("node-key").value = randomKey(16);
});
document.getElementById("node-add-btn").addEventListener("click", () => openNodeModal());
document.getElementById("node-cancel").addEventListener("click", closeNodeModal);
document.getElementById("node-modal-close").addEventListener("click", closeNodeModal);
nodeModal.addEventListener("mousedown", (event) => {
  if (event.target === nodeModal) {
    closeNodeModal();
  }
});

const nodeDeleteBtn = document.getElementById("node-delete");
nodeDeleteBtn.addEventListener("click", async () => {
  if (editingId === null) return;
  const id = editingId;
  const name = editingName;
  if (!confirm(`确定删除节点 ${name}？`)) return;
  nodeDeleteBtn.disabled = true;
  try {
    await apiJSON(`/api/nodes/${id}`, { method: "DELETE" });
    closeNodeModal();
    setNodeMessage(`已删除节点 ${name}`, true);
    await loadNodes();
  } catch (err) {
    setNodeFormMessage(`删除失败：${err.message}`, false);
  } finally {
    nodeDeleteBtn.disabled = false;
  }
});

const serverModal = document.getElementById("server-modal");
const serverTarget = document.getElementById("server-target");
const serverCommand = document.getElementById("server-command");
const serverMessage = document.getElementById("server-message");
let serverNode = null;

function buildServerCommand(n, target) {
  return `-l 0.0.0.0:${n.remote_port} -t ${target} -key ${n.key} -mode ${n.mode}`;
}

function updateServerCommand() {
  if (!serverNode) return;
  const target = serverTarget.value.trim() || `127.0.0.1:${serverNode.local_port}`;
  serverCommand.value = buildServerCommand(serverNode, target);
}

function openServerModal(n) {
  serverNode = n;
  serverTarget.value = `127.0.0.1:${n.local_port}`;
  serverMessage.textContent = "";
  serverMessage.className = "message";
  updateServerCommand();
  serverModal.classList.remove("hidden");
}

function closeServerModal() {
  serverModal.classList.add("hidden");
  serverNode = null;
}

serverTarget.addEventListener("input", updateServerCommand);
document.getElementById("server-copy").addEventListener("click", async () => {
  try {
    await navigator.clipboard.writeText(serverCommand.value);
  } catch {
    serverCommand.select();
    document.execCommand("copy");
  }
  serverMessage.textContent = "已复制";
  serverMessage.className = "message ok";
});
document.getElementById("server-modal-close").addEventListener("click", closeServerModal);
document.getElementById("server-close").addEventListener("click", closeServerModal);
serverModal.addEventListener("mousedown", (event) => {
  if (event.target === serverModal) {
    closeServerModal();
  }
});

document.addEventListener("keydown", (event) => {
  if (event.key !== "Escape") return;
  if (!serverModal.classList.contains("hidden")) {
    closeServerModal();
  } else if (!nodeModal.classList.contains("hidden")) {
    closeNodeModal();
  } else if (!versionModal.classList.contains("hidden")) {
    closeVersionModal();
  }
});

setInterval(() => {
  if (currentPage === "nodes") {
    loadNodes();
  } else if (currentPage === "overview") {
    loadOverview();
  }
}, 3000);

loadVersions();
loadNodes();
loadOverview();
