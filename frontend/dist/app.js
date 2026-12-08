(() => {
  const $ = (id) => document.getElementById(id);

  const els = {
    mainContent: $("mainContent"),
    footerBar: $("footerBar"),

    heroCard: $("heroCard"),
    statusTitle: $("statusTitle"),
    statusSub: $("statusSub"),
    proxyToggle: $("proxyToggle"),
    metricsStrip: $("metricsStrip"),
    metricDownRate: $("metricDownRate"),
    metricDownTotal: $("metricDownTotal"),
    metricUpRate: $("metricUpRate"),
    metricUpTotal: $("metricUpTotal"),
    metricTCPActive: $("metricTCPActive"),
    metricTCPTotal: $("metricTCPTotal"),
    metricDNS: $("metricDNS"),
    metricPool: $("metricPool"),
    udpPill: $("udpPill"),
    statusBanner: $("statusBanner"),

    socksIp: $("socksIp"),
    socksPort: $("socksPort"),
    btnProbe: $("btnProbe"),
    probeFeedback: $("probeFeedback"),
    socksError: $("socksError"),
    policyHint: $("policyHint"),
    dirtyBar: $("dirtyBar"),
    btnRestart: $("btnRestart"),

    btnToggleAdv: $("btnToggleAdv"),
    advChevron: $("advChevron"),
    advMeta: $("advMeta"),
    advBody: $("advBody"),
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

    btnToggleLog: $("btnToggleLog"),
    logChevron: $("logChevron"),
    logBadge: $("logBadge"),
    logBody: $("logBody"),
    logViewer: $("logViewer"),
    btnCopyLogs: $("btnCopyLogs"),
    btnClearLogs: $("btnClearLogs"),

    footerCore: $("footerCore"),
  };

  let currentStatus = null;
  let allLogs = [];
  let logFilter = "all";
  let advOpen = false;
  let logOpen = false;
  let saveTimer = null;
  let resizeRaf = 0;
  let stickToBottom = true;

  const backend = () => window.go && window.go.main && window.go.main.App;

  function readFormConfig() {
    const portRaw = els.socksPort.value.trim();
    const portNum = portRaw === "" ? 0 : parseInt(portRaw, 10);
    const dnsPortRaw = els.dnsPort.value.trim();
    const dnsPortNum = dnsPortRaw === "" ? 1053 : parseInt(dnsPortRaw, 10);

    return {
      socks_ip: els.socksIp.value.trim() || "127.0.0.1",
      socks_port: Number.isNaN(portNum) ? 0 : portNum,
      dns_mode: els.dnsMode.value || "fakeip",
      udp_mode: els.udpMode.value || "drop-quic",
      hotspot_cidr: els.hotspotCidr.value.trim() || "192.168.137.0/24",
      hotspot_gw: els.hotspotGw.value.trim() || "192.168.137.1",
      host_ip: els.hostIp.value.trim(),
      fakeip_cidr: els.fakeipCidr.value.trim() || "198.19.0.0/16",
      fallback_dns: els.fallbackDns.value.trim() || "1.1.1.1:53",
      dns_ip: els.dnsIp.value.trim() || "127.0.0.1",
      dns_port: Number.isNaN(dnsPortNum) ? 1053 : dnsPortNum,
      debug: !!els.debugMode.checked,
    };
  }

  function applyConfigToForm(cfg) {
    if (!cfg) return;
    els.socksIp.value = cfg.socks_ip || "127.0.0.1";
    els.socksPort.value = cfg.socks_port > 0 ? String(cfg.socks_port) : "";
    els.dnsMode.value = cfg.dns_mode || "fakeip";
    els.udpMode.value = cfg.udp_mode || "drop-quic";
    els.fakeipCidr.value = cfg.fakeip_cidr || "198.19.0.0/16";
    els.fallbackDns.value = cfg.fallback_dns || "1.1.1.1:53";
    els.dnsIp.value = cfg.dns_ip || "127.0.0.1";
    els.dnsPort.value = cfg.dns_port > 0 ? String(cfg.dns_port) : "1053";
    els.hotspotCidr.value = cfg.hotspot_cidr || "192.168.137.0/24";
    els.hotspotGw.value = cfg.hotspot_gw || "192.168.137.1";
    els.hostIp.value = cfg.host_ip || "";
    els.debugMode.checked = !!cfg.debug;

    updateDNSModeVisibility();
    updatePolicySummary();
  }

  function updateDNSModeVisibility() {
    const mode = els.dnsMode.value;
    els.fakeipFields.classList.toggle("hidden", mode !== "fakeip");
    els.upstreamFields.classList.toggle("hidden", mode !== "upstream");
    scheduleWindowFit();
  }

  function isAdvancedDefault(cfg) {
    return (
      cfg.dns_mode === "fakeip" &&
      cfg.udp_mode === "drop-quic" &&
      cfg.hotspot_cidr === "192.168.137.0/24" &&
      cfg.hotspot_gw === "192.168.137.1" &&
      cfg.host_ip === "" &&
      cfg.fakeip_cidr === "198.19.0.0/16" &&
      cfg.fallback_dns === "1.1.1.1:53" &&
      cfg.dns_ip === "127.0.0.1" &&
      cfg.dns_port === 1053 &&
      !cfg.debug
    );
  }

  function updatePolicySummary() {
    const cfg = readFormConfig();
    const dnsLabel =
      cfg.dns_mode === "fakeip"
        ? "Fake-IP (socks5h)"
        : cfg.dns_mode === "upstream"
        ? `上游 DNS (${cfg.dns_ip}:${cfg.dns_port})`
        : "关闭 DNS 劫持";
    const udpLabel = cfg.udp_mode === "socks5" ? "UDP 走代理" : "丢弃 QUIC";
    els.policyHint.textContent = `${dnsLabel} · ${udpLabel}`;
    els.advMeta.textContent = isAdvancedDefault(cfg) ? "默认" : "已自定义";
    updateDirtyState();
  }

  function configsEqual(a, b) {
    if (!a || !b) return true;
    return (
      a.socks_ip === b.socks_ip &&
      a.socks_port === b.socks_port &&
      a.dns_mode === b.dns_mode &&
      a.udp_mode === b.udp_mode &&
      a.hotspot_cidr === b.hotspot_cidr &&
      a.hotspot_gw === b.hotspot_gw &&
      a.host_ip === b.host_ip &&
      a.fakeip_cidr === b.fakeip_cidr &&
      a.fallback_dns === b.fallback_dns &&
      a.dns_ip === b.dns_ip &&
      a.dns_port === b.dns_port &&
      !!a.debug === !!b.debug
    );
  }

  function updateDirtyState() {
    const wasHidden = els.dirtyBar.classList.contains("hidden");
    const shouldShow =
      !!(currentStatus && currentStatus.state === "running" && currentStatus.active_config) &&
      !configsEqual(readFormConfig(), currentStatus.active_config);
    els.dirtyBar.classList.toggle("hidden", !shouldShow);
    if (wasHidden !== !shouldShow) {
      scheduleWindowFit();
    }
  }

  function clearFieldErrors() {
    const changed =
      !els.socksError.classList.contains("hidden") || !els.advError.classList.contains("hidden");
    els.socksError.classList.add("hidden");
    els.socksError.textContent = "";
    els.advError.classList.add("hidden");
    els.advError.textContent = "";
    els.socksPort.classList.remove("invalid");
    els.socksIp.classList.remove("invalid");
    if (changed) {
      scheduleWindowFit();
    }
  }

  function showSocksError(msg, focusPort = false) {
    els.socksError.textContent = msg;
    els.socksError.classList.remove("hidden");
    if (focusPort) {
      els.socksPort.classList.add("invalid");
      els.socksPort.focus();
    }
    scheduleWindowFit();
  }

  // Fit window height to actual rendered DOM content (clamped to screen space).
  // Even when clamped on smaller displays, .card { flex-shrink: 0 } ensures 100% scrollability.
  function scheduleWindowFit() {
    if (!window.runtime || !window.runtime.WindowSetSize) return;
    if (resizeRaf) cancelAnimationFrame(resizeRaf);
    resizeRaf = requestAnimationFrame(() => {
      resizeRaf = 0;
      const cards = Array.from(els.mainContent.children);
      let cardsHeight = 0;
      let visibleCount = 0;
      for (const el of cards) {
        if (el.offsetParent === null) continue;
        cardsHeight += el.getBoundingClientRect().height;
        visibleCount++;
      }
      const style = window.getComputedStyle(els.mainContent);
      const padTop = parseFloat(style.paddingTop) || 14;
      const padBottom = parseFloat(style.paddingBottom) || 12;
      const gap = parseFloat(style.rowGap || style.gap) || 10;
      const footerH = els.footerBar ? els.footerBar.getBoundingClientRect().height : 30;
      const totalClientH =
        padTop +
        padBottom +
        cardsHeight +
        Math.max(0, visibleCount - 1) * gap +
        footerH +
        4;

      const chromeH =
        window.outerHeight > window.innerHeight ? window.outerHeight - window.innerHeight : 39;
      const chromeW =
        window.outerWidth > window.innerWidth ? window.outerWidth - window.innerWidth : 16;
      const screenCap = Math.min(
        860,
        Math.max(480, Math.floor((window.screen.availHeight || 900) * 0.85))
      );
      const targetH = Math.max(320, Math.min(Math.ceil(totalClientH + chromeH), screenCap));
      const targetW = Math.max(400, Math.round((window.innerWidth || 414) + chromeW));
      window.runtime.WindowSetSize(targetW, targetH);
    });
  }

  function renderStatus(st) {
    if (!st) return;
    const prevState = currentStatus && currentStatus.state;
    const prevBanner = els.statusBanner.textContent;
    currentStatus = st;

    const state = st.state || "stopped";
    const isRunning = state === "running";
    const isBusy = state === "starting" || state === "stopping";
    const hasWarn =
      isRunning &&
      (st.warning || (st.stats && (st.stats.udp_fallback || st.stats.inject_errors > 0)));

    els.heroCard.dataset.state = hasWarn ? "warning" : state;
    els.proxyToggle.checked = isRunning || state === "starting";
    els.proxyToggle.disabled = isBusy;
    els.btnClearCache.disabled = isRunning || isBusy;

    if (state === "stopped") {
      els.statusTitle.textContent = "已停止";
      els.statusSub.textContent = "热点流量当前走系统直连";
    } else if (state === "starting") {
      els.statusTitle.textContent = "正在启动...";
      els.statusSub.textContent = "正在探测 SOCKS5 与加载 WinDivert 规则";
    } else if (state === "stopping") {
      els.statusTitle.textContent = "正在停止...";
      els.statusSub.textContent = "正在冲刷连接并保存 Fake-IP 缓存";
    } else if (state === "running") {
      els.statusTitle.textContent = hasWarn ? "运行中（有提醒）" : "热点代理运行中";
      const parts = [];
      if (st.stats && st.stats.uptime) parts.push(`已运行 ${st.stats.uptime}`);
      if (st.stats && st.stats.host_ip) parts.push(`宿主机 ${st.stats.host_ip}`);
      if (parts.length === 0 && st.active_config) {
        parts.push(`SOCKS5 ${st.active_config.socks_ip}:${st.active_config.socks_port}`);
      }
      els.statusSub.textContent = parts.join(" · ");
    } else if (state === "error") {
      els.statusTitle.textContent = "启动或运行异常";
      els.statusSub.textContent = "请检查下方错误提示或展开运行日志";
    }

    // Metrics strip
    els.metricsStrip.classList.toggle("hidden", !isRunning);
    if (isRunning && st.stats) {
      els.metricDownRate.textContent = st.stats.downlink_rate_text || "0 B/s";
      els.metricDownTotal.textContent = st.stats.downlink_text || "0 B";
      els.metricUpRate.textContent = st.stats.uplink_rate_text || "0 B/s";
      els.metricUpTotal.textContent = st.stats.uplink_text || "0 B";
      els.metricTCPActive.textContent = String(st.stats.active_tcp_conns || 0);
      els.metricTCPTotal.textContent = `累计 ${st.stats.total_tcp_conns || 0}`;
      els.metricDNS.textContent = String(st.stats.dns_hijacks || 0);
      els.metricPool.textContent = `池 ${st.stats.fakeip_count || 0}`;

      const wantUDP = st.active_config && st.active_config.udp_mode === "socks5";
      if (wantUDP) {
        els.udpPill.classList.remove("hidden");
        if (st.stats.udp_fallback || st.stats.effective_udp_mode !== "socks5") {
          els.udpPill.textContent = "UDP：启动探测未通过，已锁定回退 drop-quic 直连";
        } else {
          els.udpPill.textContent = `UDP 代理：活跃会话 ${st.stats.active_udp_sessions || 0} / 累计 ${st.stats.total_udp_sessions || 0}`;
        }
      } else {
        els.udpPill.classList.add("hidden");
      }
    } else {
      els.udpPill.classList.add("hidden");
    }

    // Banner
    if (state === "error" && st.last_error) {
      els.statusBanner.className = "banner error";
      els.statusBanner.textContent = st.last_error;
    } else if (isRunning && st.warning) {
      els.statusBanner.className = "banner warn";
      els.statusBanner.textContent = st.warning;
    } else if (!st.is_admin) {
      els.statusBanner.className = "banner warn";
      els.statusBanner.textContent = "当前非管理员权限，启动透明代理需要管理员权限运行本程序。";
    } else {
      els.statusBanner.className = "banner hidden";
      els.statusBanner.textContent = "";
    }

    // Log badge
    const errs = st.error_count || 0;
    const warns = st.warn_count || 0;
    if (errs > 0) {
      els.logBadge.textContent = `${errs} 错误`;
      els.logBadge.className = "log-badge has-err";
    } else if (warns > 0) {
      els.logBadge.textContent = `${warns} 警告`;
      els.logBadge.className = "log-badge has-warn";
    } else {
      els.logBadge.textContent = allLogs.length > 0 ? `${allLogs.length} 条` : "正常";
      els.logBadge.className = "log-badge";
    }

    // Footer core status
    if (st.core_ready) {
      els.footerCore.textContent = "内核就绪 (hotspot-cli.exe)";
      els.footerCore.className = "footer-core ok";
    } else {
      const miss = (st.core_missing || []).join(", ");
      els.footerCore.textContent = `内核缺失: ${miss || "core/"}`;
      els.footerCore.className = "footer-core bad";
    }

    updateDirtyState();
    if (prevState !== state || prevBanner !== els.statusBanner.textContent) {
      scheduleWindowFit();
    }
  }

  function renderAllLogs() {
    const filtered = allLogs.filter((entry) => {
      if (logFilter === "issues") {
        return entry.level === "WARN" || entry.level === "ERROR";
      }
      return true;
    });

    if (filtered.length === 0) {
      els.logViewer.innerHTML = `<div class="log-empty">${
        logFilter === "issues" ? "暂无警告或错误日志" : "暂无运行日志"
      }</div>`;
      return;
    }

    const frag = document.createDocumentFragment();
    for (const entry of filtered) {
      frag.appendChild(createLogNode(entry));
    }
    els.logViewer.innerHTML = "";
    els.logViewer.appendChild(frag);
    if (stickToBottom) {
      els.logViewer.scrollTop = els.logViewer.scrollHeight;
    }
  }

  function createLogNode(entry) {
    const div = document.createElement("div");
    div.className = `log-line lvl-${entry.level || "INFO"}`;

    const ts = document.createElement("span");
    ts.className = "log-time";
    ts.textContent = entry.timestamp || "";

    const msg = document.createElement("span");
    msg.textContent = entry.message || "";

    div.appendChild(ts);
    div.appendChild(msg);
    return div;
  }

  function appendLog(entry) {
    allLogs.push(entry);
    if (allLogs.length > 1000) {
      allLogs.shift();
    }
    if (!logOpen) return;

    const visible =
      logFilter === "all" || entry.level === "WARN" || entry.level === "ERROR";
    if (!visible) return;

    const empty = els.logViewer.querySelector(".log-empty");
    if (empty) {
      els.logViewer.innerHTML = "";
    }
    els.logViewer.appendChild(createLogNode(entry));
    while (els.logViewer.children.length > 1000) {
      els.logViewer.removeChild(els.logViewer.firstChild);
    }
    if (stickToBottom) {
      els.logViewer.scrollTop = els.logViewer.scrollHeight;
    }
  }

  function scheduleAutoSave() {
    clearFieldErrors();
    updatePolicySummary();
    if (saveTimer) clearTimeout(saveTimer);
    saveTimer = setTimeout(async () => {
      const api = backend();
      if (!api) return;
      try {
        await api.SaveConfig(readFormConfig());
      } catch (err) {
        const msg = String(err || "配置格式有误");
        if (advOpen) {
          els.advError.textContent = msg;
          els.advError.classList.remove("hidden");
          scheduleWindowFit();
        } else {
          showSocksError(msg, false);
        }
      }
    }, 350);
  }

  // Event bindings
  els.proxyToggle.addEventListener("change", async () => {
    const api = backend();
    if (!api) return;
    clearFieldErrors();

    const wantStart = els.proxyToggle.checked;
    if (!wantStart) {
      try {
        await api.StopProxy();
      } catch (err) {
        showSocksError(String(err), false);
      }
      return;
    }

    const cfg = readFormConfig();
    if (!cfg.socks_port || cfg.socks_port < 1 || cfg.socks_port > 65535) {
      els.proxyToggle.checked = false;
      showSocksError("请先填写有效的 SOCKS5 端口 (1-65535)", true);
      return;
    }

    try {
      await api.StartProxy(cfg);
    } catch (err) {
      els.proxyToggle.checked = false;
      const msg = String(err);
      showSocksError(msg, msg.includes("SOCKS5 端口"));
    }
  });

  els.btnProbe.addEventListener("click", async () => {
    const api = backend();
    if (!api) return;
    clearFieldErrors();
    const cfg = readFormConfig();
    if (!cfg.socks_port || cfg.socks_port < 1 || cfg.socks_port > 65535) {
      showSocksError("请先填写 SOCKS5 端口后再测试", true);
      return;
    }
    els.btnProbe.disabled = true;
    els.probeFeedback.className = "probe-feedback";
    els.probeFeedback.textContent = "探测中...";
    try {
      await api.ProbeSocks(cfg.socks_ip, cfg.socks_port);
      els.probeFeedback.className = "probe-feedback ok";
      els.probeFeedback.textContent = "✓ 可连通";
    } catch (err) {
      els.probeFeedback.className = "probe-feedback fail";
      els.probeFeedback.textContent = "✕ 未连通";
      showSocksError(String(err), false);
    } finally {
      els.btnProbe.disabled = false;
    }
  });

  els.btnRestart.addEventListener("click", async () => {
    const api = backend();
    if (!api) return;
    clearFieldErrors();
    const cfg = readFormConfig();
    if (!cfg.socks_port || cfg.socks_port < 1 || cfg.socks_port > 65535) {
      showSocksError("请先填写有效的 SOCKS5 端口 (1-65535)", true);
      return;
    }
    els.btnRestart.disabled = true;
    try {
      await api.RestartProxy(cfg);
    } catch (err) {
      showSocksError(String(err), false);
    } finally {
      els.btnRestart.disabled = false;
    }
  });

  // Accordion: Advanced settings
  els.btnToggleAdv.addEventListener("click", () => {
    advOpen = !advOpen;
    els.advBody.classList.toggle("hidden", !advOpen);
    els.advChevron.classList.toggle("open", advOpen);
    els.btnToggleAdv.setAttribute("aria-expanded", String(advOpen));
    scheduleWindowFit();
  });

  // Accordion: Logs
  els.btnToggleLog.addEventListener("click", () => {
    logOpen = !logOpen;
    els.logBody.classList.toggle("hidden", !logOpen);
    els.logChevron.classList.toggle("open", logOpen);
    els.btnToggleLog.setAttribute("aria-expanded", String(logOpen));
    if (logOpen) {
      stickToBottom = true;
      renderAllLogs();
    }
    scheduleWindowFit();
  });

  // Auto-save inputs
  [
    els.socksIp,
    els.socksPort,
    els.dnsMode,
    els.udpMode,
    els.fakeipCidr,
    els.fallbackDns,
    els.dnsIp,
    els.dnsPort,
    els.hotspotCidr,
    els.hotspotGw,
    els.hostIp,
    els.debugMode,
  ].forEach((input) => {
    const evt = input.tagName === "SELECT" || input.type === "checkbox" ? "change" : "input";
    input.addEventListener(evt, () => {
      if (input === els.dnsMode) updateDNSModeVisibility();
      if (input === els.socksIp || input === els.socksPort) {
        els.probeFeedback.textContent = "";
      }
      scheduleAutoSave();
    });
  });

  els.btnResetAdv.addEventListener("click", async () => {
    const api = backend();
    if (!api) return;
    clearFieldErrors();
    try {
      const cfg = await api.ResetAdvancedConfig();
      applyConfigToForm(cfg);
    } catch (err) {
      els.advError.textContent = String(err);
      els.advError.classList.remove("hidden");
      scheduleWindowFit();
    }
  });

  els.btnClearCache.addEventListener("click", async () => {
    const api = backend();
    if (!api) return;
    clearFieldErrors();
    try {
      await api.ClearFakeIPCache();
      els.btnClearCache.textContent = "已清空缓存 ✓";
      setTimeout(() => {
        els.btnClearCache.textContent = "清空 Fake-IP 缓存";
      }, 1500);
    } catch (err) {
      els.advError.textContent = String(err);
      els.advError.classList.remove("hidden");
      scheduleWindowFit();
    }
  });

  // Log toolbar
  document.querySelectorAll(".seg-btn").forEach((btn) => {
    btn.addEventListener("click", () => {
      document.querySelectorAll(".seg-btn").forEach((b) => b.classList.remove("active"));
      btn.classList.add("active");
      logFilter = btn.dataset.filter || "all";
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
      setTimeout(() => {
        els.btnCopyLogs.textContent = "复制";
      }, 1200);
    } catch (_) {
      // Fallback ignored if clipboard unavailable
    }
  });

  async function init() {
    const api = backend();
    if (!api) return;

    if (window.runtime && window.runtime.EventsOn) {
      window.runtime.EventsOn("proxy:status", (st) => {
        renderStatus(st);
      });
      window.runtime.EventsOn("proxy:log", (entry) => {
        appendLog(entry);
      });
      window.runtime.EventsOn("ui:notice", (notice) => {
        if (!notice) return;
        showSocksError(notice.message || "", notice.focus === "socks_port");
      });
    }

    try {
      const boot = await api.GetBootstrap();
      allLogs = Array.isArray(boot.logs) ? boot.logs : [];
      applyConfigToForm(boot.config);
      renderStatus(boot.status);
      scheduleWindowFit();
      if (boot.config && !boot.config.socks_port) {
        els.socksPort.focus();
      }
    } catch (err) {
      showSocksError(`初始化失败: ${err}`, false);
    }
  }

  document.addEventListener("DOMContentLoaded", init);
})();
