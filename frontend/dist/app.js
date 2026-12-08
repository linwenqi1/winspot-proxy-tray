(() => {
  const $ = (id) => document.getElementById(id);

  const DEFAULTS = {
    socks_ip: "127.0.0.1",
    dns_mode: "fakeip",
    udp_mode: "drop-quic",
    hotspot_cidr: "192.168.137.0/24",
    hotspot_gw: "192.168.137.1",
    host_ip: "",
    fakeip_cidr: "198.19.0.0/16",
    fallback_dns: "1.1.1.1:53",
    dns_ip: "127.0.0.1",
    dns_port: 1053,
    debug: false,
  };

  const els = {
    viewMain: $("viewMain"),
    viewAdv: $("viewAdv"),
    viewLogs: $("viewLogs"),

    hero: $("hero"),
    powerBtn: $("powerBtn"),
    statusTitle: $("statusTitle"),
    statusSub: $("statusSub"),
    statusBanner: $("statusBanner"),

    metrics: $("metrics"),
    mDown: $("mDown"),
    mDownSub: $("mDownSub"),
    mUp: $("mUp"),
    mUpSub: $("mUpSub"),
    mTCP: $("mTCP"),
    mTCPSub: $("mTCPSub"),
    mDNS: $("mDNS"),
    mDNSSub: $("mDNSSub"),
    udpNote: $("udpNote"),

    socksField: $("socksField"),
    socksIp: $("socksIp"),
    socksPort: $("socksPort"),
    btnProbe: $("btnProbe"),
    probeFeedback: $("probeFeedback"),
    policyHint: $("policyHint"),
    socksError: $("socksError"),
    dirtyBar: $("dirtyBar"),
    btnRestart: $("btnRestart"),

    footerCore: $("footerCore"),
    footerCoreText: $("footerCoreText"),
    btnOpenAdv: $("btnOpenAdv"),
    btnOpenLogs: $("btnOpenLogs"),
    advDot: $("advDot"),
    logDot: $("logDot"),

    advMeta: $("advMeta"),
    advRunningNote: $("advRunningNote"),
    dnsMode: $("dnsMode"),
    udpMode: $("udpMode"),
    fakeipFields: $("fakeipFields"),
    fakeipCidr: $("fakeipCidr"),
    fallbackDns: $("fallbackDns"),
    upstreamFields: $("upstreamFields"),
    dnsIp: $("dnsIp"),
    dnsPort: $("dnsPort"),
    hotspotCidr: $("hotspotCidr"),
    hotspotGw: $("hotspotGw"),
    hostIp: $("hostIp"),
    debugMode: $("debugMode"),
    advError: $("advError"),
    btnResetAdv: $("btnResetAdv"),
    btnClearCache: $("btnClearCache"),

    logViewer: $("logViewer"),
    logCount: $("logCount"),
    btnCopyLogs: $("btnCopyLogs"),
    btnClearLogs: $("btnClearLogs"),
  };

  let currentStatus = null;
  let allLogs = [];
  let logFilter = "all";
  let openSheet = null; // "adv" | "logs" | null
  let saveTimer = null;
  let stickToBottom = true;

  const backend = () => window.go && window.go.main && window.go.main.App;

  /* ---------------- Sheets ---------------- */
  function showSheet(name) {
    openSheet = name;
    els.viewAdv.classList.toggle("open", name === "adv");
    els.viewLogs.classList.toggle("open", name === "logs");
    els.viewAdv.setAttribute("aria-hidden", String(name !== "adv"));
    els.viewLogs.setAttribute("aria-hidden", String(name !== "logs"));
    els.viewMain.classList.toggle("behind", !!name);
    if (name === "logs") {
      stickToBottom = true;
      renderAllLogs();
    }
  }

  function closeSheets() {
    showSheet(null);
  }

  /* ---------------- Config form ---------------- */
  function readFormConfig() {
    const portRaw = els.socksPort.value.trim();
    const portNum = portRaw === "" ? 0 : parseInt(portRaw, 10);
    const dnsPortRaw = els.dnsPort.value.trim();
    const dnsPortNum = dnsPortRaw === "" ? DEFAULTS.dns_port : parseInt(dnsPortRaw, 10);

    return {
      socks_ip: els.socksIp.value.trim() || DEFAULTS.socks_ip,
      socks_port: Number.isNaN(portNum) ? 0 : portNum,
      dns_mode: els.dnsMode.value || DEFAULTS.dns_mode,
      udp_mode: els.udpMode.value || DEFAULTS.udp_mode,
      hotspot_cidr: els.hotspotCidr.value.trim() || DEFAULTS.hotspot_cidr,
      hotspot_gw: els.hotspotGw.value.trim() || DEFAULTS.hotspot_gw,
      host_ip: els.hostIp.value.trim(),
      fakeip_cidr: els.fakeipCidr.value.trim() || DEFAULTS.fakeip_cidr,
      fallback_dns: els.fallbackDns.value.trim() || DEFAULTS.fallback_dns,
      dns_ip: els.dnsIp.value.trim() || DEFAULTS.dns_ip,
      dns_port: Number.isNaN(dnsPortNum) ? DEFAULTS.dns_port : dnsPortNum,
      debug: !!els.debugMode.checked,
    };
  }

  function applyConfigToForm(cfg) {
    if (!cfg) return;
    els.socksIp.value = cfg.socks_ip || DEFAULTS.socks_ip;
    els.socksPort.value = cfg.socks_port > 0 ? String(cfg.socks_port) : "";
    els.dnsMode.value = cfg.dns_mode || DEFAULTS.dns_mode;
    els.udpMode.value = cfg.udp_mode || DEFAULTS.udp_mode;
    els.fakeipCidr.value = cfg.fakeip_cidr || DEFAULTS.fakeip_cidr;
    els.fallbackDns.value = cfg.fallback_dns || DEFAULTS.fallback_dns;
    els.dnsIp.value = cfg.dns_ip || DEFAULTS.dns_ip;
    els.dnsPort.value = cfg.dns_port > 0 ? String(cfg.dns_port) : String(DEFAULTS.dns_port);
    els.hotspotCidr.value = cfg.hotspot_cidr || DEFAULTS.hotspot_cidr;
    els.hotspotGw.value = cfg.hotspot_gw || DEFAULTS.hotspot_gw;
    els.hostIp.value = cfg.host_ip || "";
    els.debugMode.checked = !!cfg.debug;

    updateDNSModeVisibility();
    updatePolicySummary();
  }

  function updateDNSModeVisibility() {
    const mode = els.dnsMode.value;
    els.fakeipFields.classList.toggle("hidden", mode !== "fakeip");
    els.upstreamFields.classList.toggle("hidden", mode !== "upstream");
  }

  function isAdvancedDefault(cfg) {
    return Object.keys(DEFAULTS).every((k) => k === "socks_ip" || cfg[k] === DEFAULTS[k]);
  }

  function updatePolicySummary() {
    const cfg = readFormConfig();
    const dnsLabel =
      cfg.dns_mode === "fakeip"
        ? "Fake-IP"
        : cfg.dns_mode === "upstream"
        ? `上游 DNS ${cfg.dns_ip}:${cfg.dns_port}`
        : "DNS 劫持关闭";
    const udpLabel = cfg.udp_mode === "socks5" ? "UDP 走代理" : "丢弃 QUIC";
    els.policyHint.textContent = `${dnsLabel} · ${udpLabel}`;

    const isDefault = isAdvancedDefault(cfg);
    els.advMeta.textContent = isDefault ? "默认" : "已自定义";
    els.advDot.classList.toggle("hidden", isDefault);
    els.advDot.className = isDefault ? "link-dot hidden" : "link-dot info";
    updateDirtyState();
  }

  function configsEqual(a, b) {
    if (!a || !b) return true;
    const keys = ["socks_ip", "socks_port", ...Object.keys(DEFAULTS).filter((k) => k !== "socks_ip")];
    return keys.every((k) => (k === "debug" ? !!a[k] === !!b[k] : a[k] === b[k]));
  }

  function updateDirtyState() {
    const running = !!(currentStatus && currentStatus.state === "running" && currentStatus.active_config);
    const dirty = running && !configsEqual(readFormConfig(), currentStatus.active_config);
    els.dirtyBar.classList.toggle("hidden", !dirty);
    els.advRunningNote.classList.toggle("hidden", !running);
  }

  /* ---------------- Errors ---------------- */
  function clearErrors() {
    els.socksError.classList.add("hidden");
    els.socksError.textContent = "";
    els.advError.classList.add("hidden");
    els.advError.textContent = "";
    els.socksField.classList.remove("invalid");
  }

  function showSocksError(msg, highlightField = false) {
    els.socksError.textContent = msg;
    els.socksError.classList.remove("hidden");
    if (highlightField) {
      els.socksField.classList.add("invalid");
      els.socksPort.focus();
    }
  }

  function showAdvError(msg) {
    els.advError.textContent = msg;
    els.advError.classList.remove("hidden");
  }

  function hasValidPort(cfg) {
    return cfg.socks_port >= 1 && cfg.socks_port <= 65535;
  }

  /* ---------------- Status rendering ---------------- */
  function setMetric(valueEl, subEl, value, sub) {
    valueEl.textContent = value;
    subEl.textContent = sub || "\u00a0";
  }

  function renderStatus(st) {
    if (!st) return;
    currentStatus = st;

    const state = st.state || "stopped";
    const s = st.stats || {};
    const isRunning = state === "running";
    const isBusy = state === "starting" || state === "stopping";
    const hasWarn = isRunning && !!(st.warning || s.udp_fallback || s.inject_errors > 0);

    els.hero.dataset.state = hasWarn ? "warning" : state;
    els.powerBtn.disabled = isBusy;
    els.btnClearCache.disabled = isRunning || isBusy;

    let title = "未开启";
    let sub = "热点设备当前直连上网";
    switch (state) {
      case "starting":
        title = "正在开启…";
        sub = "正在加载 WinDivert 并探测 SOCKS5";
        break;
      case "stopping":
        title = "正在关闭…";
        sub = "正在断开连接并保存缓存";
        break;
      case "running": {
        title = hasWarn ? "代理已开启 · 有提醒" : "代理已开启";
        const parts = [];
        if (s.uptime) parts.push(`已运行 ${s.uptime}`);
        if (s.host_ip) parts.push(`宿主机 ${s.host_ip}`);
        sub = parts.length ? parts.join(" · ") : "热点设备流量正经 SOCKS5 转发";
        break;
      }
      case "error":
        title = "启动失败";
        sub = "请查看下方提示，或打开日志";
        break;
    }
    els.statusTitle.textContent = title;
    els.statusSub.textContent = sub;
    els.powerBtn.title = isRunning ? "点击关闭代理" : isBusy ? "" : "点击开启代理";

    // Banner
    let bannerCls = "";
    let bannerText = "";
    if (state === "error" && st.last_error) {
      bannerCls = "error";
      bannerText = st.last_error;
    } else if (isRunning && st.warning) {
      bannerCls = "warn";
      bannerText = st.warning;
    } else if (!st.is_admin) {
      bannerCls = "warn";
      bannerText = "当前非管理员权限，开启代理需要以管理员身份运行。";
    }
    els.statusBanner.className = bannerCls ? `banner ${bannerCls}` : "banner hidden";
    els.statusBanner.textContent = bannerText;

    // Metrics
    els.metrics.dataset.active = String(isRunning);
    if (isRunning) {
      setMetric(els.mDown, els.mDownSub, s.downlink_rate_text || "0 B/s", `累计 ${s.downlink_text || "0 B"}`);
      setMetric(els.mUp, els.mUpSub, s.uplink_rate_text || "0 B/s", `累计 ${s.uplink_text || "0 B"}`);
      setMetric(els.mTCP, els.mTCPSub, String(s.active_tcp_conns || 0), `累计 ${s.total_tcp_conns || 0}`);
      setMetric(els.mDNS, els.mDNSSub, String(s.dns_hijacks || 0), `Fake-IP 池 ${s.fakeip_count || 0}`);
    } else {
      setMetric(els.mDown, els.mDownSub, "—", "");
      setMetric(els.mUp, els.mUpSub, "—", "");
      setMetric(els.mTCP, els.mTCPSub, "—", "");
      setMetric(els.mDNS, els.mDNSSub, "—", "");
    }

    const wantUDP = isRunning && st.active_config && st.active_config.udp_mode === "socks5";
    if (wantUDP) {
      els.udpNote.textContent =
        s.udp_fallback || s.effective_udp_mode !== "socks5"
          ? "UDP 探测未通过，本次已回退为 drop-quic"
          : `UDP 会话 ${s.active_udp_sessions || 0} 活跃 / ${s.total_udp_sessions || 0} 累计`;
      els.udpNote.classList.remove("hidden");
    } else {
      els.udpNote.classList.add("hidden");
    }

    // Footer
    if (st.core_ready) {
      els.footerCore.className = "core ok";
      els.footerCoreText.textContent = "内核就绪";
    } else {
      els.footerCore.className = "core bad";
      els.footerCoreText.textContent = `内核缺失：${(st.core_missing || []).join(", ") || "core/"}`;
    }

    const errs = st.error_count || 0;
    const warns = st.warn_count || 0;
    if (errs > 0) {
      els.logDot.className = "link-dot err";
    } else if (warns > 0) {
      els.logDot.className = "link-dot warn";
    } else {
      els.logDot.className = "link-dot hidden";
    }

    updateDirtyState();
  }

  /* ---------------- Logs ---------------- */
  function isVisibleLog(entry) {
    return logFilter === "all" || entry.level === "WARN" || entry.level === "ERROR";
  }

  function createLogNode(entry) {
    const div = document.createElement("div");
    div.className = `log-line lvl-${entry.level || "INFO"}`;
    const ts = document.createElement("span");
    ts.className = "log-time";
    ts.textContent = entry.timestamp || "";
    const msg = document.createElement("span");
    msg.textContent = entry.message || "";
    div.append(ts, msg);
    return div;
  }

  function updateLogCount() {
    els.logCount.textContent = `${allLogs.length} 条`;
  }

  function renderAllLogs() {
    updateLogCount();
    const filtered = allLogs.filter(isVisibleLog);
    if (filtered.length === 0) {
      els.logViewer.innerHTML = `<div class="log-empty">${logFilter === "issues" ? "没有警告或错误" : "暂无日志"}</div>`;
      return;
    }
    const frag = document.createDocumentFragment();
    filtered.forEach((e) => frag.appendChild(createLogNode(e)));
    els.logViewer.replaceChildren(frag);
    if (stickToBottom) els.logViewer.scrollTop = els.logViewer.scrollHeight;
  }

  function appendLog(entry) {
    allLogs.push(entry);
    if (allLogs.length > 1000) allLogs.shift();
    if (openSheet !== "logs") return;

    updateLogCount();
    if (!isVisibleLog(entry)) return;
    const empty = els.logViewer.querySelector(".log-empty");
    if (empty) els.logViewer.innerHTML = "";
    els.logViewer.appendChild(createLogNode(entry));
    while (els.logViewer.children.length > 1000) els.logViewer.removeChild(els.logViewer.firstChild);
    if (stickToBottom) els.logViewer.scrollTop = els.logViewer.scrollHeight;
  }

  /* ---------------- Persistence ---------------- */
  function scheduleAutoSave() {
    clearErrors();
    updatePolicySummary();
    if (saveTimer) clearTimeout(saveTimer);
    saveTimer = setTimeout(async () => {
      const api = backend();
      if (!api) return;
      try {
        await api.SaveConfig(readFormConfig());
      } catch (err) {
        const msg = String(err || "配置格式有误");
        if (openSheet === "adv") showAdvError(msg);
        else showSocksError(msg);
      }
    }, 350);
  }

  /* ---------------- Actions ---------------- */
  async function toggleProxy() {
    const api = backend();
    if (!api || els.powerBtn.disabled) return;
    clearErrors();

    const state = currentStatus ? currentStatus.state : "stopped";
    if (state === "running") {
      try {
        await api.StopProxy();
      } catch (err) {
        showSocksError(String(err));
      }
      return;
    }

    const cfg = readFormConfig();
    if (!hasValidPort(cfg)) {
      showSocksError("请先填写 SOCKS5 端口", true);
      return;
    }
    try {
      await api.StartProxy(cfg);
    } catch (err) {
      const msg = String(err);
      showSocksError(msg, msg.includes("SOCKS5 端口"));
    }
  }

  els.powerBtn.addEventListener("click", toggleProxy);

  els.btnProbe.addEventListener("click", async () => {
    const api = backend();
    if (!api) return;
    clearErrors();
    const cfg = readFormConfig();
    if (!hasValidPort(cfg)) {
      showSocksError("请先填写 SOCKS5 端口", true);
      return;
    }
    els.btnProbe.disabled = true;
    els.probeFeedback.className = "probe";
    els.probeFeedback.textContent = "测试中…";
    try {
      await api.ProbeSocks(cfg.socks_ip, cfg.socks_port);
      els.probeFeedback.className = "probe ok";
      els.probeFeedback.textContent = "✓ 可连通";
    } catch (err) {
      els.probeFeedback.className = "probe fail";
      els.probeFeedback.textContent = "✕ 无法连接";
      showSocksError(String(err));
    } finally {
      els.btnProbe.disabled = false;
    }
  });

  els.btnRestart.addEventListener("click", async () => {
    const api = backend();
    if (!api) return;
    clearErrors();
    const cfg = readFormConfig();
    if (!hasValidPort(cfg)) {
      showSocksError("请先填写 SOCKS5 端口", true);
      return;
    }
    els.btnRestart.disabled = true;
    try {
      await api.RestartProxy(cfg);
    } catch (err) {
      showSocksError(String(err));
    } finally {
      els.btnRestart.disabled = false;
    }
  });

  els.socksPort.addEventListener("keydown", (e) => {
    if (e.key === "Enter") toggleProxy();
  });

  els.btnOpenAdv.addEventListener("click", () => showSheet("adv"));
  els.btnOpenLogs.addEventListener("click", () => showSheet("logs"));
  document.querySelectorAll("[data-back]").forEach((b) => b.addEventListener("click", closeSheets));
  document.addEventListener("keydown", (e) => {
    if (e.key === "Escape" && openSheet) closeSheets();
  });

  [
    els.socksIp, els.socksPort, els.dnsMode, els.udpMode, els.fakeipCidr, els.fallbackDns,
    els.dnsIp, els.dnsPort, els.hotspotCidr, els.hotspotGw, els.hostIp, els.debugMode,
  ].forEach((input) => {
    const evt = input.tagName === "SELECT" || input.type === "checkbox" ? "change" : "input";
    input.addEventListener(evt, () => {
      if (input === els.dnsMode) updateDNSModeVisibility();
      if (input === els.socksIp || input === els.socksPort) els.probeFeedback.textContent = "";
      scheduleAutoSave();
    });
  });

  els.btnResetAdv.addEventListener("click", async () => {
    const api = backend();
    if (!api) return;
    clearErrors();
    try {
      applyConfigToForm(await api.ResetAdvancedConfig());
    } catch (err) {
      showAdvError(String(err));
    }
  });

  els.btnClearCache.addEventListener("click", async () => {
    const api = backend();
    if (!api) return;
    clearErrors();
    try {
      await api.ClearFakeIPCache();
      els.btnClearCache.textContent = "已清空 ✓";
      setTimeout(() => (els.btnClearCache.textContent = "清空 Fake-IP 缓存"), 1500);
    } catch (err) {
      showAdvError(String(err));
    }
  });

  document.querySelectorAll(".seg-btn").forEach((btn) => {
    btn.addEventListener("click", () => {
      document.querySelectorAll(".seg-btn").forEach((b) => b.classList.remove("active"));
      btn.classList.add("active");
      logFilter = btn.dataset.filter || "all";
      stickToBottom = true;
      renderAllLogs();
    });
  });

  els.logViewer.addEventListener("scroll", () => {
    const gap = els.logViewer.scrollHeight - els.logViewer.scrollTop - els.logViewer.clientHeight;
    stickToBottom = gap < 24;
  });

  els.btnClearLogs.addEventListener("click", async () => {
    const api = backend();
    if (api) await api.ClearLogs();
    allLogs = [];
    renderAllLogs();
  });

  els.btnCopyLogs.addEventListener("click", async () => {
    const text = allLogs.map((l) => `[${l.timestamp}] [${l.level}] ${l.message}`).join("\n");
    try {
      await navigator.clipboard.writeText(text);
      els.btnCopyLogs.textContent = "已复制";
      setTimeout(() => (els.btnCopyLogs.textContent = "复制"), 1200);
    } catch (_) {
      /* clipboard unavailable */
    }
  });

  /* ---------------- Boot ---------------- */
  async function init() {
    const api = backend();
    if (!api) return;

    if (window.runtime && window.runtime.EventsOn) {
      window.runtime.EventsOn("proxy:status", renderStatus);
      window.runtime.EventsOn("proxy:log", appendLog);
      window.runtime.EventsOn("ui:notice", (n) => {
        if (!n) return;
        closeSheets();
        showSocksError(n.message || "", n.focus === "socks_port");
      });
    }

    try {
      const boot = await api.GetBootstrap();
      allLogs = Array.isArray(boot.logs) ? boot.logs : [];
      applyConfigToForm(boot.config);
      renderStatus(boot.status);
      if (boot.config && !boot.config.socks_port) els.socksPort.focus();
    } catch (err) {
      showSocksError(`初始化失败：${err}`);
    }
  }

  document.addEventListener("DOMContentLoaded", init);
})();
