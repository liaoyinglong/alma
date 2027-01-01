import { STORE } from "./build.js";

const words = {
  en: {
    on: "Connected to Alma", off: "Not connected to Alma",
    inUse: "In use", standby: "Standby", online: "Online",
    onHint: "Alma works in its own “Alma” tab group by default. Your tabs stay as they are unless you authorize one.",
    offHint: "Check that Alma is running. This connects by itself.",
    aliasLabel: "Profile name", saveAlias: "Save",
    allow: "Allow Agent to use this profile",
    setDefault: "Set as default", isDefault: "Default profile",
    grantsTitle: "Authorized tabs", approve: "Allow", revoke: "Stop",
    get: "Get Alma", more: "Advanced", port: "Port (empty finds it by itself)", save: "Save and reconnect",
  },
  zh: {
    on: "已连接 Alma", off: "未连接 Alma",
    inUse: "使用中", standby: "待命", online: "在线",
    onHint: "Alma 默认只在自己的 “Alma” 标签页组里操作；只有你授权的标签页才会被后台访问。",
    offHint: "请确认 Alma 正在运行，扩展会自动连接。",
    aliasLabel: "Profile 名称", saveAlias: "保存",
    allow: "允许 Agent 使用此 Profile",
    setDefault: "设为默认", isDefault: "默认 Profile",
    grantsTitle: "已授权的原标签", approve: "允许", revoke: "停止",
    get: "下载 Alma", more: "高级", port: "端口（留空自动查找）", save: "保存并重连",
  },
  ja: {
    on: "Alma に接続済み", off: "Alma に未接続",
    inUse: "使用中", standby: "待機中", online: "オンライン",
    onHint: "Alma は既定で自分の「Alma」グループのみを使用します。",
    offHint: "Alma が起動しているか確認してください。自動で接続します。",
    aliasLabel: "プロファイル名", saveAlias: "保存",
    allow: "Agent にこのプロファイルの使用を許可",
    setDefault: "既定にする", isDefault: "既定のプロファイル",
    grantsTitle: "許可済みタブ", approve: "許可", revoke: "停止",
    get: "Alma を入手", more: "詳細", port: "ポート（空欄で自動検出）", save: "保存して再接続",
  },
  ru: {
    on: "Подключено к Alma", off: "Нет связи с Alma",
    inUse: "Используется", standby: "Ожидание", online: "В сети",
    onHint: "По умолчанию Alma работает только в своей группе вкладок «Alma».",
    offHint: "Проверьте, что Alma запущена. Подключение произойдёт само.",
    aliasLabel: "Имя профиля", saveAlias: "Сохранить",
    allow: "Разрешить Agent использовать профиль",
    setDefault: "По умолчанию", isDefault: "Профиль по умолчанию",
    grantsTitle: "Разрешённые вкладки", approve: "Разрешить", revoke: "Остановить",
    get: "Скачать Alma", more: "Дополнительно", port: "Порт (пусто — найти автоматически)", save: "Сохранить и подключиться",
  },
};
const say = words[navigator.language.slice(0, 2).toLowerCase()] || words.en;
const el = (id) => document.getElementById(id);

function stateLabel(connected, profile) {
  if (!connected) return say.off;
  if (profile && profile.state === "in_use") return `${say.on} · ${say.inUse}`;
  if (profile && profile.state === "standby") return `${say.on} · ${say.standby}`;
  return `${say.on} · ${say.online}`;
}

function renderGrants(grants) {
  const box = el("grantsBox");
  const list = el("grantsList");
  const active = (grants || []).filter((g) => g.status === "pending" || g.status === "approved");
  box.hidden = active.length === 0;
  list.textContent = "";
  for (const g of active) {
    const row = document.createElement("div");
    row.className = "grant";
    const title = document.createElement("div");
    title.className = "grant-title";
    title.textContent = `${g.title || g.url} (${(g.scope || []).join(", ")})`;
    const url = document.createElement("div");
    url.className = "grant-url";
    url.textContent = g.url || "";
    const actions = document.createElement("div");
    actions.className = "grant-actions";
    if (g.status === "pending") {
      const ok = document.createElement("button");
      ok.textContent = say.approve;
      ok.addEventListener("click", () => chrome.runtime.sendMessage({ type: "grant.approve", grantId: g.id }).catch(() => {}));
      actions.appendChild(ok);
    }
    const stop = document.createElement("button");
    stop.textContent = say.revoke;
    stop.addEventListener("click", () => chrome.runtime.sendMessage({ type: "grant.revoke", grantId: g.id }).catch(() => {}));
    actions.appendChild(stop);
    row.appendChild(title);
    row.appendChild(url);
    row.appendChild(actions);
    list.appendChild(row);
  }
}

async function show() {
  const { status, profile, grants } = await chrome.storage.session.get(["status", "profile", "grants"]);
  const on = !!(status && status.connected);
  el("dot").classList.toggle("on", on);
  el("state").textContent = stateLabel(on, profile);
  el("hint").textContent = on ? say.onHint : say.offHint;
  el("profileBox").hidden = !on || !profile;
  if (profile) {
    if (document.activeElement !== el("alias")) el("alias").value = profile.name || "";
    el("allowToggle").checked = profile.allowed !== false;
    el("setDefault").textContent = profile.isDefault ? say.isDefault : say.setDefault;
    el("setDefault").disabled = !!profile.isDefault;
  }
  renderGrants(grants);
  // whoever found it in the store may not have Alma yet
  el("get").hidden = !STORE || on;
}

el("aliasLabel").textContent = say.aliasLabel;
el("saveAlias").textContent = say.saveAlias;
el("allowLabel").textContent = say.allow;
el("grantsTitle").textContent = say.grantsTitle;
el("get").textContent = say.get;
el("more").textContent = say.more;
el("portLabel").textContent = say.port;
el("save").textContent = say.save;

el("saveAlias").addEventListener("click", async () => {
  const name = el("alias").value.trim();
  const res = await chrome.runtime.sendMessage({ type: "profile.rename", name }).catch((e) => ({ ok: false, error: String(e) }));
  el("aliasErr").hidden = !res || res.ok;
  el("aliasErr").textContent = (res && res.error) || "";
});

el("allowToggle").addEventListener("change", () => {
  chrome.runtime.sendMessage({ type: "profile.allow", allowed: el("allowToggle").checked }).catch(() => {});
});

el("setDefault").addEventListener("click", () => {
  chrome.runtime.sendMessage({ type: "profile.default" }).catch(() => {});
});

chrome.storage.local.get(["relayPort", "pinned"]).then(({ relayPort, pinned }) => { el("port").value = pinned ? relayPort : ""; });
el("save").addEventListener("click", async () => {
  const port = Number(el("port").value.trim());
  if (port > 0 && port < 65536) await chrome.storage.local.set({ relayPort: port, pinned: true });
  else await chrome.storage.local.remove("pinned");
  chrome.runtime.sendMessage({ type: "reconnect" }).catch(() => {});
});
chrome.storage.onChanged.addListener((c, area) => {
  if (area === "session" && (c.status || c.profile || c.grants)) show();
});
show();
