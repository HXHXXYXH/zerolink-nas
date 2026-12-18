(function () {
  "use strict";

  const { t, applyDOM, toggleLang, getLang } = window.ZeroLinkI18n;

  const state = {
    view: "dashboard",
    setupRequired: false,
    authenticated: false,
    username: "",
    config: null,
    dashboard: null,
    // Hard Link Studio state
    hlCurrentPath: "",
    hlParentPath: "",
    hlSeparator: "/",
    hlCurrentDevID: 0,
    hlEntries: [],
    hlSelected: new Set(),
    hlTargetDir: "",
    hlSameDevice: true,
    hlLastResult: null,
    // Inode Inspector state
    inodeResult: null,
    // Mount Manager state
    mountsData: null,
    hooksData: null,
    // Security & Audit state
    abeData: null,
    auditEvents: [],
  };

  // ==================== UTILITIES ====================
  const $ = (id) => document.getElementById(id);

  function esc(str) {
    return String(str ?? "")
      .replaceAll("&", "&amp;")
      .replaceAll("<", "&lt;")
      .replaceAll(">", "&gt;")
      .replaceAll('"', "&quot;")
      .replaceAll("'", "&#39;");
  }

  function fmtBytes(bytes) {
    const n = Number(bytes || 0);
    if (n === 0) return "0 B";
    const units = ["B", "KB", "MB", "GB", "TB", "PB"];
    const i = Math.min(Math.floor(Math.log(n) / Math.log(1024)), units.length - 1);
    const val = n / Math.pow(1024, i);
    return `${val >= 100 || i === 0 ? val.toFixed(0) : val.toFixed(1)} ${units[i]}`;
  }

  function fmtTime(iso) {
    if (!iso) return "--";
    try {
      const d = new Date(iso);
      return d.toLocaleString(undefined, {
        month: "2-digit",
        day: "2-digit",
        hour: "2-digit",
        minute: "2-digit",
        second: "2-digit",
      });
    } catch {
      return iso;
    }
  }

  function toast(msg, kind = "ok") {
    const container = $("toast-container");
    const el = document.createElement("div");
    el.className = `toast toast-${kind}`;
    el.textContent = msg;
    container.appendChild(el);
    setTimeout(() => {
      el.style.opacity = "0";
      el.style.transition = "opacity 0.25s";
      setTimeout(() => el.remove(), 260);
    }, 3600);
  }

  async function copyText(text) {
    try {
      if (navigator.clipboard && window.isSecureContext) {
        await navigator.clipboard.writeText(text);
      } else {
        const ta = document.createElement("textarea");
        ta.value = text;
        ta.style.position = "fixed";
        ta.style.opacity = "0";
        document.body.appendChild(ta);
        ta.select();
        document.execCommand("copy");
        ta.remove();
      }
      toast(t("common.copied"), "ok");
    } catch (err) {
      toast(String(err), "error");
    }
  }

  async function api(method, path, body) {
    const opts = {
      method,
      credentials: "same-origin",
      headers: {},
    };
    if (body !== undefined) {
      opts.headers["Content-Type"] = "application/json";
      opts.body = JSON.stringify(body);
    }
    const resp = await fetch(path, opts);
    let data = null;
    try {
      data = await resp.json();
    } catch {
      data = null;
    }
    if (!resp.ok) {
      if (resp.status === 401 && !path.startsWith("/api/auth/")) {
        showAuthScreen(false);
      }
      const errMsg = data?.error?.message || `HTTP ${resp.status}`;
      const err = new Error(errMsg);
      err.status = resp.status;
      err.code = data?.error?.code || "";
      err.retryAfter = resp.headers.get("Retry-After");
      throw err;
    }
    return data;
  }

  // ==================== THEME & LANGUAGE ====================
  function initTheme() {
    const saved = localStorage.getItem("zerolink_theme");
    const prefersLight = window.matchMedia && window.matchMedia("(prefers-color-scheme: light)").matches;
    const theme = saved || (prefersLight ? "light" : "dark");
    document.documentElement.setAttribute("data-theme", theme);
  }

  function toggleTheme() {
    const cur = document.documentElement.getAttribute("data-theme") || "dark";
    const next = cur === "dark" ? "light" : "dark";
    document.documentElement.setAttribute("data-theme", next);
    localStorage.setItem("zerolink_theme", next);
  }

  function handleLangSwitch() {
    toggleLang();
    updatePageHeader();
    rerenderCurrentView();
  }

  // ==================== MODAL HELPER ====================
  function openModal({ title, bodyHTML, footerButtons = [], onOpen }) {
    $("modal-title").textContent = title;
    $("modal-body").innerHTML = bodyHTML;
    const footer = $("modal-footer");
    footer.innerHTML = "";
    for (const btnCfg of footerButtons) {
      const b = document.createElement("button");
      b.type = "button";
      b.className = `btn ${btnCfg.className || "btn-secondary"} btn-sm`;
      b.textContent = btnCfg.label;
      b.addEventListener("click", () => btnCfg.onClick && btnCfg.onClick());
      footer.appendChild(b);
    }
    $("modal-overlay").classList.remove("hidden");
    if (onOpen) onOpen($("modal-body"));
  }

  function closeModal() {
    $("modal-overlay").classList.add("hidden");
    $("modal-body").innerHTML = "";
    $("modal-footer").innerHTML = "";
  }

  // ==================== AUTH & BOOTSTRAP ====================
  async function bootstrap() {
    initTheme();
    applyDOM();
    bindGlobalEvents();
    try {
      const status = await api("GET", "/api/auth/status");
      state.setupRequired = Boolean(status.setup_required);
      state.authenticated = Boolean(status.authenticated);
      state.username = status.username || "";

      if (state.setupRequired || !state.authenticated) {
        showAuthScreen(state.setupRequired);
      } else {
        await enterApp();
      }
    } catch (err) {
      showAuthScreen(false);
      showAuthError(err.message);
    }
  }

  function showAuthScreen(isSetup) {
    state.setupRequired = isSetup;
    state.authenticated = false;
    $("app-shell").classList.add("hidden");
    $("auth-screen").classList.remove("hidden");
    $("auth-error").classList.add("hidden");
    $("auth-password").value = "";
    $("auth-password-confirm").value = "";

    if (isSetup) {
      $("auth-setup-banner").classList.remove("hidden");
      $("auth-confirm-wrap").classList.remove("hidden");
      $("auth-password").minLength = 8;
      $("auth-password-confirm").required = true;
      $("auth-submit-btn").textContent = t("auth.setupBtn");
      $("auth-password").setAttribute("autocomplete", "new-password");
    } else {
      $("auth-setup-banner").classList.add("hidden");
      $("auth-confirm-wrap").classList.add("hidden");
      $("auth-password").removeAttribute("minlength");
      $("auth-password-confirm").required = false;
      $("auth-submit-btn").textContent = t("auth.loginBtn");
      $("auth-password").setAttribute("autocomplete", "current-password");
    }
  }

  function showAuthError(msg) {
    const el = $("auth-error");
    el.textContent = msg;
    el.classList.remove("hidden");
  }

  async function enterApp() {
    $("auth-screen").classList.add("hidden");
    $("app-shell").classList.remove("hidden");
    $("current-username").textContent = state.username || "admin";

    try {
      const [cfg, health] = await Promise.all([
        api("GET", "/api/config"),
        api("GET", "/api/health"),
      ]);
      state.config = cfg;
      $("sidebar-version").textContent = `v${health.version || "0.1.0"}`;
      updateSidebarModeBadge();
      initHardLinkRootsAndPresets();
      switchView("dashboard");
    } catch (err) {
      toast(err.message, "error");
    }
  }

  function updateSidebarModeBadge() {
    const mode = state.config?.bind_mount_mode || "host_helper";
    $("sidebar-mode-badge").textContent =
      mode === "native" ? t("sidebar.modeNative") : t("sidebar.modeHostHelper");
  }

  function switchView(viewName) {
    state.view = viewName;
    document.querySelectorAll(".nav-item").forEach((b) => {
      b.classList.toggle("active", b.dataset.view === viewName);
    });
    document.querySelectorAll(".view").forEach((v) => {
      v.classList.toggle("active", v.id === `view-${viewName}`);
    });
    updatePageHeader();

    if (viewName === "dashboard") loadDashboard();
    if (viewName === "hardlink") {
      if (!state.hlCurrentPath && state.config?.allowlist_roots?.length) {
        loadHLDirectory(state.config.allowlist_roots[0]);
      } else {
        renderHLEntries();
      }
    }
    if (viewName === "mounts") loadMounts();
    if (viewName === "security") loadSecurityView();
  }

  function updatePageHeader() {
    const map = {
      dashboard: ["nav.dashboard", "dashboard.subtitle"],
      hardlink: ["nav.hardlink", "hl.subtitle"],
      inode: ["nav.inode", "inode.subtitle"],
      mounts: ["nav.mounts", "mounts.subtitle"],
      security: ["nav.security", "sec.subtitle"],
    };
    const pair = map[state.view] || map.dashboard;
    $("page-title").textContent = t(pair[0]);
    $("page-subtitle").textContent = t(pair[1]);
  }

  function rerenderCurrentView() {
    updateSidebarModeBadge();
    if (state.dashboard) renderDashboard();
    renderHLPresets();
    renderHLEntries();
    if (state.hlCurrentDevID) {
      $("hl-src-dev-badge").textContent = t("hl.devBadge", { dev: state.hlCurrentDevID });
    }
    if (state.hlLastResult) renderHLResult(state.hlLastResult);
    if (state.inodeResult) renderInodeResult(state.inodeResult);
    if (state.mountsData) renderMounts();
    if (state.hooksData) renderHooks();
    if (state.config) renderSandboxCard();
    if (state.abeData) renderABE();
    if (state.auditEvents.length) renderFullAudit();
  }

  function fmtActionLabel(action) {
    const key = `action.${action}`;
    const label = t(key);
    return label === key ? action : label;
  }

  function fmtBackendMsg(msg) {
    if (!msg || getLang() !== "zh-CN") return msg || "";
    const s = String(msg);
    if (s.includes("dry-run: ready to create hard link")) return "预览正常，可创建零空间分享";
    if (s.includes("hard link created with read-only protection")) return "已创建分享并设为只读";
    if (s.includes("hard link created")) return "已创建分享（不占额外空间）";
    if (s.includes("target already exists")) return "目标已有同名文件，已跳过";
    if (s.includes("same inode")) return "目标已是同一文件，无需重复创建";
    if (s.includes("protected primary source root")) return "受保护的原件目录，不可删除";
    if (s.includes("sole remaining copy")) return "仅剩最后 1 份，不可删除";
    if (s.includes("pure-memory /proc/mounts check")) return "巡检完成：只读挂载均正常，未读数据盘";
    if (s.startsWith("logged in from ")) return "登录来源：" + s.slice(15);
    if (s.includes("SMB Access-Based Share Enumeration (ABE) is active")) {
      return "检查正常：所有共享都已开启无权自动隐藏。";
    }
    if (s.includes("Enable `access based share enum = yes`")) {
      return "建议在 [global] 中开启 access based share enum = yes，避免无权限用户看到私人共享名。";
    }
    if (s.includes("smb.conf is not readable")) {
      return "未读取到 smb.conf（本机体验或未挂载宿主机配置时属正常情况）。";
    }
    if (s.includes("To inspect live QTS SMB ABE")) {
      return "部署到 NAS 并只读挂载 smb.conf 后会自动显示检查结果。";
    }
    if (s.includes("chmod a-w updates permissions on the shared inode")) {
      return "注意：只读权限会同时作用于原文件与副本；若目标共享已设只读，可不勾此项。";
    }
    return s;
  }

  // ==================== VIEW 1: DASHBOARD ====================
  async function loadDashboard() {
    try {
      state.dashboard = await api("GET", "/api/dashboard");
      renderDashboard();
    } catch (err) {
      toast(err.message, "error");
    }
  }

  function renderDashboard() {
    const d = state.dashboard;
    if (!d) return;
    const ms = d.mounts_summary || {};
    const alerts = (ms.unmounted || 0) + (ms.warning_rw || 0);

    $("kpi-mounted-ro").textContent = String(ms.mounted_ro || 0);
    $("kpi-mounts-total").textContent = t("dashboard.mountsTotal", {
      total: ms.total || 0,
      disabled: ms.disabled || 0,
    });

    const alertEl = $("kpi-mount-alerts");
    alertEl.textContent = String(alerts);
    alertEl.className = `kpi-value ${ms.warning_rw > 0 ? "text-rose" : alerts > 0 ? "text-amber" : "text-emerald"}`;
    $("kpi-mount-alerts-detail").textContent =
      alerts === 0
        ? t("dashboard.alertsHealthy")
        : t("dashboard.alertsDetail", { unmounted: ms.unmounted || 0, rw: ms.warning_rw || 0 });

    $("kpi-hardlinks-count").textContent = String(d.hardlinks_created_count || 0);

    const hooks = d.hooks || {};
    const hooksOk = hooks.ensure_cron_configured && hooks.shutdown_hook_found;
    const hkState = $("kpi-hooks-state");
    hkState.textContent = hooksOk ? t("dashboard.hooksOk") : t("dashboard.hooksWarn");
    hkState.className = `kpi-value kpi-value-sm ${hooksOk ? "text-emerald" : "text-amber"}`;
    $("kpi-hooks-detail").textContent = t("dashboard.hooksDetail", {
      cron: hooks.ensure_cron_configured ? (getLang() === "zh-CN" ? "正常" : "OK") : "--",
      rc: hooks.shutdown_hook_found ? (getLang() === "zh-CN" ? "正常" : "OK") : "--",
    });

    // Volumes
    const volWrap = $("dash-volumes");
    const vols = d.volumes || [];
    if (!vols.length) {
      volWrap.innerHTML = `<div class="muted text-sm">${esc(t("dashboard.noVolumes"))}</div>`;
    } else {
      volWrap.innerHTML = vols
        .map((v) => {
          const pct = Math.min(100, Math.max(0, Number(v.used_percent || 0)));
          const warnCls = v.warning_high ? "high-watermark" : "";
          const fillCls = v.warning_high ? "warn" : "";
          return `
            <div class="volume-card ${warnCls}">
              <div class="volume-head">
                <div>
                  <div class="mono" style="font-weight:700;word-break:break-all">${esc(v.path)}</div>
                  <div class="muted text-xs">${esc(t("dashboard.volPartition", { dev: v.dev_id }))}</div>
                </div>
                <span class="badge ${v.warning_high ? "badge-rose" : "badge-cyan"}">${pct.toFixed(1)}%</span>
              </div>
              <div class="progress-track">
                <div class="progress-fill ${fillCls}" style="width:${pct}%"></div>
              </div>
              <div class="muted text-xs">
                ${esc(t("dashboard.volUsed", { used: fmtBytes(v.used_bytes), total: fmtBytes(v.total_bytes), avail: fmtBytes(v.avail_bytes) }))}
                ${v.warning_high ? ` · <strong class="text-rose">${esc(t("dashboard.volHighWarn"))}</strong>` : ""}
              </div>
            </div>`;
        })
        .join("");
    }

    // Recent audit table
    const body = $("dash-audit-body");
    const events = d.recent_audit || [];
    if (!events.length) {
      body.innerHTML = `<tr><td colspan="5" class="muted" style="text-align:center;padding:20px">${esc(t("common.empty"))}</td></tr>`;
    } else {
      body.innerHTML = events
        .slice(0, 10)
        .map((ev) => {
          const pathTxt = ev.target_path || ev.source_path || "--";
          return `
            <tr>
              <td class="mono text-xs">${esc(fmtTime(ev.timestamp))}</td>
              <td>
                <span class="text-xs" style="font-weight:600">${esc(fmtActionLabel(ev.action))}</span>
                ${ev.dry_run ? `<span class="badge badge-amber" style="margin-left:4px">${getLang() === "zh-CN" ? "仅预演" : "Preview"}</span>` : ""}
              </td>
              <td class="mono text-xs path-cell">${esc(pathTxt)}</td>
              <td>${renderStatusPill(ev.status)}</td>
              <td class="text-xs muted">${esc(fmtBackendMsg(ev.message || ""))}</td>
            </tr>`;
        })
        .join("");
    }
  }

  function renderStatusPill(status) {
    const s = String(status || "");
    const key = `status.${s}`;
    const label = t(key) === key ? s : t(key);
    if (s === "ok" || s === "created" || s === "idempotent") {
      return `<span class="badge badge-emerald">${esc(label)}</span>`;
    }
    if (s === "planned" || s === "skipped" || s === "warning") {
      return `<span class="badge badge-amber">${esc(label)}</span>`;
    }
    return `<span class="badge badge-rose">${esc(label)}</span>`;
  }

  // ==================== VIEW 2: HARD LINK STUDIO ====================
  function initHardLinkRootsAndPresets() {
    const roots = state.config?.allowlist_roots || [];
    const sel = $("hl-root-select");
    sel.innerHTML = roots.map((r) => `<option value="${esc(r)}">${esc(r)}</option>`).join("");

    renderHLPresets();

    const presets = state.config?.target_presets || [];
    if (presets.length && !state.hlTargetDir) {
      setHLTargetDir(presets[0].path);
    }
  }

  function renderHLPresets() {
    const presets = state.config?.target_presets || [];
    const wrap = $("hl-presets-wrap");
    const grid = $("hl-presets-grid");
    if (!presets.length) {
      wrap.classList.add("hidden");
      return;
    }
    wrap.classList.remove("hidden");
    grid.innerHTML = presets
      .map(
        (p) => `
      <button type="button" class="preset-card ${state.hlTargetDir === p.path ? "active" : ""}" data-preset-path="${esc(p.path)}">
        <div class="preset-name">${esc(p.name)}</div>
        <div class="preset-path mono">${esc(p.path)}</div>
      </button>`
      )
      .join("");

    grid.querySelectorAll(".preset-card").forEach((btn) => {
      btn.addEventListener("click", () => {
        setHLTargetDir(btn.dataset.presetPath);
      });
    });
  }

  function setHLTargetDir(dirPath) {
    state.hlTargetDir = dirPath;
    $("hl-target-input").value = dirPath;
    renderHLPresets();
    verifySameDevice();
  }

  async function loadHLDirectory(dirPath) {
    try {
      const data = await api("GET", `/api/fs/list?path=${encodeURIComponent(dirPath)}`);
      state.hlCurrentPath = data.path;
      state.hlParentPath = data.parent || "";
      state.hlSeparator = data.separator || "/";
      state.hlCurrentDevID = data.dev_id || 0;
      state.hlEntries = data.entries || [];
      $("hl-src-dev-badge").textContent = t("hl.devBadge", { dev: state.hlCurrentDevID });
      $("hl-up-btn").disabled = !state.hlParentPath;
      $("hl-filter-input").value = "";
      renderHLBreadcrumbs();
      renderHLEntries();
      verifySameDevice();
    } catch (err) {
      toast(err.message, "error");
    }
  }

  function renderHLBreadcrumbs() {
    const wrap = $("hl-breadcrumbs");
    const roots = state.config?.allowlist_roots || [];
    const cur = state.hlCurrentPath;
    const sep = state.hlSeparator || "/";

    const activeRoot = roots.find((r) => cur.toLowerCase().startsWith(r.toLowerCase())) || roots[0] || "";
    const parts = [];
    if (activeRoot) {
      parts.push({ label: activeRoot, path: activeRoot });
      const rest = cur.slice(activeRoot.length).replace(/^[/\\]+/, "");
      if (rest) {
        let acc = activeRoot;
        for (const seg of rest.split(/[/\\]+/)) {
          acc = acc.endsWith(sep) ? acc + seg : acc + sep + seg;
          parts.push({ label: seg, path: acc });
        }
      }
    } else {
      parts.push({ label: cur, path: cur });
    }

    wrap.innerHTML = parts
      .map(
        (p, idx) =>
          `${idx > 0 ? `<span class="muted">/</span>` : ""}<button type="button" class="crumb-btn" data-crumb="${esc(p.path)}">${esc(p.label)}</button>`
      )
      .join("");
    wrap.querySelectorAll(".crumb-btn").forEach((btn) => {
      btn.addEventListener("click", () => loadHLDirectory(btn.dataset.crumb));
    });
  }

  function renderHLEntries() {
    const body = $("hl-entries-body");
    const q = ($("hl-filter-input").value || "").trim().toLowerCase();
    const list = q
      ? state.hlEntries.filter((e) => e.name.toLowerCase().includes(q))
      : state.hlEntries;

    $("hl-selected-count").textContent = t("hl.selectedItems", { n: state.hlSelected.size });

    if (!list.length) {
      body.innerHTML = `<tr><td colspan="5" class="muted" style="text-align:center;padding:24px">${esc(t("common.empty"))}</td></tr>`;
      $("hl-select-all").checked = false;
      return;
    }

    const allChecked = list.length > 0 && list.every((e) => state.hlSelected.has(e.path));
    $("hl-select-all").checked = allChecked;

    body.innerHTML = list
      .map((e) => {
        const checked = state.hlSelected.has(e.path) ? "checked" : "";
        const iconId = e.is_dir ? "#ic-folder" : "#ic-file";
        const tags = [];
        if (e.is_privacy_flagged) {
          tags.push(`<span class="badge badge-rose">${esc(t("hl.privacyBadge"))}</span>`);
        }
        if (e.is_bind_mount_target) {
          tags.push(`<span class="badge badge-violet">${esc(t("hl.bindBadge"))}</span>`);
        }
        if (e.is_symlink) {
          tags.push(`<span class="badge badge-amber">${esc(t("hl.symlinkBadge"))}</span>`);
        }
        let nlinkCell = `<span class="mono muted">${e.is_dir ? "--" : esc(e.nlink)}</span>`;
        if (!e.is_dir && !e.is_symlink && e.nlink > 1) {
          nlinkCell = `<button type="button" class="badge badge-cyan badge-clickable" data-inspect-path="${esc(e.path)}" title="Inspect all inode peers">${esc(t("hl.sharedBadge", { n: e.nlink }))}</button>`;
        }
        return `
          <tr>
            <td class="col-check">
              <input type="checkbox" class="hl-row-check" data-path="${esc(e.path)}" ${checked} ${e.is_symlink ? "disabled" : ""} />
            </td>
            <td>
              <button type="button" class="entry-name-btn" data-open-dir="${e.is_dir ? esc(e.path) : ""}" data-toggle-file="${!e.is_dir ? esc(e.path) : ""}">
                <svg class="icon icon-sm ${e.is_dir ? "text-cyan" : "muted"}"><use href="${iconId}"/></svg>
                <span>${esc(e.name)}</span>
              </button>
              <span class="entry-tags">${tags.join("")}</span>
            </td>
            <td class="mono text-xs muted">${e.is_dir ? "DIR" : esc(fmtBytes(e.size))}</td>
            <td class="mono text-xs muted">${esc(e.inode)}</td>
            <td>${nlinkCell}</td>
          </tr>`;
      })
      .join("");

    body.querySelectorAll(".hl-row-check").forEach((cb) => {
      cb.addEventListener("change", () => {
        if (cb.checked) state.hlSelected.add(cb.dataset.path);
        else state.hlSelected.delete(cb.dataset.path);
        $("hl-selected-count").textContent = t("hl.selectedItems", { n: state.hlSelected.size });
        verifySameDevice();
      });
    });

    body.querySelectorAll(".entry-name-btn").forEach((btn) => {
      btn.addEventListener("click", () => {
        if (btn.dataset.openDir) {
          loadHLDirectory(btn.dataset.openDir);
        } else if (btn.dataset.toggleFile) {
          const p = btn.dataset.toggleFile;
          if (state.hlSelected.has(p)) state.hlSelected.delete(p);
          else state.hlSelected.add(p);
          renderHLEntries();
          verifySameDevice();
        }
      });
    });

    body.querySelectorAll("[data-inspect-path]").forEach((btn) => {
      btn.addEventListener("click", () => {
        jumpToInodeInspector(btn.dataset.inspectPath);
      });
    });
  }

  async function verifySameDevice() {
    const target = ($("hl-target-input").value || "").trim();
    const pill = $("hl-same-dev-pill");
    const warn = $("hl-cross-dev-warning");
    const execBtn = $("hl-execute-btn");

    const sampleSource = state.hlSelected.size > 0
      ? Array.from(state.hlSelected)[0]
      : state.hlCurrentPath;

    if (!sampleSource || !target) {
      pill.className = "badge badge-neutral";
      pill.textContent = "--";
      warn.classList.add("hidden");
      state.hlSameDevice = true;
      execBtn.disabled = false;
      return;
    }

    try {
      const res = await api(
        "GET",
        `/api/fs/same-device?source=${encodeURIComponent(sampleSource)}&target=${encodeURIComponent(target)}`
      );
      state.hlSameDevice = Boolean(res.same_device);
      if (res.same_device) {
        pill.className = "badge badge-emerald mono";
        pill.textContent = t("hl.sameDevOk", { dev: res.source_dev_id });
        warn.classList.add("hidden");
        execBtn.disabled = false;
      } else {
        pill.className = "badge badge-rose mono";
        pill.textContent = t("hl.sameDevFail", { src: res.source_dev_id, dst: res.target_dev_id });
        warn.textContent = t("hl.crossDevExplain");
        warn.classList.remove("hidden");
        execBtn.disabled = true;
      }
    } catch (err) {
      pill.className = "badge badge-amber";
      pill.textContent = err.message;
      warn.classList.add("hidden");
      execBtn.disabled = false;
    }
  }

  async function runHardLink(dryRun, confirmPrivacy = false) {
    const sources = Array.from(state.hlSelected);
    if (!sources.length) {
      toast(t("hl.needSelection"), "warn");
      return;
    }
    const targetDir = ($("hl-target-input").value || "").trim();
    if (!targetDir) {
      toast(t("hl.needTarget"), "warn");
      return;
    }

    const payload = {
      sources,
      target_dir: targetDir,
      base_root: state.hlCurrentPath,
      dry_run: dryRun,
      protect_readonly: $("hl-protect-ro").checked,
      conflict_policy: $("hl-conflict-select").value,
      structure_mode: $("hl-structure-select").value,
      confirm_privacy: confirmPrivacy,
    };

    try {
      const res = await api("POST", "/api/hardlinks", payload);
      state.hlLastResult = res;
      renderHLResult(res);

      if (res.needs_privacy_confirm && !confirmPrivacy) {
        const blocked = (res.items || []).filter((i) => i.status === "privacy_blocked");
        openModal({
          title: t("hl.privacyModalTitle"),
          bodyHTML: `
            <p>${esc(t("hl.privacyModalDesc"))}</p>
            <div class="stack-sm">
              ${blocked
                .map(
                  (b) =>
                    `<div class="callout callout-danger mono text-xs">${esc(b.source_path)}</div>`
                )
                .join("")}
            </div>`,
          footerButtons: [
            { label: t("common.cancel"), className: "btn-secondary", onClick: closeModal },
            {
              label: t("hl.privacyModalConfirm"),
              className: "btn-danger",
              onClick: () => {
                closeModal();
                runHardLink(dryRun, true);
              },
            },
          ],
        });
        return;
      }

      if (!dryRun && res.created_count > 0) {
        toast(`${t("hl.execTitle")}: +${res.created_count}`, "ok");
        loadHLDirectory(state.hlCurrentPath);
      } else if (dryRun) {
        toast(`${t("hl.dryRunTitle")}: ${res.planned_count}`, "ok");
      }
    } catch (err) {
      toast(err.message, "error");
    }
  }

  function renderHLResult(res) {
    const card = $("hl-result-card");
    card.classList.remove("hidden");
    $("hl-result-title").textContent = res.dry_run ? t("hl.dryRunTitle") : t("hl.execTitle");

    const badges = [];
    if (res.dry_run) {
      badges.push(`<span class="badge badge-amber">${esc(t("hl.badgePlanned", { n: res.planned_count }))}</span>`);
    } else {
      badges.push(`<span class="badge badge-emerald">${esc(t("hl.badgeCreated", { n: res.created_count }))}</span>`);
    }
    if (res.skipped_count > 0) badges.push(`<span class="badge badge-neutral">${esc(t("hl.badgeSkipped", { n: res.skipped_count }))}</span>`);
    if (res.error_count > 0) badges.push(`<span class="badge badge-rose">${esc(t("hl.badgeErrors", { n: res.error_count }))}</span>`);
    $("hl-result-badges").innerHTML = badges.join("");

    const caveat = $("hl-result-caveat");
    if (res.readonly_caveat) {
      caveat.textContent = fmtBackendMsg(res.readonly_caveat);
      caveat.classList.remove("hidden");
    } else {
      caveat.classList.add("hidden");
    }

    $("hl-result-body").innerHTML = (res.items || [])
      .map(
        (it) => `
      <tr>
        <td>${renderStatusPill(it.status)}</td>
        <td class="mono path-cell">${esc(it.source_path)}</td>
        <td class="mono path-cell">${esc(it.target_path || "--")}</td>
        <td class="muted">${esc(fmtBackendMsg(it.message || ""))}</td>
      </tr>`
      )
      .join("");
  }

  function openMkdirModal() {
    const parent = ($("hl-target-input").value || "").trim() || state.config?.allowlist_roots?.[0] || "";
    openModal({
      title: t("hl.mkdirTitle"),
      bodyHTML: `
        <div class="field">
          <label>${esc(t("hl.mkdirParent"))}</label>
          <input id="modal-mkdir-parent" type="text" class="input mono" value="${esc(parent)}" />
        </div>
        <div class="field">
          <label>${esc(t("hl.mkdirName"))}</label>
          <input id="modal-mkdir-name" type="text" class="input" placeholder="2026_Shared" />
        </div>`,
      footerButtons: [
        { label: t("common.cancel"), className: "btn-secondary", onClick: closeModal },
        {
          label: t("common.confirm"),
          className: "btn-primary",
          onClick: async () => {
            const p = ($("modal-mkdir-parent").value || "").trim();
            const n = ($("modal-mkdir-name").value || "").trim();
            try {
              const res = await api("POST", "/api/fs/mkdir", { parent: p, name: n });
              closeModal();
              setHLTargetDir(res.path);
              toast(t("hl.mkdirSuccess", { path: res.path }), "ok");
            } catch (err) {
              toast(err.message, "error");
            }
          },
        },
      ],
    });
  }

  // ==================== VIEW 3: INODE INSPECTOR ====================
  function jumpToInodeInspector(filePath) {
    $("inode-path-input").value = filePath;
    switchView("inode");
    inspectInode(filePath);
  }

  async function inspectInode(sourcePath) {
    if (!sourcePath) return;
    try {
      const res = await api("POST", "/api/inodes/inspect", { source_path: sourcePath });
      state.inodeResult = res;
      renderInodeResult(res);
    } catch (err) {
      toast(err.message, "error");
    }
  }

  function renderInodeResult(res) {
    $("inode-empty").classList.add("hidden");
    $("inode-result").classList.remove("hidden");

    $("inode-meta-dev").textContent = String(res.dev_id);
    $("inode-meta-ino").textContent = String(res.inode);
    $("inode-meta-size").textContent = fmtBytes(res.size);
    $("inode-meta-nlink").textContent = String(res.nlink);

    const skippedEl = $("inode-skipped-binds");
    if (res.skipped_bind_mounts && res.skipped_bind_mounts.length > 0) {
      skippedEl.textContent = t("inode.skippedBinds", {
        n: res.skipped_bind_mounts.length,
        list: res.skipped_bind_mounts.join(", "),
      });
      skippedEl.classList.remove("hidden");
    } else {
      skippedEl.classList.add("hidden");
    }

    const body = $("inode-peers-body");
    body.innerHTML = (res.peers || [])
      .map((peer) => {
        const badges = [];
        if (peer.is_source) badges.push(`<span class="badge badge-cyan">${esc(t("inode.roleSource"))}</span>`);
        if (peer.is_protected) badges.push(`<span class="badge badge-emerald">${esc(t("inode.roleProtected"))}</span>`);
        if (!peer.is_protected && peer.can_unlink) {
          badges.push(`<span class="badge badge-neutral">${esc(t("inode.roleSecondary"))}</span>`);
        }
        const actionBtn = peer.can_unlink
          ? `<button type="button" class="btn btn-danger btn-xs" data-unlink-path="${esc(peer.path)}">
               <svg class="icon icon-sm"><use href="#ic-trash"/></svg>
               <span>${esc(t("inode.unlinkBtn"))}</span>
             </button>`
          : `<span class="muted text-xs">${esc(fmtBackendMsg(peer.reason || "--"))}</span>`;

        return `
          <tr>
            <td class="mono path-cell">${esc(peer.path)}</td>
            <td><div class="btn-group">${badges.join("")}</div></td>
            <td>${actionBtn}</td>
          </tr>`;
      })
      .join("");

    body.querySelectorAll("[data-unlink-path]").forEach((btn) => {
      btn.addEventListener("click", () => {
        const target = btn.dataset.unlinkPath;
        openModal({
          title: t("inode.unlinkConfirmTitle"),
          bodyHTML: `
            <p>${esc(t("inode.unlinkConfirmDesc"))}</p>
            <div class="callout callout-warn mono text-xs">${esc(target)}</div>`,
          footerButtons: [
            { label: t("common.cancel"), className: "btn-secondary", onClick: closeModal },
            {
              label: t("inode.unlinkBtn"),
              className: "btn-danger",
              onClick: async () => {
                try {
                  const uRes = await api("POST", "/api/inodes/unlink", {
                    target_path: target,
                    expected_dev_id: res.dev_id,
                    expected_inode: res.inode,
                  });
                  closeModal();
                  toast(t("inode.unlinkSuccess", { n: uRes.remaining_nlink }), "ok");
                  inspectInode($("inode-path-input").value.trim());
                } catch (err) {
                  toast(err.message, "error");
                }
              },
            },
          ],
        });
      });
    });
  }

  // ==================== VIEW 4: BIND MOUNT MANAGER ====================
  async function loadMounts() {
    try {
      const [mData, hData] = await Promise.all([
        api("GET", "/api/mounts"),
        api("GET", "/api/mounts/hooks"),
      ]);
      state.mountsData = mData;
      state.hooksData = hData;
      renderMounts();
      renderHooks();
    } catch (err) {
      toast(err.message, "error");
    }
  }

  function renderMounts() {
    const data = state.mountsData;
    if (!data) return;

    const callout = $("mounts-mode-callout");
    const modeText =
      data.mode === "native" ? t("mounts.modeNative") : t("mounts.modeHostHelper");
    const confPath = state.config?.mounts_conf_path || "mounts.conf";
    callout.innerHTML = `<div>${esc(modeText)}</div><div class="mono text-xs muted" style="margin-top:4px">Config: ${esc(confPath)}</div>`;

    const body = $("mounts-rules-body");
    const rules = data.rules || [];
    if (!rules.length) {
      body.innerHTML = `<tr><td colspan="5" class="muted" style="text-align:center;padding:24px">${esc(t("common.empty"))}</td></tr>`;
      return;
    }

    body.innerHTML = rules
      .map((r) => {
        let statePill = `<span class="badge badge-amber">${esc(t("mounts.stateUnmounted"))}</span>`;
        let stateHint = "";
        if (r.state === "mounted_ro") {
          statePill = `<span class="badge badge-emerald">${esc(t("mounts.stateRO"))}</span>`;
          stateHint = t("mounts.stateROHint");
        } else if (r.state === "warning_rw") {
          statePill = `<span class="badge badge-rose">${esc(t("mounts.stateRW"))}</span>`;
          stateHint = t("mounts.stateRWHint");
        }
        return `
          <tr>
            <td>
              <label class="toggle-switch">
                <input type="checkbox" class="mount-toggle" data-id="${esc(r.id)}" ${r.enabled ? "checked" : ""} />
                <span class="toggle-slider"></span>
              </label>
            </td>
            <td class="mono text-xs path-cell">${esc(r.source)}</td>
            <td class="mono text-xs path-cell">${esc(r.target)}</td>
            <td>
              <div>${statePill}</div>
              ${stateHint ? `<div class="text-xs muted" style="margin-top:3px">${esc(stateHint)}</div>` : ""}
            </td>
            <td>
              <div class="btn-group">
                <button type="button" class="btn btn-secondary btn-xs" data-mount-id="${esc(r.id)}">${esc(t("mounts.btnMount"))}</button>
                <button type="button" class="btn btn-secondary btn-xs" data-umount-id="${esc(r.id)}">${esc(t("mounts.btnUmount"))}</button>
                <button type="button" class="btn btn-danger btn-xs" data-del-id="${esc(r.id)}" data-del-target="${esc(r.target)}">${esc(t("common.delete"))}</button>
              </div>
            </td>
          </tr>`;
      })
      .join("");

    body.querySelectorAll(".mount-toggle").forEach((cb) => {
      cb.addEventListener("change", async () => {
        try {
          await api("PATCH", `/api/mounts/${encodeURIComponent(cb.dataset.id)}`, {
            enabled: cb.checked,
          });
          toast("mounts.conf updated", "ok");
          loadMounts();
        } catch (err) {
          cb.checked = !cb.checked;
          toast(err.message, "error");
        }
      });
    });

    body.querySelectorAll("[data-mount-id]").forEach((btn) => {
      btn.addEventListener("click", async () => {
        try {
          const res = await api("POST", `/api/mounts/${encodeURIComponent(btn.dataset.mountId)}/mount`);
          toast(res.message, res.pending_host_helper ? "warn" : "ok");
          loadMounts();
        } catch (err) {
          toast(err.message, "error");
        }
      });
    });

    body.querySelectorAll("[data-umount-id]").forEach((btn) => {
      btn.addEventListener("click", async () => {
        try {
          const res = await api("POST", `/api/mounts/${encodeURIComponent(btn.dataset.umountId)}/umount`);
          toast(res.message, res.pending_host_helper ? "warn" : "ok");
          loadMounts();
        } catch (err) {
          toast(err.message, "error");
        }
      });
    });

    body.querySelectorAll("[data-del-id]").forEach((btn) => {
      btn.addEventListener("click", () => {
        const id = btn.dataset.delId;
        const target = btn.dataset.delTarget;
        openModal({
          title: t("mounts.deleteConfirmTitle"),
          bodyHTML: `
            <p>${esc(t("mounts.deleteConfirmDesc"))}</p>
            <div class="callout callout-warn mono text-xs">${esc(target)}</div>`,
          footerButtons: [
            { label: t("common.cancel"), className: "btn-secondary", onClick: closeModal },
            {
              label: t("common.delete"),
              className: "btn-danger",
              onClick: async () => {
                try {
                  await api("DELETE", `/api/mounts/${encodeURIComponent(id)}?umount=true`);
                  closeModal();
                  toast("Rule deleted", "ok");
                  loadMounts();
                } catch (err) {
                  toast(err.message, "error");
                }
              },
            },
          ],
        });
      });
    });
  }

  function renderHooks() {
    const h = state.hooksData;
    if (!h) return;
    $("mounts-hooks-grid").innerHTML = `
      <div class="hook-card">
        <div class="toolbar-row">
          <strong>${esc(t("mounts.cronCard"))}</strong>
          <span class="badge ${h.ensure_cron_configured ? "badge-emerald" : "badge-amber"}">
            ${esc(h.ensure_cron_configured ? t("mounts.hookHealthy") : t("mounts.hookMissing"))}
          </span>
        </div>
        <div class="mono text-xs muted">${esc(h.crontab_path || "/etc/config/crontab")}</div>
        ${
          h.matched_cron_lines?.length
            ? `<pre class="code-block mono">${esc(h.matched_cron_lines.join("\n"))}</pre>`
            : `<div class="muted text-xs">--</div>`
        }
      </div>
      <div class="hook-card">
        <div class="toolbar-row">
          <strong>${esc(t("mounts.rcKCard"))}</strong>
          <span class="badge ${h.shutdown_hook_found ? "badge-emerald" : "badge-amber"}">
            ${esc(h.shutdown_hook_found ? t("mounts.hookHealthy") : t("mounts.hookMissing"))}
          </span>
        </div>
        <div class="mono text-xs muted">${esc(h.shutdown_hook_dir || "/etc/rcK.d")}</div>
        ${
          h.shutdown_hook_files?.length
            ? `<pre class="code-block mono">${esc(h.shutdown_hook_files.join("\n"))}</pre>`
            : `<div class="muted text-xs">--</div>`
        }
      </div>`;
  }

  function openAddMountModal() {
    openModal({
      title: t("mounts.addModalTitle"),
      bodyHTML: `
        <div class="field">
          <label>${esc(t("mounts.addSource"))}</label>
          <div class="input-row">
            <input id="modal-mount-src" type="text" class="input mono flex-1" placeholder="/share/CACHEDEV1_DATA/MainLibrary/Movies" />
            <button type="button" class="btn btn-secondary btn-sm" id="modal-pick-src">${esc(t("common.browse"))}</button>
          </div>
        </div>
        <div class="field">
          <label>${esc(t("mounts.addTarget"))}</label>
          <div class="input-row">
            <input id="modal-mount-dst" type="text" class="input mono flex-1" placeholder="/share/CACHEDEV1_DATA/MediaTV/Movies" />
            <button type="button" class="btn btn-secondary btn-sm" id="modal-pick-dst">${esc(t("common.browse"))}</button>
          </div>
        </div>
        <label class="checkbox-label">
          <input type="checkbox" id="modal-mount-enabled" checked />
          <span>${esc(t("mounts.addEnabled"))}</span>
        </label>
        <div id="modal-inline-picker" class="hidden stack-sm"></div>`,
      footerButtons: [
        { label: t("common.cancel"), className: "btn-secondary", onClick: closeModal },
        {
          label: t("common.confirm"),
          className: "btn-primary",
          onClick: async () => {
            const source = ($("modal-mount-src").value || "").trim();
            const target = ($("modal-mount-dst").value || "").trim();
            const enabled = $("modal-mount-enabled").checked;
            try {
              await api("POST", "/api/mounts", { source, target, enabled });
              closeModal();
              toast("Bind mount rule added", "ok");
              loadMounts();
            } catch (err) {
              toast(err.message, "error");
            }
          },
        },
      ],
      onOpen: (body) => {
        const pickerWrap = body.querySelector("#modal-inline-picker");
        body.querySelector("#modal-pick-src").addEventListener("click", () => {
          mountInlinePicker(pickerWrap, "dir", (selectedPath) => {
            body.querySelector("#modal-mount-src").value = selectedPath;
            pickerWrap.classList.add("hidden");
          });
        });
        body.querySelector("#modal-pick-dst").addEventListener("click", () => {
          mountInlinePicker(pickerWrap, "dir", (selectedPath) => {
            body.querySelector("#modal-mount-dst").value = selectedPath;
            pickerWrap.classList.add("hidden");
          });
        });
      },
    });
  }

  // ==================== REUSABLE PATH PICKER ====================
  function openPathPickerModal(mode, initialPath, onPick) {
    openModal({
      title: mode === "file" ? t("inode.pickFile") : t("common.browse"),
      bodyHTML: `<div id="standalone-picker" class="stack-sm"></div>`,
      footerButtons: [{ label: t("common.close"), className: "btn-secondary", onClick: closeModal }],
      onOpen: (body) => {
        mountInlinePicker(
          body.querySelector("#standalone-picker"),
          mode,
          (picked) => {
            closeModal();
            onPick(picked);
          },
          initialPath
        );
      },
    });
  }

  async function mountInlinePicker(container, mode, onPick, startPath) {
    container.classList.remove("hidden");
    const roots = state.config?.allowlist_roots || [];
    let current = startPath || roots[0] || "";

    async function renderDir(dirPath) {
      container.innerHTML = `<div class="muted text-xs">${esc(t("common.loading"))}</div>`;
      try {
        const data = await api("GET", `/api/fs/list?path=${encodeURIComponent(dirPath)}`);
        current = data.path;
        const entries = (data.entries || []).filter((e) => (mode === "dir" ? e.is_dir : true));
        container.innerHTML = `
          <div class="input-row">
            <button type="button" class="btn btn-secondary btn-xs" id="pk-up" ${data.parent ? "" : "disabled"}>↑</button>
            <div class="mono text-xs flex-1" style="word-break:break-all">${esc(data.path)}</div>
            ${
              mode === "dir"
                ? `<button type="button" class="btn btn-primary btn-xs" id="pk-choose">${esc(t("common.selectDir"))}</button>`
                : ""
            }
          </div>
          <div class="picker-list">
            ${
              entries.length
                ? entries
                    .map(
                      (e) => `
                  <button type="button" class="picker-item" data-is-dir="${e.is_dir}" data-path="${esc(e.path)}">
                    <span class="entry-name-btn" style="pointer-events:none">
                      <svg class="icon icon-sm ${e.is_dir ? "text-cyan" : "muted"}"><use href="${e.is_dir ? "#ic-folder" : "#ic-file"}"/></svg>
                      <span>${esc(e.name)}</span>
                    </span>
                    <span class="mono text-xs muted">${e.is_dir ? "DIR" : esc(fmtBytes(e.size))}</span>
                  </button>`
                    )
                    .join("")
                : `<div class="muted text-xs" style="padding:14px;text-align:center">${esc(t("common.empty"))}</div>`
            }
          </div>`;

        const upBtn = container.querySelector("#pk-up");
        if (upBtn && data.parent) {
          upBtn.addEventListener("click", () => renderDir(data.parent));
        }
        const chooseBtn = container.querySelector("#pk-choose");
        if (chooseBtn) {
          chooseBtn.addEventListener("click", () => onPick(current));
        }
        container.querySelectorAll(".picker-item").forEach((item) => {
          item.addEventListener("click", () => {
            if (item.dataset.isDir === "true") {
              renderDir(item.dataset.path);
            } else {
              onPick(item.dataset.path);
            }
          });
        });
      } catch (err) {
        container.innerHTML = `<div class="callout callout-danger text-xs">${esc(err.message)}</div>`;
      }
    }

    renderDir(current);
  }

  // ==================== VIEW 5: SECURITY, SMB ABE & AUDIT ====================
  async function loadSecurityView() {
    renderSandboxCard();
    try {
      const [abe, aud] = await Promise.all([
        api("GET", "/api/smb/abe"),
        api("GET", "/api/audit?limit=100"),
      ]);
      state.abeData = abe;
      state.auditEvents = aud.events || [];
      renderABE();
      renderFullAudit();
    } catch (err) {
      toast(err.message, "error");
    }
  }

  function renderSandboxCard() {
    const cfg = state.config;
    if (!cfg) return;
    const renderChips = (arr, cls) =>
      arr && arr.length
        ? `<div class="chip-list">${arr.map((x) => `<span class="badge ${cls} mono">${esc(x)}</span>`).join("")}</div>`
        : `<span class="muted text-xs">--</span>`;

    $("sec-sandbox-body").innerHTML = `
      <div class="stack-sm">
        <strong class="text-xs muted">${esc(t("sec.allowlist"))}</strong>
        ${renderChips(cfg.allowlist_roots, "badge-cyan")}
      </div>
      <div class="stack-sm">
        <strong class="text-xs muted">${esc(t("sec.protected"))}</strong>
        ${renderChips(cfg.protected_source_roots, "badge-emerald")}
      </div>
      <div class="stack-sm">
        <strong class="text-xs muted">${esc(t("sec.privacy"))}</strong>
        ${renderChips(cfg.privacy_blacklist_patterns, "badge-rose")}
      </div>`;
  }

  function renderABE() {
    const rep = state.abeData;
    if (!rep) return;

    const isZh = getLang() === "zh-CN";
    const shareTable =
      rep.shares && rep.shares.length
        ? `
      <div class="table-wrap">
        <table class="data-table data-table-compact">
          <thead>
            <tr>
              <th>${esc(t("sec.abeColShare"))}</th>
              <th>${esc(t("sec.abeColPath"))}</th>
              <th>${esc(t("sec.abeColHide"))}</th>
              <th>${esc(t("sec.abeColPerm"))}</th>
              <th>${esc(t("sec.abeColGuest"))}</th>
              <th>${esc(t("sec.abeColBlock"))}</th>
            </tr>
          </thead>
          <tbody>
            ${rep.shares
              .map(
                (s) => `
              <tr>
                <td class="mono" style="font-weight:700">${esc(s.name)}</td>
                <td class="mono text-xs muted">${esc(s.path || "--")}</td>
                <td><span class="badge ${s.access_based_share_enum ? "badge-emerald" : "badge-amber"}">${s.access_based_share_enum ? (isZh ? "已隐藏" : "ON") : (isZh ? "未隐藏" : "OFF")}</span></td>
                <td><span class="badge ${s.read_only ? "badge-cyan" : "badge-neutral"}">${s.read_only ? (isZh ? "仅只读" : "RO") : (isZh ? "可读写" : "RW")}</span></td>
                <td><span class="badge ${s.guest_ok ? "badge-rose" : "badge-neutral"}">${s.guest_ok ? (isZh ? "允许" : "YES") : (isZh ? "禁止" : "NO")}</span></td>
                <td><span class="badge ${s.has_invalid_users ? "badge-emerald" : "badge-neutral"}">${s.has_invalid_users ? (isZh ? "已设置" : "Configured") : "--"}</span></td>
              </tr>`
              )
              .join("")}
          </tbody>
        </table>
      </div>`
        : "";

    $("sec-abe-body").innerHTML = `
      <div class="toolbar-row">
        <span class="badge ${rep.global_abe_enabled ? "badge-emerald" : "badge-amber"}">
          ${esc(rep.global_abe_enabled ? t("sec.abeGlobalOn") : t("sec.abeGlobalOff"))}
        </span>
        <span class="mono text-xs muted">${esc(rep.smb_conf_path || "/etc/config/smb.conf")}</span>
      </div>
      <div class="stack-sm">
        ${(rep.recommendations || []).map((r) => `<div class="callout callout-info text-xs">${esc(fmtBackendMsg(r))}</div>`).join("")}
      </div>
      ${shareTable}
      <div>
        <div class="code-head">
          <strong class="text-xs muted">${esc(t("sec.abeSnippet"))}</strong>
          <button type="button" class="btn btn-secondary btn-xs" id="copy-abe-snippet">${esc(t("common.copy"))}</button>
        </div>
        <pre class="code-block mono">${esc(rep.suggested_snippet || "")}</pre>
      </div>
      <div>
        <div class="code-head">
          <strong class="text-xs muted">${esc(t("sec.abeRestart"))}</strong>
          <button type="button" class="btn btn-secondary btn-xs" id="copy-abe-restart">${esc(t("common.copy"))}</button>
        </div>
        <pre class="code-block mono">${esc(rep.safe_restart_command || "")}</pre>
      </div>`;

    $("copy-abe-snippet")?.addEventListener("click", () => copyText(rep.suggested_snippet || ""));
    $("copy-abe-restart")?.addEventListener("click", () => copyText(rep.safe_restart_command || ""));
  }

  function renderFullAudit() {
    const q = ($("audit-filter-input").value || "").trim().toLowerCase();
    const list = q
      ? state.auditEvents.filter(
          (ev) =>
            (ev.action || "").toLowerCase().includes(q) ||
            (ev.source_path || "").toLowerCase().includes(q) ||
            (ev.target_path || "").toLowerCase().includes(q) ||
            (ev.message || "").toLowerCase().includes(q)
        )
      : state.auditEvents;

    const body = $("full-audit-body");
    if (!list.length) {
      body.innerHTML = `<tr><td colspan="6" class="muted" style="text-align:center;padding:20px">${esc(t("common.empty"))}</td></tr>`;
      return;
    }

    body.innerHTML = list
      .map(
        (ev) => `
      <tr>
        <td class="mono text-xs">${esc(fmtTime(ev.timestamp))}</td>
        <td class="text-xs" style="font-weight:600">${esc(fmtActionLabel(ev.action))}${ev.dry_run ? ` <span class="badge badge-amber">${getLang() === "zh-CN" ? "仅预演" : "Preview"}</span>` : ""}</td>
        <td class="text-xs">${esc(ev.actor || "--")}</td>
        <td class="mono text-xs path-cell">${esc(ev.target_path || ev.source_path || "--")}</td>
        <td>${renderStatusPill(ev.status)}</td>
        <td class="text-xs muted">${esc(fmtBackendMsg(ev.message || ""))}</td>
      </tr>`
      )
      .join("");
  }

  // ==================== EVENT WIRING ====================
  function bindGlobalEvents() {
    $("auth-theme-btn").addEventListener("click", toggleTheme);
    $("theme-toggle-btn").addEventListener("click", toggleTheme);
    $("auth-lang-btn").addEventListener("click", handleLangSwitch);
    $("lang-toggle-btn").addEventListener("click", handleLangSwitch);

    $("modal-close-btn").addEventListener("click", closeModal);
    $("modal-overlay").addEventListener("click", (e) => {
      if (e.target === $("modal-overlay")) closeModal();
    });

    // Auth form
    $("auth-form").addEventListener("submit", async (e) => {
      e.preventDefault();
      $("auth-error").classList.add("hidden");
      const username = $("auth-username").value.trim() || "admin";
      const password = $("auth-password").value;

      if (state.setupRequired) {
        if (password !== $("auth-password-confirm").value) {
          showAuthError(t("auth.passwordMismatch"));
          return;
        }
        try {
          await api("POST", "/api/auth/setup", { username, password });
          state.username = username;
          await enterApp();
        } catch (err) {
          showAuthError(err.message);
        }
        return;
      }

      try {
        await api("POST", "/api/auth/login", { username, password });
        state.username = username;
        await enterApp();
      } catch (err) {
        const extra = err.retryAfter ? ` (${err.retryAfter}s)` : "";
        showAuthError(err.message + extra);
      }
    });

    // Logout
    $("logout-btn").addEventListener("click", async () => {
      try {
        await api("POST", "/api/auth/logout");
      } catch {}
      showAuthScreen(false);
    });

    // Sidebar navigation
    document.querySelectorAll(".nav-item").forEach((btn) => {
      btn.addEventListener("click", () => switchView(btn.dataset.view));
    });

    // Dashboard actions
    $("dash-refresh-btn").addEventListener("click", loadDashboard);
    $("dash-goto-audit").addEventListener("click", () => switchView("security"));

    // Hard Link Studio actions
    $("hl-root-select").addEventListener("change", (e) => loadHLDirectory(e.target.value));
    $("hl-up-btn").addEventListener("click", () => {
      if (state.hlParentPath) loadHLDirectory(state.hlParentPath);
    });
    $("hl-refresh-btn").addEventListener("click", () => {
      if (state.hlCurrentPath) loadHLDirectory(state.hlCurrentPath);
    });
    $("hl-filter-input").addEventListener("input", renderHLEntries);
    $("hl-select-all").addEventListener("change", (e) => {
      const q = ($("hl-filter-input").value || "").trim().toLowerCase();
      const visible = q
        ? state.hlEntries.filter((x) => x.name.toLowerCase().includes(q))
        : state.hlEntries;
      for (const item of visible) {
        if (item.is_symlink) continue;
        if (e.target.checked) state.hlSelected.add(item.path);
        else state.hlSelected.delete(item.path);
      }
      renderHLEntries();
      verifySameDevice();
    });
    $("hl-clear-sel-btn").addEventListener("click", () => {
      state.hlSelected.clear();
      renderHLEntries();
      verifySameDevice();
    });

    let devCheckTimer = null;
    $("hl-target-input").addEventListener("input", (e) => {
      state.hlTargetDir = e.target.value.trim();
      clearTimeout(devCheckTimer);
      devCheckTimer = setTimeout(verifySameDevice, 350);
    });
    $("hl-browse-target-btn").addEventListener("click", () => {
      openPathPickerModal("dir", state.hlTargetDir || state.config?.allowlist_roots?.[0], (picked) => {
        setHLTargetDir(picked);
      });
    });
    $("hl-mkdir-btn").addEventListener("click", openMkdirModal);
    $("hl-dryrun-btn").addEventListener("click", () => runHardLink(true, false));
    $("hl-execute-btn").addEventListener("click", () => runHardLink(false, false));

    // Inode Inspector actions
    $("inode-form").addEventListener("submit", (e) => {
      e.preventDefault();
      inspectInode($("inode-path-input").value.trim());
    });
    $("inode-pick-btn").addEventListener("click", () => {
      openPathPickerModal("file", state.hlCurrentPath || state.config?.allowlist_roots?.[0], (picked) => {
        $("inode-path-input").value = picked;
        inspectInode(picked);
      });
    });

    // Mount Manager actions
    $("mounts-add-btn").addEventListener("click", openAddMountModal);
    $("mounts-ensure-btn").addEventListener("click", async () => {
      try {
        const res = await api("POST", "/api/mounts/ensure");
        toast(res.message, res.pending_host_helper ? "warn" : "ok");
        loadMounts();
      } catch (err) {
        toast(err.message, "error");
      }
    });
    $("mounts-reload-btn").addEventListener("click", async () => {
      try {
        const res = await api("POST", "/api/mounts/reload");
        toast(res.message, res.pending_host_helper ? "warn" : "ok");
        loadMounts();
      } catch (err) {
        toast(err.message, "error");
      }
    });

    // Security & Audit actions
    $("abe-refresh-btn").addEventListener("click", loadSecurityView);
    $("audit-refresh-btn").addEventListener("click", loadSecurityView);
    $("audit-filter-input").addEventListener("input", renderFullAudit);
    $("change-pw-form").addEventListener("submit", async (e) => {
      e.preventDefault();
      const cur = $("pw-current").value;
      const next = $("pw-new").value;
      const conf = $("pw-confirm").value;
      if (next !== conf) {
        toast(t("auth.passwordMismatch"), "error");
        return;
      }
      try {
        await api("POST", "/api/auth/password", {
          current_password: cur,
          new_password: next,
        });
        $("change-pw-form").reset();
        toast(t("sec.pwUpdated"), "ok");
      } catch (err) {
        toast(err.message, "error");
      }
    });
  }

  document.addEventListener("DOMContentLoaded", bootstrap);
})();
