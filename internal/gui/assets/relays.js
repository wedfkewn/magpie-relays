(() => {
  const KIND_OPTIONS = [
    { id: "new-api", label: "New API" },
    { id: "one-api", label: "One API" },
    { id: "sub2api", label: "Sub2API" },
    { id: "veloera", label: "Veloera" },
    { id: "one-hub", label: "One Hub" },
    { id: "done-hub", label: "Done Hub" },
  ];

  const st = {
    sites: [],
    activeSiteId: "",
    loadingSites: false,

    loadingProfile: false,
    loggedIn: false,
    authMode: "",
    profile: null,
    loginError: "",
    checkingIn: false,
    showTokenInput: false,
    tokenInput: "",
    userIdInput: "",
    pasteSummary: "",
    loggingInToken: false,

    overview: null,
    loadingOverview: false,
    checkingInAll: false,
    autoCheckedOnce: false,

    keysLoaded: false,
    loadingKeys: false,
    keysError: "",
    keys: [],
    keySearch: "",
    keyStatusFilter: "all",
    keyTestResults: {},
    testingKeyId: "",
    revealed: {},
    revealingId: "",
    copiedId: "",
    renamingId: "",
    renameValue: "",
    savingRenameId: "",
    confirmDeleteId: "",
    deletingId: "",

    // Key Edit Modal
    keyEditOpen: false,
    keyEditItem: null,
    keyEditName: "",
    keyEditStatus: "active",
    keyEditUnlimited: true,
    keyEditQuotaUSD: "",
    keyEditNeverExpire: true,
    keyEditExpireDate: "",
    savingKeyEdit: false,
    keyEditError: "",

    catalog: null,
    loadingCatalog: false,

    // Import / Create Modal
    modalOpen: false,
    modalMode: "create", // "create" | "import" | "provider"
    importItem: null,
    customKeyName: "",
    selectedPlatform: "",
    selectedGroupId: 0,
    selectedModel: "",
    groupQuery: "",
    modelQuery: "",
    agents: [],
    selectedAgents: {},
    submittingModal: false,
    modalError: "",
    modalTestResult: null,
    modalTesting: false,

    // Site Add / Edit Modal
    siteModalOpen: false,
    editingSiteId: "",
    siteURL: "",
    siteName: "",
    siteKind: "new-api",
    siteQuotaUnit: "500000",
    siteAuthHeader: "",
    siteAuthUserId: "",
    siteRechargeURL: "",
    siteCheckin: false,
    sitePinned: false,
    siteAutoCheckin: false,
    detectingSite: false,
    detectHint: "",
    savingSite: false,
    siteModalError: "",
    confirmDeleteSite: false,
    confirmDeleteSiteId: "",
    deletingSiteId: "",

    // Delete Site Confirm Modal (with optional cleanup flags)
    deleteModalOpen: false,
    deleteModalSiteId: "",
    deleteRemoveRecords: false,
    deleteRemoveProviders: false,

    // Export / Import Sites Modal
    ioModalOpen: false,
    ioTab: "export", // "export" | "import"
    ioExportText: "",
    ioImportText: "",
    ioOverwrite: false,
    ioBusy: false,
    ioError: "",
    ioResult: "",

    records: [],
    loadingRecords: false,
    recordsCollapsed: false,
    confirmDeleteRecordId: "",
    deletingRecordId: "",
    toast: null,
  };

  let loginPollTimer = null;
  let loginPollSiteId = "";
  let loginPollDeadline = 0;
  let toastTimer = null;
  let toastEl = null;

  function activeSite() {
    return st.sites.find((s) => s.id === st.activeSiteId) || st.sites[0] || null;
  }

  function isOneAPI(site) {
    return ["new-api", "one-api", "veloera", "one-hub", "done-hub"].includes(site?.kind);
  }

  function maskKey(k) {
    const t = String(k || "").trim();
    if (t.includes("*")) return t;
    if (t.length <= 12) return t.slice(0, 4) + "****";
    return t.slice(0, 8) + "..." + t.slice(-4);
  }

  function isUnauthorized(e) {
    if (e?.status === 401) return true;
    return /登录已失效|请先登录/.test(String(e?.message || e));
  }

  function handleAuthExpired(e) {
    if (!isUnauthorized(e)) return false;
    stopLoginPoll();
    st.loggedIn = false;
    st.profile = null;
    st.keysLoaded = false;
    st.keys = [];
    st.keysError = "";
    st.catalog = null;
    st.modalOpen = false;
    st.loginError = String(e?.message || "登录已失效，请重新登录");
    render();
    return true;
  }

  function renderToast() {
    if (toastEl) {
      toastEl.remove();
      toastEl = null;
    }
    if (!st.toast) return;
    const t = el("div", `relay-toast ${st.toast.type}`);
    t.setAttribute("role", st.toast.type === "err" ? "alert" : "status");
    const msg = el("div", "relay-toast-msg");
    msg.textContent = st.toast.text;
    const x = el("button", "relay-toast-close");
    x.type = "button";
    x.setAttribute("aria-label", "关闭提示");
    x.textContent = "×";
    x.onclick = () => {
      st.toast = null;
      if (toastTimer) {
        clearTimeout(toastTimer);
        toastTimer = null;
      }
      renderToast();
    };
    t.append(msg, x);
    document.body.append(t);
    toastEl = t;
  }

  function setToast(type, text) {
    if (toastTimer) {
      clearTimeout(toastTimer);
      toastTimer = null;
    }
    st.toast = { type, text };
    renderToast();
    const delay = type === "ok" ? 3200 : type === "warn" ? 7000 : 0;
    if (delay > 0) {
      toastTimer = setTimeout(() => {
        if (st.toast && st.toast.text === text) {
          st.toast = null;
          renderToast();
        }
      }, delay);
    }
  }

  function stopLoginPoll() {
    if (loginPollTimer) {
      clearInterval(loginPollTimer);
      loginPollTimer = null;
    }
    loginPollSiteId = "";
    loginPollDeadline = 0;
  }

  function startLoginPoll(siteId) {
    stopLoginPoll();
    loginPollSiteId = siteId;
    loginPollDeadline = Date.now() + 3 * 60 * 1000;
    loginPollTimer = setInterval(async () => {
      if (st.activeSiteId !== siteId || st.loggedIn || Date.now() > loginPollDeadline) {
        stopLoginPoll();
        return;
      }
      await refreshProfile(true);
      if (st.loggedIn && st.activeSiteId === siteId) {
        stopLoginPoll();
        setToast("ok", `${activeSite()?.name || "站点"} 登录成功`);
        await Promise.all([loadSites(true), loadKeys(), refreshRecords()]);
      }
    }, 1500);
  }

  async function loadSites(keepSelection) {
    st.loadingSites = true;
    try {
      const res = await api("relays/sites");
      st.sites = res?.sites || [];
      if (!keepSelection || !st.sites.some((s) => s.id === st.activeSiteId)) {
        const kept = localStorage.getItem("magpie-active-relay");
        st.activeSiteId =
          st.sites.find((s) => s.id === kept)?.id || st.sites[0]?.id || "";
      }
    } catch (e) {
      setToast("err", String(e?.message || e));
    } finally {
      st.loadingSites = false;
      render();
    }
  }

  function resetSiteViewState() {
    stopLoginPoll();
    st.loggedIn = false;
    st.authMode = "";
    st.profile = null;
    st.loginError = "";
    st.showTokenInput = false;
    st.tokenInput = "";
    st.pasteSummary = "";
    st.userIdInput = activeSite()?.authUserId || "";
    st.keysLoaded = false;
    st.loadingKeys = false;
    st.keysError = "";
    st.keys = [];
    st.keySearch = "";
    st.keyStatusFilter = "all";
    st.keyTestResults = {};
    st.testingKeyId = "";
    st.keyEditOpen = false;
    st.keyEditItem = null;
    st.revealed = {};
    st.revealingId = "";
    st.renamingId = "";
    st.confirmDeleteId = "";
    st.confirmDeleteSiteId = "";
    st.catalog = null;
    st.modalOpen = false;
    st.modalTestResult = null;
    st.modalTesting = false;
  }

  async function selectSite(siteId) {
    if (!siteId || siteId === st.activeSiteId) return;
    st.activeSiteId = siteId;
    try {
      localStorage.setItem("magpie-active-relay", siteId);
    } catch {}
    resetSiteViewState();
    render();
    await refreshProfile(false);
    if (st.loggedIn && !st.keysLoaded && !st.loadingKeys) {
      await loadKeys();
    }
  }

  async function refreshProfile(quiet) {
    const site = activeSite();
    if (!site) return;
    const reqSiteId = site.id;
    if (!quiet) {
      st.loadingProfile = true;
      st.loginError = "";
      render();
    }
    try {
      const res = await api(`relays/profile?site=${encodeURIComponent(reqSiteId)}`);
      if (st.activeSiteId !== reqSiteId) return;
      const wasLoggedIn = st.loggedIn;
      st.loggedIn = !!res?.loggedIn;
      st.authMode = res?.authMode || "";
      st.profile = res?.profile || null;
      if (st.loggedIn) {
        st.loginError = "";
        stopLoginPoll();
        const sObj = st.sites.find((x) => x.id === reqSiteId);
        if (sObj) sObj.loggedIn = true;
      } else {
        if (res?.expired) {
          st.keysLoaded = false;
          st.keys = [];
          st.catalog = null;
        }
        if (!quiet && res?.error) st.loginError = res.error;
      }
      if (quiet && st.loggedIn !== wasLoggedIn) render();
    } catch (e) {
      if (st.activeSiteId !== reqSiteId) return;
      if (!quiet) {
        st.loggedIn = false;
        st.loginError = String(e?.message || e);
      }
    } finally {
      if (!quiet && st.activeSiteId === reqSiteId) {
        st.loadingProfile = false;
        render();
      }
    }
  }

  async function refreshRecords() {
    st.loadingRecords = true;
    try {
      const res = await api("relays/records");
      st.records = res?.records || [];
    } catch {
      // ignore
    } finally {
      st.loadingRecords = false;
      render();
    }
  }

  async function loadCatalog(force) {
    const site = activeSite();
    if (!site) return [];
    if (st.catalog && !force) return st.catalog;
    st.loadingCatalog = true;
    render();
    try {
      const res = await api(`relays/catalog?site=${encodeURIComponent(site.id)}`);
      st.catalog = res?.groups || [];
      return st.catalog;
    } catch (e) {
      if (handleAuthExpired(e)) return [];
      throw e;
    } finally {
      st.loadingCatalog = false;
      render();
    }
  }

  async function loadAgents() {
    try {
      const s = await api("state");
      st.agents = (s?.agents || []).filter((a) =>
        (a.fields || []).some((f) => f.key === "model"),
      );
    } catch {
      st.agents = [];
    }
  }

  async function openWebLogin() {
    const site = activeSite();
    if (!site) return;
    st.loginError = "";
    render();
    try {
      await api("relays/login/open", { siteId: site.id });
      startLoginPoll(site.id);
    } catch (e) {
      st.loginError = String(e?.message || e);
      st.showTokenInput = true;
      render();
    }
  }

  async function confirmWebLogin() {
    const site = activeSite();
    if (!site) return;
    st.loginError = "";
    render();
    try {
      await api("relays/login/confirm", { siteId: site.id });
      setTimeout(() => {
        if (!st.loggedIn && st.activeSiteId === site.id) void refreshProfile(true);
      }, 900);
    } catch (e) {
      st.loginError = String(e?.message || e);
      render();
    }
  }

  async function openRecharge() {
    const site = activeSite();
    if (!site) return;
    try {
      const res = await api("relays/recharge/open", { siteId: site.id });
      if (res?.external && res?.url) {
        api("open", { url: res.url });
      }
    } catch (e) {
      setToast("err", String(e?.message || e));
    }
  }

  async function doCheckin() {
    const site = activeSite();
    if (!site || st.checkingIn) return;
    st.checkingIn = true;
    render();
    try {
      const res = await api("relays/checkin", { siteId: site.id });
      const ci = res?.checkin;
      if (st.profile) st.profile.checkin = ci;
      setToast("ok", ci?.message || "签到完成");
      await refreshProfile(true);
    } catch (e) {
      if (handleAuthExpired(e)) return;
      setToast("err", String(e?.message || e));
    } finally {
      st.checkingIn = false;
      render();
    }
  }

  let pastePreviewTimer = null;

  function schedulePastePreview() {
    clearTimeout(pastePreviewTimer);
    const raw = st.tokenInput.trim();
    const site = activeSite();
    if (!raw || !site) {
      st.pasteSummary = "";
      return;
    }
    pastePreviewTimer = setTimeout(async () => {
      try {
        const res = await api("relays/login/paste", {
          siteId: site.id,
          raw,
          userId: st.userIdInput.trim(),
          preview: true,
        });
        if (st.tokenInput.trim() === raw) {
          st.pasteSummary = res?.summary || "";
          if (res?.userId && !st.userIdInput.trim()) {
            st.userIdInput = res.userId;
          }
          const hintEl = document.querySelector("[data-relay-paste-hint]");
          if (hintEl) {
            hintEl.textContent = st.pasteSummary ? `已识别：${st.pasteSummary}` : "";
            hintEl.className = st.pasteSummary ? "relay-paste-hint ok" : "relay-paste-hint";
          }
        }
      } catch {
        st.pasteSummary = "";
      }
    }, 220);
  }

  async function submitTokenLogin() {
    const site = activeSite();
    const raw = st.tokenInput.trim();
    if (!site || !raw || st.loggingInToken) return;
    st.loggingInToken = true;
    st.loginError = "";
    render();
    try {
      const res = await api("relays/login/paste", {
        siteId: site.id,
        raw,
        userId: st.userIdInput.trim(),
      });
      st.loggedIn = !!res?.loggedIn;
      st.authMode = res?.authMode || "";
      st.profile = res?.profile || null;
      st.tokenInput = "";
      st.pasteSummary = "";
      st.showTokenInput = false;
      setToast("ok", `${site.name} 登录成功${res?.summary ? `（${res.summary}）` : ""}`);
      await Promise.all([loadSites(true), loadKeys(), refreshOverview(false)]);
    } catch (e) {
      st.loginError = String(e?.message || e);
    } finally {
      st.loggingInToken = false;
      render();
    }
  }

  async function refreshOverview(probeOffline) {
    if (st.loadingOverview || !st.sites.length) return;
    st.loadingOverview = true;
    render();
    try {
      const res = await api("relays/overview", { probeOffline: !!probeOffline });
      st.overview = res || null;
      if (res?.sites && st.activeSiteId) {
        const cur = res.sites.find((x) => x.siteId === st.activeSiteId);
        if (cur && cur.loggedIn && typeof cur.balance === "number" && st.profile) {
          st.profile.balance = cur.balance;
          if (typeof cur.usedQuota === "number") st.profile.usedQuota = cur.usedQuota;
          if (cur.checkin) st.profile.checkin = cur.checkin;
        }
      }
    } catch (e) {
      if (probeOffline) setToast("err", `总览刷新失败：${e?.message || e}`);
    } finally {
      st.loadingOverview = false;
      render();
    }
  }

  async function doCheckinAll(onlyAuto) {
    if (st.checkingInAll || !st.sites.length) return;
    st.checkingInAll = true;
    if (!onlyAuto) render();
    try {
      const res = await api("relays/checkin-all", { onlyAuto: !!onlyAuto });
      const items = res?.results || [];
      const okCount = items.filter((x) => x.status === "ok").length;
      const alreadyCount = items.filter((x) => x.status === "already").length;
      const errItems = items.filter((x) => x.status === "error");
      if (!onlyAuto) {
        const parts = [];
        if (okCount) parts.push(`成功 ${okCount}`);
        if (alreadyCount) parts.push(`已签 ${alreadyCount}`);
        if (errItems.length) parts.push(`失败 ${errItems.length}`);
        const msg = parts.length ? `全部签到完成：${parts.join(" · ")}` : "暂无需要签到的站点";
        setToast(errItems.length ? "warn" : "ok", msg);
      } else if (okCount > 0) {
        setToast("ok", `每日自动签到完成：成功 ${okCount} 个站点`);
      }
      if (okCount > 0 || alreadyCount > 0 || !onlyAuto) {
        await Promise.all([refreshOverview(false), refreshProfile(true)]);
      }
    } catch (e) {
      if (!onlyAuto) setToast("err", String(e?.message || e));
    } finally {
      st.checkingInAll = false;
      render();
    }
  }

  function overviewForSite(siteId) {
    return st.overview?.sites?.find((x) => x.siteId === siteId) || null;
  }

  function openKeyEditModal(item) {
    st.keyEditOpen = true;
    st.keyEditItem = item;
    st.keyEditName = item.name || "";
    st.keyEditStatus = item.status === "disabled" ? "disabled" : "active";
    st.keyEditUnlimited = !!item.unlimitedQuota;
    st.keyEditQuotaUSD = typeof item.remainQuota === "number" ? String(item.remainQuota) : "";
    const exp = item.expiredTime;
    if (!exp || exp <= 0) {
      st.keyEditNeverExpire = true;
      st.keyEditExpireDate = "";
    } else {
      st.keyEditNeverExpire = false;
      const d = new Date(exp * 1000);
      const pad = (n) => String(n).padStart(2, "0");
      st.keyEditExpireDate = `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
    }
    st.keyEditError = "";
    render();
  }

  async function submitKeyEdit() {
    const site = activeSite();
    const item = st.keyEditItem;
    if (!site || !item || item.id === undefined || st.savingKeyEdit) return;
    const name = st.keyEditName.trim();
    if (!name) {
      st.keyEditError = "Key 名称不能为空";
      render();
      return;
    }
    const body = { siteId: site.id, id: item.id, name, status: st.keyEditStatus };
    if (isOneAPI(site)) {
      body.unlimitedQuota = !!st.keyEditUnlimited;
      if (!st.keyEditUnlimited) {
        const val = Number(st.keyEditQuotaUSD);
        if (!Number.isFinite(val) || val < 0) {
          st.keyEditError = "请输入有效的非负美元额度";
          render();
          return;
        }
        body.remainQuota = val;
      }
      if (st.keyEditNeverExpire) {
        body.expiredTime = -1;
      } else if (st.keyEditExpireDate) {
        const dt = new Date(`${st.keyEditExpireDate}T23:59:59`);
        if (Number.isNaN(dt.getTime())) {
          st.keyEditError = "过期日期无效";
          render();
          return;
        }
        body.expiredTime = Math.floor(dt.getTime() / 1000);
      }
    }
    st.savingKeyEdit = true;
    st.keyEditError = "";
    render();
    try {
      await api("relays/keys/update", body);
      st.keyEditOpen = false;
      st.keyEditItem = null;
      setToast("ok", "已更新 API Key");
      await loadKeys();
    } catch (e) {
      if (handleAuthExpired(e)) return;
      st.keyEditError = String(e?.message || e);
    } finally {
      st.savingKeyEdit = false;
      render();
    }
  }

  async function testKeyRow(rowId, item) {
    const site = activeSite();
    if (!site || st.testingKeyId) return;
    st.testingKeyId = rowId;
    render();
    try {
      const res = await api("relays/keys/test", {
        siteId: site.id,
        id: item.id || 0,
        key: item.masked ? "" : item.key,
        platform: "openai",
        deep: false,
      });
      st.keyTestResults[rowId] = res;
      setToast(res?.ok ? "ok" : "err", res?.ok ? `测活通过 · ${res.latencyMs}ms` : `测活失败：${res?.message || "未知错误"}`);
    } catch (e) {
      st.keyTestResults[rowId] = { ok: false, message: String(e?.message || e) };
      setToast("err", String(e?.message || e));
    } finally {
      st.testingKeyId = "";
      render();
    }
  }

  async function testModalKey() {
    const site = activeSite();
    const item = st.importItem;
    if (!site || !item || st.modalTesting) return;
    st.modalTesting = true;
    st.modalTestResult = null;
    render();
    try {
      const res = await api("relays/keys/test", {
        siteId: site.id,
        id: item.id || 0,
        key: item.masked ? "" : item.key,
        platform: st.selectedPlatform || "openai",
        model: st.selectedModel || "",
        deep: !!st.selectedModel,
      });
      st.modalTestResult = res;
    } catch (e) {
      st.modalTestResult = { ok: false, message: String(e?.message || e) };
    } finally {
      st.modalTesting = false;
      render();
    }
  }

  async function moveSiteOrder(siteId, delta) {
    const idx = st.sites.findIndex((s) => s.id === siteId);
    const target = idx + delta;
    if (idx < 0 || target < 0 || target >= st.sites.length) return;
    if (st.sites[idx].pinned !== st.sites[target].pinned) return;
    const ids = st.sites.map((s) => s.id);
    [ids[idx], ids[target]] = [ids[target], ids[idx]];
    try {
      const res = await api("relays/sites/reorder", { ids });
      st.sites = res?.sites || st.sites;
      render();
    } catch (e) {
      setToast("err", String(e?.message || e));
    }
  }

  async function openIOModal(tab) {
    st.ioModalOpen = true;
    st.ioTab = tab || "export";
    st.ioError = "";
    st.ioResult = "";
    if (st.ioTab === "export") {
      await loadExportJSON();
    }
    render();
  }

  async function loadExportJSON() {
    st.ioBusy = true;
    st.ioError = "";
    render();
    try {
      const res = await api("relays/sites/export");
      st.ioExportText = JSON.stringify(res, null, 2);
    } catch (e) {
      st.ioError = String(e?.message || e);
    } finally {
      st.ioBusy = false;
      render();
    }
  }

  async function submitSitesImport() {
    if (st.ioBusy) return;
    let bundle = null;
    try {
      bundle = JSON.parse(st.ioImportText.trim());
    } catch {
      st.ioError = "JSON 格式无效，请检查内容";
      render();
      return;
    }
    if (!bundle || !Array.isArray(bundle.sites)) {
      st.ioError = "缺少 sites 数组字段";
      render();
      return;
    }
    st.ioBusy = true;
    st.ioError = "";
    st.ioResult = "";
    render();
    try {
      const res = await api("relays/sites/import", { bundle, overwrite: st.ioOverwrite });
      st.sites = res?.sites || st.sites;
      const parts = [`新增 ${res?.added || 0}`, `更新 ${res?.updated || 0}`, `跳过 ${res?.skipped || 0}`];
      st.ioResult = `导入完成：${parts.join(" · ")}${res?.errors?.length ? `（${res.errors.length} 项错误：${res.errors.join("; ")}）` : ""}`;
      if (!st.activeSiteId && st.sites.length) {
        st.activeSiteId = st.sites[0].id;
      }
      setToast("ok", `站点导入完成：${parts.join(" · ")}`);
      await refreshOverview(false);
    } catch (e) {
      st.ioError = String(e?.message || e);
    } finally {
      st.ioBusy = false;
      render();
    }
  }

  function openDeleteSiteModal(siteId) {
    st.deleteModalOpen = true;
    st.deleteModalSiteId = siteId;
    st.deleteRemoveRecords = false;
    st.deleteRemoveProviders = false;
    st.confirmDeleteSiteId = "";
    render();
  }

  async function logout() {
    const site = activeSite();
    if (!site) return;
    stopLoginPoll();
    try {
      await api("relays/logout", { siteId: site.id });
      resetSiteViewState();
      setToast("ok", `已退出 ${site.name} 并清除本地会话`);
      await loadSites(true);
    } catch (e) {
      setToast("err", String(e?.message || e));
    }
  }

  async function loadKeys() {
    const site = activeSite();
    if (!site || st.loadingKeys) return;
    const reqSiteId = site.id;
    st.loadingKeys = true;
    st.keysError = "";
    render();
    try {
      const res = await api(`relays/keys?site=${encodeURIComponent(reqSiteId)}`);
      if (st.activeSiteId !== reqSiteId) return;
      st.keys = res?.keys || [];
      st.keysLoaded = true;
      st.revealed = {};
      st.confirmDeleteId = "";
      st.renamingId = "";
    } catch (e) {
      if (st.activeSiteId !== reqSiteId) return;
      if (handleAuthExpired(e)) return;
      st.keysError = String(e?.message || e);
    } finally {
      if (st.activeSiteId === reqSiteId) {
        st.loadingKeys = false;
        render();
      }
    }
  }

  async function ensureFullKey(rowId, item) {
    if (!item.masked) return item.key;
    if (item.id === undefined) {
      throw new Error("该 Key 已脱敏且缺少 ID，无法读取明文");
    }
    const site = activeSite();
    if (!site) throw new Error("未选择站点");
    st.revealingId = rowId;
    render();
    try {
      const res = await api("relays/keys/reveal", { siteId: site.id, id: item.id });
      const full = (res?.key || "").trim();
      if (!full) throw new Error("站点未返回完整 API Key");
      item.key = full;
      item.masked = false;
      st.keys = st.keys.map((k) => (k.id === item.id ? { ...k, key: full, masked: false } : k));
      return full;
    } catch (e) {
      if (handleAuthExpired(e)) throw e;
      throw e;
    } finally {
      st.revealingId = "";
      render();
    }
  }

  async function toggleReveal(rowId, item) {
    if (st.revealed[rowId]) {
      st.revealed[rowId] = false;
      render();
      return;
    }
    try {
      await ensureFullKey(rowId, item);
      st.revealed[rowId] = true;
      render();
    } catch (e) {
      setToast("err", String(e?.message || e));
    }
  }

  async function copyKey(rowId, item) {
    try {
      const full = await ensureFullKey(rowId, item);
      await navigator.clipboard.writeText(full);
      st.copiedId = rowId;
      setToast("ok", "已复制 API Key");
      render();
      setTimeout(() => {
        if (st.copiedId === rowId) {
          st.copiedId = "";
          render();
        }
      }, 2000);
    } catch (e) {
      setToast("err", String(e?.message || e || "复制失败"));
    }
  }

  async function submitRename(rowId, keyId) {
    const site = activeSite();
    const name = st.renameValue.trim();
    if (!site || !name || st.savingRenameId) return;
    st.savingRenameId = rowId;
    render();
    try {
      await api("relays/keys/rename", { siteId: site.id, id: keyId, name });
      st.keys = st.keys.map((k) => (k.id === keyId ? { ...k, name } : k));
      st.renamingId = "";
      st.renameValue = "";
      setToast("ok", "已修改 API Key 名称（已同步到网页端）");
    } catch (e) {
      if (handleAuthExpired(e)) return;
      setToast("err", String(e?.message || e));
    } finally {
      st.savingRenameId = "";
      render();
    }
  }

  async function submitDelete(rowId, keyId) {
    const site = activeSite();
    if (!site || st.deletingId) return;
    st.deletingId = rowId;
    render();
    try {
      await api("relays/keys/delete", { siteId: site.id, id: keyId });
      st.keys = st.keys.filter((k) => k.id !== keyId);
      delete st.revealed[rowId];
      st.confirmDeleteId = "";
      setToast("ok", "已删除 API Key");
    } catch (e) {
      if (handleAuthExpired(e)) return;
      setToast("err", String(e?.message || e));
    } finally {
      st.deletingId = "";
      render();
    }
  }

  async function deleteRecord(id) {
    if (!id || st.deletingRecordId) return;
    st.deletingRecordId = id;
    render();
    try {
      await api("relays/records/delete", { id });
      st.records = st.records.filter((r) => r.id !== id);
      st.confirmDeleteRecordId = "";
      setToast("ok", "已删除添加记录");
    } catch (e) {
      setToast("err", String(e?.message || e));
    } finally {
      st.deletingRecordId = "";
      render();
    }
  }

  function applyDefaultSelection(groups) {
    if (!groups?.length) {
      st.selectedPlatform = "";
      st.selectedGroupId = 0;
      st.selectedModel = "";
      return;
    }
    const stillValid = groups.find((g) => g.id === st.selectedGroupId);
    if (stillValid) {
      st.selectedPlatform = (stillValid.platform || "").trim().toLowerCase();
      const hasModel = (stillValid.models || []).some((m) => m.name === st.selectedModel);
      if (!hasModel) st.selectedModel = stillValid.models?.[0]?.name || "";
      return;
    }
    st.selectedPlatform = (groups[0].platform || "").trim().toLowerCase();
    const matching = groups.filter(
      (g) => (g.platform || "").trim().toLowerCase() === st.selectedPlatform,
    );
    if (matching.length) {
      st.selectedGroupId = matching[0].id;
      st.selectedModel = matching[0].models?.[0]?.name || "";
    }
  }

  async function openCreateModal() {
    st.modalMode = "create";
    st.importItem = null;
    st.customKeyName = "";
    st.selectedPlatform = "";
    st.selectedGroupId = 0;
    st.selectedModel = "";
    st.groupQuery = "";
    st.modelQuery = "";
    st.selectedAgents = {};
    st.modalError = "";
    st.modalTestResult = null;
    st.modalTesting = false;
    st.modalOpen = true;
    render();
    try {
      const [groups] = await Promise.all([loadCatalog(false), loadAgents()]);
      applyDefaultSelection(groups);
    } catch (e) {
      st.modalError = String(e?.message || e);
    }
    render();
  }

  async function openImportModal(rowId, item, mode) {
    let fullItem = item;
    if (item.masked) {
      try {
        const full = await ensureFullKey(rowId, item);
        fullItem = { ...item, key: full, masked: false };
      } catch (e) {
        setToast("err", String(e?.message || e));
        return;
      }
    }
    st.modalMode = mode || "import";
    st.importItem = fullItem;
    st.customKeyName = "";
    st.selectedPlatform = "";
    st.selectedGroupId = 0;
    st.selectedModel = "";
    st.groupQuery = "";
    st.modelQuery = "";
    st.selectedAgents = {};
    st.modalError = "";
    st.modalTestResult = null;
    st.modalTesting = false;
    st.modalOpen = true;
    render();
    try {
      const [groups] = await Promise.all([loadCatalog(false), loadAgents()]);
      let matched =
        fullItem.groupId !== undefined
          ? groups.find((g) => g.id === fullItem.groupId)
          : fullItem.groupName
            ? groups.find((g) => g.key === fullItem.groupName || g.name === fullItem.groupName)
            : null;
      if (!matched && groups.length) matched = groups[0];
      if (matched) {
        st.selectedPlatform = (matched.platform || "").trim().toLowerCase();
        st.selectedGroupId = matched.id;
        const m = (matched.models || [])[0];
        st.selectedModel = m?.name || "";
      }
    } catch (e) {
      st.modalError = String(e?.message || e);
    }
    render();
  }

  async function refreshModalCatalog() {
    if (st.loadingCatalog) return;
    st.modalError = "";
    try {
      const groups = await loadCatalog(true);
      applyDefaultSelection(groups);
    } catch (e) {
      st.modalError = String(e?.message || e);
    }
    render();
  }

  async function submitModal() {
    const site = activeSite();
    if (!site || st.submittingModal) return;
    const groups = st.catalog || [];
    const grp = groups.find((g) => g.id === st.selectedGroupId);
    if (!grp || !st.selectedModel) {
      st.modalError = "请先选择分组与模型";
      render();
      return;
    }
    st.submittingModal = true;
    st.modalError = "";
    render();
    try {
      let keyVal = st.importItem?.key || "";
      let keyName = st.importItem?.name || "";
      if (st.modalMode === "create") {
        const desiredName =
          st.customKeyName.trim() || `${site.name} ${st.selectedModel}`;
        const created = await api("relays/keys/create", {
          siteId: site.id,
          groupId: grp.id,
          groupKey: grp.key || "",
          model: st.selectedModel,
          name: desiredName,
        });
        keyVal = created?.key || "";
        keyName = desiredName;
        st.modalMode = "import";
        st.importItem = { key: keyVal, name: keyName, groupId: grp.id, groupName: grp.name };
      }
      const pickedAgents =
        st.modalMode === "provider"
          ? []
          : Object.entries(st.selectedAgents)
              .filter(([, v]) => v)
              .map(([k]) => k);
      const res = await api("relays/import", {
        siteId: site.id,
        key: keyVal,
        name: keyName || `${site.name} ${grp.name}`,
        groupName: grp.name,
        platform: grp.platform,
        model: st.selectedModel,
        agents: pickedAgents,
      });
      st.modalOpen = false;
      const appliedCount = (res?.appliedAgents || []).length;
      const errs = res?.errors || [];
      if (errs.length) {
        setToast(
          "warn",
          `已添加到供应商池（成功应用 ${appliedCount} 个），部分应用失败：${errs.join("；")}`,
        );
      } else {
        setToast(
          "ok",
          appliedCount
            ? `已导入供应商并应用到 ${appliedCount} 个应用`
            : "已导入到 magpie 供应商池（已自动联动余额与请求头）",
        );
      }
      await Promise.all([
        refreshRecords(),
        st.keysLoaded ? loadKeys() : Promise.resolve(),
        typeof loadProviders === "function" ? loadProviders() : Promise.resolve(),
      ]);
    } catch (e) {
      if (handleAuthExpired(e)) return;
      st.modalError = String(e?.message || e);
    } finally {
      st.submittingModal = false;
      render();
    }
  }

  // Site Add / Edit Modal
  function openSiteModal(site) {
    st.siteModalOpen = true;
    st.confirmDeleteSite = false;
    st.siteModalError = "";
    st.detectHint = "";
    if (site) {
      st.editingSiteId = site.id;
      st.siteURL = site.baseUrl || "";
      st.siteName = site.name || "";
      st.siteKind = site.kind || "new-api";
      st.siteQuotaUnit = String(site.quotaPerUnit || 500000);
      st.siteAuthHeader = site.authHeader || "";
      st.siteAuthUserId = site.authUserId || "";
      st.siteRechargeURL = site.rechargeUrl || "";
      st.siteCheckin = !!site.checkinSupported;
      st.sitePinned = !!site.pinned;
      st.siteAutoCheckin = !!site.autoCheckin;
    } else {
      st.editingSiteId = "";
      st.siteURL = "";
      st.siteName = "";
      st.siteKind = "new-api";
      st.siteQuotaUnit = "500000";
      st.siteAuthHeader = "";
      st.siteAuthUserId = "";
      st.siteRechargeURL = "";
      st.siteCheckin = false;
      st.sitePinned = false;
      st.siteAutoCheckin = false;
    }
    render();
  }

  async function detectSite() {
    const raw = st.siteURL.trim();
    if (!raw || st.detectingSite) return;
    st.detectingSite = true;
    st.siteModalError = "";
    st.detectHint = "";
    render();
    try {
      const res = await api("relays/detect", { url: raw });
      st.siteURL = res.baseUrl || raw;
      if (res.kind && res.kind !== "unknown") {
        st.siteKind = res.kind;
        if (!st.siteName && res.systemName) st.siteName = res.systemName;
        if (res.quotaPerUnit) st.siteQuotaUnit = String(res.quotaPerUnit);
        if (res.authHeader) st.siteAuthHeader = res.authHeader;
        if (res.rechargeUrl) st.siteRechargeURL = res.rechargeUrl;
        st.siteCheckin = !!res.checkinSupported;
        st.detectHint = `已识别为 ${res.kindLabel}（来源：${res.detectedBy}，额度单位 ${res.quotaPerUnit}）`;
      } else {
        st.detectHint = "未能自动确认面板类型，请手动选择";
      }
    } catch (e) {
      st.siteModalError = String(e?.message || e);
    } finally {
      st.detectingSite = false;
      render();
    }
  }

  async function saveSiteForm() {
    if (st.savingSite) return;
    if (!st.siteURL.trim()) {
      st.siteModalError = "请输入站点地址";
      render();
      return;
    }
    st.savingSite = true;
    st.siteModalError = "";
    render();
    try {
      const res = await api("relays/sites/save", {
        id: st.editingSiteId,
        name: st.siteName.trim(),
        baseUrl: st.siteURL.trim(),
        kind: st.siteKind,
        quotaPerUnit: parseInt(st.siteQuotaUnit, 10) || 500000,
        authHeader: st.siteAuthHeader.trim(),
        authUserId: st.siteAuthUserId.trim(),
        rechargeUrl: st.siteRechargeURL.trim(),
        checkinSupported: st.siteCheckin,
        pinned: st.sitePinned,
        autoCheckin: st.siteAutoCheckin,
      });
      st.sites = res?.sites || st.sites;
      const saved = res?.site;
      st.siteModalOpen = false;
      setToast("ok", `已保存站点 ${saved?.name || ""}`);
      if (saved?.id) {
        const changed = st.activeSiteId !== saved.id;
        st.activeSiteId = saved.id;
        try {
          localStorage.setItem("magpie-active-relay", saved.id);
        } catch {}
        if (changed) resetSiteViewState();
        render();
        await refreshProfile(false);
        if (st.loggedIn) await loadKeys();
      }
    } catch (e) {
      st.siteModalError = String(e?.message || e);
    } finally {
      st.savingSite = false;
      render();
    }
  }

  async function deleteSiteById(siteId, opts) {
    if (!siteId || st.deletingSiteId) return;
    const removeRecords = !!opts?.removeRecords;
    const removeProviders = !!opts?.removeProviders;
    st.deletingSiteId = siteId;
    st.savingSite = true;
    st.siteModalError = "";
    render();
    try {
      const targetName = st.sites.find((s) => s.id === siteId)?.name || "";
      const res = await api("relays/sites/delete", {
        id: siteId,
        removeRecords,
        removeProviders,
      });
      st.sites = res?.sites || [];
      st.siteModalOpen = false;
      st.deleteModalOpen = false;
      st.deleteModalSiteId = "";
      st.confirmDeleteSite = false;
      st.confirmDeleteSiteId = "";
      if (st.activeSiteId === siteId || !st.sites.some((s) => s.id === st.activeSiteId)) {
        st.activeSiteId = st.sites[0]?.id || "";
        try {
          if (st.activeSiteId) localStorage.setItem("magpie-active-relay", st.activeSiteId);
          else localStorage.removeItem("magpie-active-relay");
        } catch {}
        resetSiteViewState();
      }
      const extra = [];
      if (res?.deletedRecords) extra.push(`记录 ${res.deletedRecords} 条`);
      if (res?.deletedProviders) extra.push(`供应商 ${res.deletedProviders} 个`);
      setToast("ok", `已删除站点 ${targetName}${extra.length ? `（同步清理 ${extra.join("、")}）` : ""}`);
      render();
      const tasks = [refreshRecords()];
      if (st.activeSiteId) tasks.push(refreshProfile(false));
      if (st.sites.length) tasks.push(refreshOverview(false));
      else st.overview = null;
      await Promise.all(tasks);
    } catch (e) {
      if (st.siteModalOpen) st.siteModalError = String(e?.message || e);
      else setToast("err", String(e?.message || e));
    } finally {
      st.deletingSiteId = "";
      st.savingSite = false;
      render();
    }
  }

  function saveViewState(root) {
    const scrollTop = root.scrollTop;
    const active = document.activeElement;
    if (active && root.contains(active) && active.dataset?.relayFocus) {
      return {
        scrollTop,
        focusKey: active.dataset.relayFocus,
        selStart: typeof active.selectionStart === "number" ? active.selectionStart : null,
        selEnd: typeof active.selectionEnd === "number" ? active.selectionEnd : null,
      };
    }
    return { scrollTop, focusKey: "" };
  }

  function restoreViewState(root, saved) {
    if (!saved) return;
    root.scrollTop = saved.scrollTop;
    if (saved.focusKey) {
      const target = root.querySelector(`[data-relay-focus="${saved.focusKey}"]`);
      if (target) {
        target.focus({ preventScroll: true });
        if (saved.selStart !== null && typeof target.setSelectionRange === "function") {
          try {
            target.setSelectionRange(saved.selStart, saved.selEnd ?? saved.selStart);
          } catch {}
        }
      }
    }
  }

  function render() {
    const root = document.getElementById("view-relays");
    if (!root) return;
    const saved = saveViewState(root);
    root.replaceChildren();

    const wrap = el("div", "relay-wrap");
    const site = activeSite();

    // 0. Multi-site Overview Bar
    if (st.sites.length > 0) {
      const ov = el("div", "relay-overview");
      const stats = el("div", "relay-overview-stats");
      const loggedCnt = st.overview ? st.overview.loggedInCount : st.sites.filter((s) => s.loggedIn).length;
      stats.append(
        (() => {
          const s = el("span", "relay-stat");
          s.append(el("span", "", "站点"), el("strong", "", `${loggedCnt}/${st.sites.length}`));
          return s;
        })(),
      );
      if (st.overview) {
        stats.append(
          (() => {
            const s = el("span", "relay-stat");
            s.append(el("span", "", "总余额"), el("strong", "", `$${(st.overview.totalBalance || 0).toFixed(2)}`));
            return s;
          })(),
        );
        if (st.overview.checkinTotal > 0) {
          const allDone = st.overview.checkinDone >= st.overview.checkinTotal;
          stats.append(
            (() => {
              const s = el("span", "relay-stat");
              s.append(el("span", "", "签到"), el("strong", allDone ? "ok" : "", `${st.overview.checkinDone}/${st.overview.checkinTotal}`));
              return s;
            })(),
          );
        }
      }
      const ovActs = el("div", "relay-overview-actions");
      const refAllBtn = el("button", "text", st.loadingOverview ? "刷新中…" : "全部刷新");
      refAllBtn.type = "button";
      refAllBtn.disabled = st.loadingOverview;
      refAllBtn.onclick = () => void refreshOverview(true);

      const needCheckin = !!(st.overview && st.overview.checkinTotal > st.overview.checkinDone);
      const ciAllBtn = el("button", needCheckin ? "text primary" : "text", st.checkingInAll ? "签到中…" : "全部签到");
      ciAllBtn.type = "button";
      ciAllBtn.disabled = st.checkingInAll;
      ciAllBtn.onclick = () => void doCheckinAll(false);

      const ioBtn = el("button", "text", "导入 / 导出");
      ioBtn.type = "button";
      ioBtn.onclick = () => void openIOModal("export");

      ovActs.append(refAllBtn, ciAllBtn, ioBtn);
      ov.append(stats, ovActs);
      wrap.append(ov);
    }

    // 1. Site Switcher Bar
    const tabs = el("div", "relay-tabs");
    for (const s of st.sites) {
      const b = el("button", "relay-tab" + (site && s.id === site.id ? " on" : ""));
      b.type = "button";
      const dot = el("span", "relay-dot" + (s.loggedIn ? " on" : ""));
      const nm = el("span", "", s.name);
      const kl = el("span", "relay-tab-kind", s.kindLabel || s.kind);
      b.append(dot);
      if (s.pinned) b.append(el("span", "relay-pin", "★"));
      b.append(nm, kl);
      const ovItem = overviewForSite(s.id);
      if (ovItem && typeof ovItem.latencyMs === "number" && ovItem.latencyMs > 0) {
        const cls = ovItem.reachable === false ? "down" : ovItem.latencyMs < 500 ? "fast" : ovItem.latencyMs < 1500 ? "slow" : "";
        b.append(el("span", "relay-latency " + cls, ovItem.reachable === false ? "离线" : `${ovItem.latencyMs}ms`));
      }
      b.onclick = () => void selectSite(s.id);
      tabs.append(b);
    }
    const addSiteBtn = el("button", "text");
    addSiteBtn.type = "button";
    addSiteBtn.textContent = "＋ 添加站点";
    addSiteBtn.onclick = () => openSiteModal(null);
    tabs.append(addSiteBtn);
    if (!st.sites.length) {
      const impBtn = el("button", "text", "导入站点 JSON");
      impBtn.type = "button";
      impBtn.onclick = () => void openIOModal("import");
      tabs.append(impBtn);
    }
    wrap.append(tabs);

    if (!site) {
      const empty = el("div", "relay-empty");
      empty.textContent = "尚未配置任何中转站，点击上方「＋ 添加站点」开始。";
      wrap.append(empty);
      root.append(wrap);
      return;
    }

    // 2. Site Account Card
    const head = el("div", "relay-card");
    const left = el("div", "relay-head-info");
    const titleRow = el("div", "relay-title-row");
    const title = el("span", "relay-title", site.name);
    const kindBadge = el("span", "relay-badge", site.kindLabel || site.kind);
    const editSiteB = el("button", "text relay-inline-btn", "设置");
    editSiteB.type = "button";
    editSiteB.onclick = () => openSiteModal(site);
    titleRow.append(title, kindBadge, editSiteB);
    const delSiteB = el("button", "text danger relay-inline-btn", "删除");
    delSiteB.type = "button";
    delSiteB.onclick = () => openDeleteSiteModal(site.id);
    titleRow.append(delSiteB);
    const curOv = overviewForSite(site.id);
    if (curOv && typeof curOv.latencyMs === "number" && curOv.latencyMs > 0) {
      const cls = curOv.reachable === false ? "down" : curOv.latencyMs < 500 ? "fast" : curOv.latencyMs < 1500 ? "slow" : "";
      titleRow.append(el("span", "relay-latency " + cls, curOv.reachable === false ? "不可达" : `${curOv.latencyMs}ms`));
    }
    if (site.autoCheckin) titleRow.append(el("span", "relay-badge imported", "自动签到"));

    const urlLine = el("div", "relay-url", site.baseUrl);
    const sub = el("div", "relay-sub");
    if (st.loadingProfile && !st.profile) {
      sub.textContent = "正在读取账号状态…";
    } else if (st.loggedIn && st.profile) {
      const parts = [];
      if (st.profile.email || st.profile.username) {
        parts.push(st.profile.email || st.profile.username);
      }
      if (st.profile.userId) parts.push(`ID ${st.profile.userId}`);
      if (typeof st.profile.balance === "number") {
        parts.push("余额 $" + st.profile.balance.toFixed(2));
      }
      if (typeof st.profile.usedQuota === "number") {
        parts.push("已用 $" + st.profile.usedQuota.toFixed(2));
      }
      if (typeof st.profile.concurrency === "number") {
        parts.push("并发 " + st.profile.concurrency);
      }
      if (st.profile.group) parts.push("分组 " + st.profile.group);
      sub.textContent = parts.join(" · ") || "已登录";
    } else {
      sub.textContent = `未登录 ${site.name}`;
    }
    left.append(titleRow, urlLine, sub);
    if (st.loginError) {
      const errP = el("div", "relay-error-line", st.loginError);
      left.append(errP);
    }

    const actions = el("div", "relay-actions");
    if (st.loggedIn) {
      const readBtn = el("button", "text primary", st.loadingKeys ? "读取中…" : "读取 API Key");
      readBtn.disabled = st.loadingKeys;
      readBtn.onclick = () => void loadKeys();

      const newBtn = el("button", "text", "＋ 新建 Key");
      newBtn.onclick = () => void openCreateModal();

      const showCheckin =
        site.checkinSupported || st.profile?.checkin?.supported;
      if (showCheckin) {
        const done = !!st.profile?.checkin?.checkedIn;
        const ciBtn = el("button", "text", st.checkingIn ? "签到中…" : done ? "今日已签" : "签到");
        ciBtn.disabled = st.checkingIn || done;
        ciBtn.onclick = () => void doCheckin();
        actions.append(readBtn, newBtn, ciBtn);
      } else {
        actions.append(readBtn, newBtn);
      }

      const payBtn = el("button", "text", "充值");
      payBtn.onclick = () => void openRecharge();

      const refBtn = el("button", "text", "刷新");
      refBtn.onclick = () => {
        void refreshProfile(false);
        void refreshRecords();
      };

      const outBtn = el("button", "text", "退出");
      outBtn.onclick = () => void logout();

      actions.append(payBtn, refBtn, outBtn);
    } else {
      const loginBtn = el("button", "text primary", "网页登录");
      loginBtn.onclick = () => void openWebLogin();

      const confirmBtn = el("button", "text", "确认登录");
      confirmBtn.onclick = () => void confirmWebLogin();

      actions.append(loginBtn, confirmBtn);

      const tokBtn = el("button", "text", st.showTokenInput ? "收起粘贴登录" : "粘贴 Token / cURL");
      tokBtn.onclick = () => {
        st.showTokenInput = !st.showTokenInput;
        render();
      };
      actions.append(tokBtn);
    }
    head.append(left, actions);
    wrap.append(head);

    if (!st.loggedIn && st.showTokenInput) {
      const box = el("div", "relay-paste-box");
      const ta = el("textarea", "relay-textarea");
      ta.dataset.relayFocus = "token-input";
      ta.placeholder = isOneAPI(site)
        ? "支持粘贴：① 系统访问令牌（Access Token）  ② Cookie 字符串  ③ 浏览器 DevTools「复制为 cURL」命令（自动提取 Authorization / Cookie / User-ID）"
        : "支持粘贴：① access_token  ② Cookie 字符串  ③ 浏览器 DevTools「复制为 cURL」命令";
      ta.value = st.tokenInput;
      ta.oninput = (e) => {
        st.tokenInput = e.target.value;
        schedulePastePreview();
      };
      ta.onkeydown = (e) => {
        if ((e.metaKey || e.ctrlKey) && e.key === "Enter") void submitTokenLogin();
      };
      box.append(ta);

      const foot = el("div", "relay-paste-foot");
      const hint = el("span", st.pasteSummary ? "relay-paste-hint ok" : "relay-paste-hint", st.pasteSummary ? `已识别：${st.pasteSummary}` : "提示：Ctrl+Enter 可快速提交验证（仅保存在本机 0600 文件）");
      hint.dataset.relayPasteHint = "1";
      foot.append(hint);

      if (isOneAPI(site)) {
        const uidInp = el("input", "relay-input small");
        uidInp.dataset.relayFocus = "uid-input";
        uidInp.placeholder = "User ID（可选）";
        uidInp.value = st.userIdInput;
        uidInp.oninput = (e) => {
          st.userIdInput = e.target.value;
        };
        foot.append(uidInp);
      }
      const subBtn = el("button", "text primary", st.loggingInToken ? "验证中…" : "验证并登录");
      subBtn.disabled = st.loggingInToken;
      subBtn.onclick = () => void submitTokenLogin();
      foot.append(subBtn);
      box.append(foot);
      wrap.append(box);
    }

    if (st.keysError) {
      const eBox = el("div", "relay-error-box");
      const eText = el("span", "", st.keysError);
      const retry = el("button", "text", "重试");
      retry.onclick = () => void loadKeys();
      eBox.append(eText, retry);
      wrap.append(eBox);
    }

    // 3. API Keys Section
    if (st.keysLoaded) {
      const sec = el("div", "relay-section");
      const q = st.keySearch.trim().toLowerCase();
      const filteredKeys = st.keys.filter((item) => {
        if (st.keyStatusFilter !== "all" && (item.status || "").toLowerCase() !== st.keyStatusFilter) {
          return false;
        }
        if (q) {
          const hay = `${item.name || ""} ${item.key || ""} ${item.groupName || ""}`.toLowerCase();
          if (!hay.includes(q)) return false;
        }
        return true;
      });
      sec.append(
        el(
          "div",
          "relay-section-title",
          filteredKeys.length === st.keys.length
            ? `账号 API Key（${st.keys.length}）`
            : `账号 API Key（${filteredKeys.length} / ${st.keys.length}）`,
        ),
      );
      if (st.keys.length > 0) {
        const tb = el("div", "relay-key-toolbar");
        const sInp = el("input", "relay-input relay-key-search");
        sInp.type = "search";
        sInp.dataset.relayFocus = "key-search";
        sInp.placeholder = "搜索名称 / Key 前缀 / 分组…";
        sInp.value = st.keySearch;
        sInp.oninput = (e) => {
          st.keySearch = e.target.value;
          render();
        };
        const segs = el("div", "relay-filter-segs");
        for (const [id, lbl] of [
          ["all", "全部"],
          ["active", "有效"],
          ["disabled", "禁用"],
          ["expired", "过期"],
          ["exhausted", "耗尽"],
        ]) {
          const fb = el("button", "opt" + (st.keyStatusFilter === id ? " on" : ""), lbl);
          fb.type = "button";
          fb.onclick = () => {
            st.keyStatusFilter = id;
            render();
          };
          segs.append(fb);
        }
        tb.append(sInp, segs);
        sec.append(tb);
      }
      if (!st.keys.length) {
        sec.append(el("div", "relay-empty", "当前账号暂无 API Key。"));
      } else if (!filteredKeys.length) {
        sec.append(el("div", "relay-empty", "无符合筛选条件的 API Key。"));
      } else {
        filteredKeys.forEach((item, idx) => {
          const rowId = String(item.id ?? `${item.name}-${idx}`);
          const card = el("div", "relay-card");
          const info = el("div", "relay-item-info");

          if (st.renamingId === rowId && item.id !== undefined) {
            const rRow = el("div", "relay-rename-row");
            const rInp = el("input", "relay-input");
            rInp.dataset.relayFocus = `rename-${rowId}`;
            rInp.value = st.renameValue;
            rInp.oninput = (e) => {
              st.renameValue = e.target.value;
            };
            rInp.onkeydown = (e) => {
              if (e.key === "Enter") void submitRename(rowId, item.id);
              if (e.key === "Escape") {
                st.renamingId = "";
                render();
              }
            };
            const saveB = el("button", "text primary", st.savingRenameId === rowId ? "保存中…" : "保存");
            saveB.disabled = st.savingRenameId === rowId;
            saveB.onclick = () => void submitRename(rowId, item.id);
            const cancelB = el("button", "text", "取消");
            cancelB.onclick = () => {
              st.renamingId = "";
              render();
            };
            rRow.append(rInp, saveB, cancelB);
            info.append(rRow);
          } else {
            const top = el("div", "relay-item-top");
            top.append(el("span", "relay-item-name", item.name || "未命名 Key"));
            if (item.id !== undefined) {
              const editB = el("button", "text relay-inline-btn", "改名");
              editB.onclick = () => {
                st.renamingId = rowId;
                st.renameValue = item.name || "";
                st.confirmDeleteId = "";
                render();
                const inp = document.querySelector(`[data-relay-focus="rename-${rowId}"]`);
                inp?.focus();
                inp?.select?.();
              };
              top.append(editB);
            }
            if (item.groupName) top.append(el("span", "relay-badge", item.groupName));
            if (item.status) {
              const stCls = item.status === "active" ? "ok" : item.status === "disabled" || item.status === "expired" || item.status === "exhausted" ? "err" : "";
              top.append(el("span", "relay-badge " + stCls, item.status));
            }
            if (item.masked) top.append(el("span", "relay-badge warn", "已脱敏"));
            if (item.unlimitedQuota) {
              top.append(el("span", "relay-badge", "无限额度"));
            } else if (typeof item.remainQuota === "number") {
              top.append(el("span", "relay-badge", `余 $${item.remainQuota.toFixed(2)}`));
            }
            if (item.expiredTime && item.expiredTime > 0) {
              top.append(el("span", "relay-badge", `至 ${new Date(item.expiredTime * 1000).toLocaleDateString()}`));
            }
            const tRes = st.keyTestResults[rowId];
            if (tRes) {
              top.append(
                el(
                  "span",
                  tRes.ok ? "relay-badge ok" : "relay-badge err",
                  tRes.ok ? `通 · ${tRes.latencyMs}ms` : `不通${tRes.status ? ` (${tRes.status})` : ""}`,
                ),
              );
            }
            const refs = item.providers || [];
            if (refs.length) {
              const modelCount = refs.reduce((n, r) => n + (r.models?.length || 0), 0);
              const activeAgents = [...new Set(refs.flatMap((r) => r.activeAgents || []))];
              const impBadge = el("span", activeAgents.length ? "relay-badge ok" : "relay-badge imported");
              impBadge.textContent = activeAgents.length
                ? `已导入 · 绑定 ${activeAgents.join(", ")}`
                : modelCount
                  ? `已导入 · ${modelCount} 个模型`
                  : "已导入供应商";
              top.append(impBadge);
            }
            info.append(top);
          }

          const code = el("code", "relay-key-code", st.revealed[rowId] ? item.key : maskKey(item.key));
          info.append(code);

          const btns = el("div", "relay-row-actions");
          const busyReveal = st.revealingId === rowId;
          const eyeB = el("button", "text", busyReveal ? "读取中…" : st.revealed[rowId] ? "隐藏" : "显示");
          eyeB.disabled = busyReveal;
          eyeB.onclick = () => void toggleReveal(rowId, item);

          const copyB = el("button", "text", st.copiedId === rowId ? "已复制" : "复制");
          copyB.disabled = busyReveal;
          copyB.onclick = () => void copyKey(rowId, item);

          const testB = el("button", "text", st.testingKeyId === rowId ? "测活中…" : "测活");
          testB.disabled = busyReveal || !!st.testingKeyId;
          testB.onclick = () => void testKeyRow(rowId, item);

          const addProvB = el("button", "text", "添加到供应商");
          addProvB.disabled = busyReveal;
          addProvB.onclick = () => void openImportModal(rowId, item, "provider");

          const impB = el("button", "text primary", "导入应用");
          impB.disabled = busyReveal;
          impB.onclick = () => void openImportModal(rowId, item, "import");

          btns.append(eyeB, copyB, testB, addProvB, impB);

          if (item.id !== undefined) {
            const editFullB = el("button", "text", "编辑");
            editFullB.onclick = () => openKeyEditModal(item);
            btns.append(editFullB);
          }

          if ((item.providers || []).length) {
            const viewP = el("button", "text", "查看供应商");
            viewP.onclick = () => show("providers");
            btns.append(viewP);
          }

          if (item.id !== undefined) {
            if (st.confirmDeleteId === rowId) {
              const yesB = el("button", "text relay-danger-text", st.deletingId === rowId ? "删除中…" : "确认删除");
              yesB.disabled = st.deletingId === rowId;
              yesB.onclick = () => void submitDelete(rowId, item.id);
              const noB = el("button", "text", "取消");
              noB.onclick = () => {
                st.confirmDeleteId = "";
                render();
              };
              btns.append(yesB, noB);
            } else {
              const delB = el("button", "text", "删除");
              delB.onclick = () => {
                st.confirmDeleteId = rowId;
                render();
              };
              btns.append(delB);
            }
          }

          card.append(info, btns);
          sec.append(card);
        });
      }
      wrap.append(sec);
    }

    // 4. Added Records (Collapsible + Deletable)
    const recSec = el("div", "relay-section");
    const recHead = el("div", "row-head");
    const foldBtn = el("button", "fold");
    foldBtn.type = "button";
    foldBtn.setAttribute("aria-expanded", String(!st.recordsCollapsed));
    foldBtn.append(el("span", "label", "添加记录"), el("span", "note", `（${st.records.length}）`));
    foldBtn.onclick = () => {
      st.recordsCollapsed = !st.recordsCollapsed;
      render();
    };
    recHead.append(foldBtn);
    recSec.append(recHead);

    if (!st.recordsCollapsed) {
      if (!st.records.length) {
        recSec.append(el("div", "relay-empty", "暂无从中转站导入的供应商记录。"));
      } else {
        for (const r of st.records) {
          const rc = el("div", "relay-card");
          const rInfo = el("div", "relay-item-info");
          const rTop = el("div", "relay-item-top");
          rTop.append(el("span", "relay-item-name", r.providerName || r.providerId));
          if (r.siteName) rTop.append(el("span", "relay-badge imported", r.siteName));
          if (r.model) rTop.append(el("span", "relay-badge", r.model));
          const active = r.activeAgents || [];
          rTop.append(
            el(
              "span",
              active.length ? "relay-badge ok" : "relay-badge",
              active.length ? `已应用: ${active.join(", ")}` : "尚未绑定到 Agent",
            ),
          );
          rInfo.append(rTop);
          if (r.createdAt) {
            rInfo.append(el("div", "relay-item-meta", new Date(r.createdAt).toLocaleString()));
          }
          const rActs = el("div", "relay-row-actions");
          const goProv = el("button", "text", "在 Providers 查看");
          goProv.onclick = () => show("providers");
          const goAg = el("button", "text", "在 Agents 查看");
          goAg.onclick = () => show("agents");
          rActs.append(goProv, goAg);
          if (r.id) {
            if (st.confirmDeleteRecordId === r.id) {
              const yesR = el("button", "text relay-danger-text", st.deletingRecordId === r.id ? "删除中…" : "确认删除");
              yesR.disabled = st.deletingRecordId === r.id;
              yesR.onclick = () => void deleteRecord(r.id);
              const noR = el("button", "text", "取消");
              noR.onclick = () => {
                st.confirmDeleteRecordId = "";
                render();
              };
              rActs.append(yesR, noR);
            } else {
              const delR = el("button", "text", "删除");
              delR.onclick = () => {
                st.confirmDeleteRecordId = r.id;
                render();
              };
              rActs.append(delR);
            }
          }
          rc.append(rInfo, rActs);
          recSec.append(rc);
        }
      }
    }
    wrap.append(recSec);

    // 5. Import / Create Modal
    if (st.modalOpen) {
      wrap.append(buildImportModal(site));
    }

    // 6. Site Add / Edit Modal
    if (st.siteModalOpen) {
      wrap.append(buildSiteModal());
    }

    // 7. Key Edit Modal
    if (st.keyEditOpen) {
      wrap.append(buildKeyEditModal(site));
    }

    // 8. Delete Site Confirm Modal
    if (st.deleteModalOpen) {
      wrap.append(buildDeleteSiteModal());
    }

    // 9. Export / Import Sites Modal
    if (st.ioModalOpen) {
      wrap.append(buildIOModal());
    }

    root.append(wrap);
    restoreViewState(root, saved);
  }

  function buildImportModal(site) {
    const overlay = el("div", "relay-overlay");
    overlay.onclick = (e) => {
      if (e.target === overlay && !st.submittingModal) {
        st.modalOpen = false;
        render();
      }
    };
    const dlg = el("div", "relay-dialog");
    dlg.setAttribute("role", "dialog");
    dlg.setAttribute("aria-modal", "true");

    const head = el("div", "relay-dialog-head");
    head.append(
      el(
        "h2",
        "relay-dialog-title",
        st.modalMode === "create"
          ? `新建 Key 并导入（${site.name}）`
          : st.modalMode === "provider"
            ? `添加到供应商（${st.importItem?.name || ""}）`
            : `导入 API Key 到应用（${st.importItem?.name || ""}）`,
      ),
    );
    const closeX = el("button", "text relay-dialog-close", "✕");
    closeX.type = "button";
    closeX.disabled = st.submittingModal;
    closeX.onclick = () => {
      st.modalOpen = false;
      render();
    };
    head.append(closeX);
    dlg.append(head);

    const body = el("div", "relay-dialog-body");
    if (st.modalMode === "create") {
      const f = el("div", "relay-field");
      f.append(el("span", "label", "Key 名称（可选）"));
      const inp = el("input", "relay-input");
      inp.dataset.relayFocus = "create-key-name";
      inp.placeholder = st.selectedModel
        ? `默认：${site.name} ${st.selectedModel}`
        : "留空自动命名";
      inp.value = st.customKeyName;
      inp.oninput = (e) => {
        st.customKeyName = e.target.value;
      };
      f.append(inp);
      body.append(f);
    }

    if (st.loadingCatalog) {
      body.append(el("div", "relay-sub", "正在读取模型目录…"));
    } else if (st.catalog) {
      const platforms = [
        ...new Set(st.catalog.map((g) => (g.platform || "").trim().toLowerCase())),
      ].filter(Boolean);

      const pfWrap = el("div", "relay-field");
      const pfHead = el("div", "relay-field-head");
      pfHead.append(el("span", "label", "供应商协议"));
      const refCat = el("button", "text relay-inline-btn", "刷新目录");
      refCat.type = "button";
      refCat.onclick = () => void refreshModalCatalog();
      pfHead.append(refCat);

      const pfSegs = el("div", "segs relay-segs");
      for (const pf of platforms) {
        const b = el("button", "opt" + (pf === st.selectedPlatform ? " on" : ""), pf);
        b.type = "button";
        b.onclick = () => {
          st.selectedPlatform = pf;
          const matching = st.catalog.filter(
            (g) => (g.platform || "").trim().toLowerCase() === pf,
          );
          st.selectedGroupId = matching[0]?.id || 0;
          st.selectedModel = matching[0]?.models?.[0]?.name || "";
          st.groupQuery = "";
          st.modelQuery = "";
          render();
        };
        pfSegs.append(b);
      }
      pfWrap.append(pfHead, pfSegs);
      body.append(pfWrap);

      const matchingGroups = st.catalog.filter(
        (g) => (g.platform || "").trim().toLowerCase() === st.selectedPlatform,
      );
      const grid = el("div", "relay-grid");

      function makeListCol(titleText, placeholder, focusKey, initial, onInput) {
        const col = el("div", "relay-field");
        const lbl = el("span", "label", titleText);
        const box = el("div", "relay-list-box");
        const sRow = el("div", "relay-list-search");
        const inp = el("input", "sess-filter");
        inp.type = "search";
        inp.dataset.relayFocus = focusKey;
        inp.placeholder = placeholder;
        inp.value = initial;
        const listEl = el("div", "relay-list-scroll");
        inp.oninput = (e) => onInput(e.target.value, listEl);
        sRow.append(inp);
        box.append(sRow, listEl);
        col.append(lbl, box);
        return { col, listEl, lbl };
      }

      function makeRow(text, meta, on, onClick) {
        const btn = el("button", "relay-pick-row" + (on ? " on" : ""));
        btn.type = "button";
        btn.append(el("span", "relay-pick-text", text));
        if (meta) btn.append(el("span", "relay-pick-meta", meta));
        if (on) btn.append(el("span", "relay-pick-check", "✓"));
        btn.onclick = onClick;
        return btn;
      }

      function formatGroupMeta(g) {
        if (typeof g.ratio === "number" && g.ratio > 0) {
          return `×${Number(g.ratio.toFixed(3))}`;
        }
        return "";
      }

      function formatModelMeta(m) {
        if (m.quotaType === 1 && typeof m.modelPrice === "number") {
          return `$${Number(m.modelPrice.toFixed(4))}/次`;
        }
        if (typeof m.modelRatio === "number" && m.modelRatio > 0) {
          return `${Number(m.modelRatio.toFixed(3))}x`;
        }
        return "";
      }

      let modCol = null;
      const fillModels = (q, target) => {
        const grp = matchingGroups.find((g) => g.id === st.selectedGroupId);
        const all = grp?.models || [];
        const mq = q.trim().toLowerCase();
        const filtered = mq ? all.filter((m) => m.name.toLowerCase().includes(mq)) : all;
        target.replaceChildren();
        if (modCol) modCol.lbl.textContent = `模型（${all.length}）`;
        if (!filtered.length) {
          target.append(el("div", "relay-list-empty", "无匹配模型"));
          return;
        }
        for (const m of filtered) {
          target.append(
            makeRow(m.name, formatModelMeta(m), m.name === st.selectedModel, () => {
              st.selectedModel = m.name;
              st.modalTestResult = null;
              const nameInp = body.querySelector('[data-relay-focus="create-key-name"]');
              if (nameInp && !st.customKeyName) {
                nameInp.placeholder = `默认：${site.name} ${st.selectedModel}`;
              }
              fillModels(st.modelQuery, target);
            }),
          );
        }
      };

      const grpCol = makeListCol(
        `分组（${matchingGroups.length}）`,
        "筛选分组…",
        "group-query",
        st.groupQuery,
        (v, listEl) => {
          st.groupQuery = v;
          fillGroups(v, listEl);
        },
      );
      const fillGroups = (q, target) => {
        const gq = q.trim().toLowerCase();
        const filtered = gq
          ? matchingGroups.filter((g) => g.name.toLowerCase().includes(gq))
          : matchingGroups;
        target.replaceChildren();
        if (!filtered.length) {
          target.append(el("div", "relay-list-empty", "无匹配分组"));
          return;
        }
        for (const g of filtered) {
          target.append(
            makeRow(g.name, formatGroupMeta(g), g.id === st.selectedGroupId, () => {
              st.selectedGroupId = g.id;
              st.selectedModel = g.models?.[0]?.name || "";
              st.modelQuery = "";
              st.modalTestResult = null;
              fillGroups(st.groupQuery, target);
              if (modCol) {
                const mInp = modCol.col.querySelector("input");
                if (mInp) mInp.value = "";
                fillModels("", modCol.listEl);
              }
            }),
          );
        }
      };

      modCol = makeListCol("模型", "筛选模型…", "model-query", st.modelQuery, (v, listEl) => {
        st.modelQuery = v;
        fillModels(v, listEl);
      });
      fillGroups(st.groupQuery, grpCol.listEl);
      fillModels(st.modelQuery, modCol.listEl);
      grid.append(grpCol.col, modCol.col);
      body.append(grid);
    }

    if (st.modalMode !== "provider") {
      const agWrap = el("div", "relay-field");
      const cnt = Object.values(st.selectedAgents).filter(Boolean).length;
      const agLabel = el(
        "span",
        "label",
        cnt
          ? `同时应用到本地 Agent（已选 ${cnt} 个）`
          : "同时应用到本地 Agent（可选，将设为当前模型）",
      );
      const chips = el("div", "chips relay-agents-chips");
      for (const a of st.agents) {
        const c = el("button", "chip" + (st.selectedAgents[a.id] ? " on" : ""), a.name || a.id);
        c.type = "button";
        c.onclick = () => {
          const next = !st.selectedAgents[a.id];
          st.selectedAgents[a.id] = next;
          c.classList.toggle("on", next);
          const n = Object.values(st.selectedAgents).filter(Boolean).length;
          agLabel.textContent = n
            ? `同时应用到本地 Agent（已选 ${n} 个）`
            : "同时应用到本地 Agent（可选，将设为当前模型）";
        };
        chips.append(c);
      }
      agWrap.append(agLabel, chips);
      body.append(agWrap);
    }

    if (st.authMode === "cookie") {
      body.append(
        el(
          "div",
          "relay-note-box",
          "当前站点为纯 Cookie 会话，导入时将把 Cookie 写入对应供应商的 Headers[\"Cookie\"] 以支持余额查询（权限大于单 Key，请确认仅限本机使用）。",
        ),
      );
    }

    if (st.modalTestResult) {
      const tr = st.modalTestResult;
      body.append(
        el(
          "div",
          "relay-probe-bar " + (tr.ok ? "ok" : "err"),
          tr.ok ? `测活通过 · ${tr.latencyMs}ms · ${tr.message}` : `测活失败：${tr.message}`,
        ),
      );
    }

    if (st.modalError) body.append(el("div", "relay-dialog-error", st.modalError));
    dlg.append(body);

    const foot = el("div", "relay-dialog-foot");
    if (st.modalMode !== "create" && st.importItem) {
      const testBtn = el("button", "text", st.modalTesting ? "测活中…" : "测活当前模型");
      testBtn.type = "button";
      testBtn.disabled = st.modalTesting || st.submittingModal || st.loadingCatalog;
      testBtn.onclick = () => void testModalKey();
      foot.append(testBtn);
    }
    const right = el("div", "relay-dialog-foot-right");
    const cancelB = el("button", "text", "取消");
    cancelB.type = "button";
    cancelB.disabled = st.submittingModal;
    cancelB.onclick = () => {
      st.modalOpen = false;
      render();
    };
    const okB = el(
      "button",
      "text primary",
      st.submittingModal
        ? "处理中…"
        : st.modalMode === "provider"
          ? "确认添加到供应商"
          : "确认导入",
    );
    okB.type = "button";
    okB.disabled = st.submittingModal || st.loadingCatalog;
    okB.onclick = () => void submitModal();
    right.append(cancelB, okB);
    foot.append(right);
    dlg.append(foot);

    overlay.append(dlg);
    return overlay;
  }

  function buildSiteModal() {
    const isEdit = !!st.editingSiteId;
    const editingSite = st.sites.find((s) => s.id === st.editingSiteId);
    const overlay = el("div", "relay-overlay");
    overlay.onclick = (e) => {
      if (e.target === overlay && !st.savingSite) {
        st.siteModalOpen = false;
        render();
      }
    };
    const dlg = el("div", "relay-dialog narrow");
    dlg.setAttribute("role", "dialog");
    dlg.setAttribute("aria-modal", "true");

    const head = el("div", "relay-dialog-head");
    head.append(el("h2", "relay-dialog-title", isEdit ? `站点设置（${editingSite?.name || ""}）` : "添加中转站面板"));
    const closeX = el("button", "relay-dialog-close", "×");
    closeX.type = "button";
    closeX.setAttribute("aria-label", "关闭");
    closeX.onclick = () => {
      st.siteModalOpen = false;
      render();
    };
    head.append(closeX);
    dlg.append(head);

    const body = el("div", "relay-dialog-body");

    const urlField = el("div", "relay-field");
    urlField.append(el("span", "relay-field-label", "站点地址"));
    const urlRow = el("div", "relay-form-row");
    const urlInp = el("input", "relay-input");
    urlInp.dataset.relayFocus = "site-url";
    urlInp.placeholder = "例如 https://relay.example.com";
    urlInp.value = st.siteURL;
    urlInp.oninput = (e) => {
      st.siteURL = e.target.value;
    };
    urlInp.onkeydown = (e) => {
      if (e.key === "Enter") void detectSite();
    };
    const detBtn = el("button", "text action relay-detect-btn", st.detectingSite ? "识别中…" : "自动识别");
    detBtn.type = "button";
    detBtn.disabled = st.detectingSite;
    detBtn.onclick = () => void detectSite();
    urlRow.append(urlInp, detBtn);
    urlField.append(urlRow);
    if (st.detectHint) {
      urlField.append(el("div", st.detectHint.startsWith("已识别") ? "relay-hint ok" : "relay-hint", st.detectHint));
    }
    body.append(urlField);

    const kindField = el("div", "relay-field");
    kindField.append(el("span", "relay-field-label", "面板类型"));
    const kindSegs = el("div", "relay-kind-segs");
    for (const opt of KIND_OPTIONS) {
      const b = el("button", "opt" + (opt.id === st.siteKind ? " on" : ""), opt.label);
      b.type = "button";
      b.onclick = () => {
        st.siteKind = opt.id;
        render();
      };
      kindSegs.append(b);
    }
    kindField.append(kindSegs);
    body.append(kindField);

    const basicGrid = el("div", "relay-form-grid");
    const nameField = el("div", "relay-field");
    nameField.append(el("span", "relay-field-label", "显示名称"));
    const nameInp = el("input", "relay-input");
    nameInp.dataset.relayFocus = "site-name";
    nameInp.placeholder = "留空使用域名";
    nameInp.value = st.siteName;
    nameInp.oninput = (e) => {
      st.siteName = e.target.value;
    };
    nameField.append(nameInp);

    const rField = el("div", "relay-field");
    rField.append(el("span", "relay-field-label", "充值页面地址（可选）"));
    const rInp = el("input", "relay-input");
    rInp.dataset.relayFocus = "site-recharge";
    rInp.placeholder = "留空自动推断";
    rInp.value = st.siteRechargeURL;
    rInp.oninput = (e) => {
      st.siteRechargeURL = e.target.value;
    };
    rField.append(rInp);
    basicGrid.append(nameField, rField);
    body.append(basicGrid);

    if (st.siteKind !== "sub2api") {
      const adv = el("div", "relay-form-grid");
      const qField = el("div", "relay-field");
      qField.append(el("span", "relay-field-label", "Quota 单位（每 $1）"));
      const qInp = el("input", "relay-input");
      qInp.dataset.relayFocus = "site-quota";
      qInp.inputMode = "numeric";
      qInp.value = st.siteQuotaUnit;
      qInp.oninput = (e) => {
        st.siteQuotaUnit = e.target.value;
      };
      qField.append(qInp);

      const hField = el("div", "relay-field");
      hField.append(el("span", "relay-field-label", "用户 ID 请求头（可选）"));
      const hInp = el("input", "relay-input");
      hInp.dataset.relayFocus = "site-header";
      hInp.placeholder = st.siteKind === "veloera" ? "Veloera-User" : "New-Api-User";
      hInp.value = st.siteAuthHeader;
      hInp.oninput = (e) => {
        st.siteAuthHeader = e.target.value;
      };
      hField.append(hInp);
      adv.append(qField, hField);
      body.append(adv);
    }

    const toggleRow = el("div", "relay-toggles-row");
    const pinLbl = el("label", "relay-check-row");
    const pinChk = document.createElement("input");
    pinChk.type = "checkbox";
    pinChk.checked = st.sitePinned;
    pinChk.onchange = (e) => {
      st.sitePinned = e.target.checked;
    };
    pinLbl.append(pinChk, el("span", "", "置顶此站点"));

    const acLbl = el("label", "relay-check-row");
    const acChk = document.createElement("input");
    acChk.type = "checkbox";
    acChk.checked = st.siteAutoCheckin;
    acChk.onchange = (e) => {
      st.siteAutoCheckin = e.target.checked;
    };
    acLbl.append(acChk, el("span", "", "打开时每日自动签到"));
    toggleRow.append(pinLbl, acLbl);

    if (isEdit && st.sites.length > 1) {
      const idx = st.sites.findIndex((s) => s.id === st.editingSiteId);
      const orderRow = el("div", "relay-order-row");
      const upBtn = el("button", "text relay-inline-btn", "前移");
      upBtn.type = "button";
      upBtn.disabled = idx <= 0 || st.sites[idx].pinned !== st.sites[idx - 1].pinned;
      upBtn.onclick = () => void moveSiteOrder(st.editingSiteId, -1);
      const dnBtn = el("button", "text relay-inline-btn", "后移");
      dnBtn.type = "button";
      dnBtn.disabled = idx < 0 || idx >= st.sites.length - 1 || st.sites[idx].pinned !== st.sites[idx + 1].pinned;
      dnBtn.onclick = () => void moveSiteOrder(st.editingSiteId, 1);
      orderRow.append(upBtn, dnBtn);
      toggleRow.append(orderRow);
    }
    body.append(toggleRow);

    if (st.siteModalError) body.append(el("div", "relay-dialog-error", st.siteModalError));
    dlg.append(body);

    const foot = el("div", "relay-dialog-foot");
    if (isEdit) {
      const dBtn = el("button", "text danger relay-danger-text", "删除站点…");
      dBtn.type = "button";
      dBtn.onclick = () => {
        st.siteModalOpen = false;
        openDeleteSiteModal(st.editingSiteId);
      };
      foot.append(dBtn);
    }
    const right = el("div", "relay-dialog-foot-right");
    const cancelB = el("button", "text", "取消");
    cancelB.type = "button";
    cancelB.onclick = () => {
      st.siteModalOpen = false;
      render();
    };
    const saveB = el("button", "text primary", st.savingSite ? "保存中…" : "保存");
    saveB.type = "button";
    saveB.disabled = st.savingSite;
    saveB.onclick = () => void saveSiteForm();
    right.append(cancelB, saveB);
    foot.append(right);
    dlg.append(foot);

    overlay.append(dlg);
    return overlay;
  }

  function buildKeyEditModal(site) {
    const item = st.keyEditItem;
    const overlay = el("div", "relay-overlay");
    overlay.onclick = (e) => {
      if (e.target === overlay && !st.savingKeyEdit) {
        st.keyEditOpen = false;
        render();
      }
    };
    const dlg = el("div", "relay-dialog narrow");
    dlg.setAttribute("role", "dialog");
    dlg.setAttribute("aria-modal", "true");

    const head = el("div", "relay-dialog-head");
    head.append(el("h2", "relay-dialog-title", `编辑 API Key（${item?.name || ""}）`));
    const closeX = el("button", "relay-dialog-close", "×");
    closeX.type = "button";
    closeX.onclick = () => {
      st.keyEditOpen = false;
      render();
    };
    head.append(closeX);
    dlg.append(head);

    const body = el("div", "relay-dialog-body");
    const nField = el("div", "relay-field");
    nField.append(el("span", "relay-field-label", "名称"));
    const nInp = el("input", "relay-input");
    nInp.dataset.relayFocus = "key-edit-name";
    nInp.value = st.keyEditName;
    nInp.oninput = (e) => {
      st.keyEditName = e.target.value;
    };
    nField.append(nInp);
    body.append(nField);

    const stField = el("div", "relay-field");
    stField.append(el("span", "relay-field-label", "状态"));
    const stSegs = el("div", "relay-io-tabs");
    for (const [id, lbl] of [
      ["active", "启用"],
      ["disabled", "禁用"],
    ]) {
      const b = el("button", "opt" + (st.keyEditStatus === id ? " on" : ""), lbl);
      b.type = "button";
      b.onclick = () => {
        st.keyEditStatus = id;
        render();
      };
      stSegs.append(b);
    }
    stField.append(stSegs);
    body.append(stField);

    if (isOneAPI(site)) {
      const grid = el("div", "relay-form-grid");
      const qField = el("div", "relay-field");
      qField.append(el("span", "relay-field-label", "额度限制（USD）"));
      const unlimLbl = el("label", "relay-check-row");
      const unlimChk = document.createElement("input");
      unlimChk.type = "checkbox";
      unlimChk.checked = st.keyEditUnlimited;
      unlimChk.onchange = (e) => {
        st.keyEditUnlimited = e.target.checked;
        render();
      };
      unlimLbl.append(unlimChk, el("span", "", "无限额度"));
      qField.append(unlimLbl);
      if (!st.keyEditUnlimited) {
        const qInp = el("input", "relay-input");
        qInp.type = "number";
        qInp.step = "0.01";
        qInp.min = "0";
        qInp.placeholder = "例如 10.00";
        qInp.value = st.keyEditQuotaUSD;
        qInp.oninput = (e) => {
          st.keyEditQuotaUSD = e.target.value;
        };
        qField.append(qInp);
      }

      const eField = el("div", "relay-field");
      eField.append(el("span", "relay-field-label", "过期时间"));
      const nevLbl = el("label", "relay-check-row");
      const nevChk = document.createElement("input");
      nevChk.type = "checkbox";
      nevChk.checked = st.keyEditNeverExpire;
      nevChk.onchange = (e) => {
        st.keyEditNeverExpire = e.target.checked;
        render();
      };
      nevLbl.append(nevChk, el("span", "", "永不过期"));
      eField.append(nevLbl);
      if (!st.keyEditNeverExpire) {
        const dInp = el("input", "relay-input");
        dInp.type = "date";
        dInp.value = st.keyEditExpireDate;
        dInp.oninput = (e) => {
          st.keyEditExpireDate = e.target.value;
        };
        eField.append(dInp);
      }
      grid.append(qField, eField);
      body.append(grid);
    }

    if (st.keyEditError) body.append(el("div", "relay-dialog-error", st.keyEditError));
    dlg.append(body);

    const foot = el("div", "relay-dialog-foot");
    const right = el("div", "relay-dialog-foot-right");
    const cancelB = el("button", "text", "取消");
    cancelB.type = "button";
    cancelB.onclick = () => {
      st.keyEditOpen = false;
      render();
    };
    const saveB = el("button", "text primary", st.savingKeyEdit ? "保存中…" : "保存修改");
    saveB.type = "button";
    saveB.disabled = st.savingKeyEdit;
    saveB.onclick = () => void submitKeyEdit();
    right.append(cancelB, saveB);
    foot.append(right);
    dlg.append(foot);

    overlay.append(dlg);
    return overlay;
  }

  function buildDeleteSiteModal() {
    const target = st.sites.find((s) => s.id === st.deleteModalSiteId);
    const overlay = el("div", "relay-overlay");
    overlay.onclick = (e) => {
      if (e.target === overlay && !st.deletingSiteId) {
        st.deleteModalOpen = false;
        render();
      }
    };
    const dlg = el("div", "relay-dialog narrow");
    dlg.setAttribute("role", "dialog");
    dlg.setAttribute("aria-modal", "true");

    const head = el("div", "relay-dialog-head");
    head.append(el("h2", "relay-dialog-title", `删除站点「${target?.name || ""}」`));
    const closeX = el("button", "relay-dialog-close", "×");
    closeX.type = "button";
    closeX.onclick = () => {
      st.deleteModalOpen = false;
      render();
    };
    head.append(closeX);
    dlg.append(head);

    const body = el("div", "relay-dialog-body");
    body.append(el("div", "relay-note-box", `将删除站点配置与本机登录凭据（${target?.baseUrl || ""}）。默认保留已导入的供应商与添加记录：`));

    const rLbl = el("label", "relay-check-row");
    const rChk = document.createElement("input");
    rChk.type = "checkbox";
    rChk.checked = st.deleteRemoveRecords;
    rChk.onchange = (e) => {
      st.deleteRemoveRecords = e.target.checked;
    };
    rLbl.append(rChk, el("span", "", "同时删除该站点的「添加记录」"));

    const pLbl = el("label", "relay-check-row");
    const pChk = document.createElement("input");
    pChk.type = "checkbox";
    pChk.checked = st.deleteRemoveProviders;
    pChk.onchange = (e) => {
      st.deleteRemoveProviders = e.target.checked;
    };
    pLbl.append(pChk, el("span", "", "同时从 Providers 移除该站点关联的供应商"));

    body.append(rLbl, pLbl);
    dlg.append(body);

    const foot = el("div", "relay-dialog-foot");
    const right = el("div", "relay-dialog-foot-right");
    const cancelB = el("button", "text", "取消");
    cancelB.type = "button";
    cancelB.disabled = !!st.deletingSiteId;
    cancelB.onclick = () => {
      st.deleteModalOpen = false;
      render();
    };
    const delB = el("button", "text danger relay-danger-text", st.deletingSiteId ? "删除中…" : "确认删除");
    delB.type = "button";
    delB.disabled = !!st.deletingSiteId;
    delB.onclick = () =>
      void deleteSiteById(st.deleteModalSiteId, {
        removeRecords: st.deleteRemoveRecords,
        removeProviders: st.deleteRemoveProviders,
      });
    right.append(cancelB, delB);
    foot.append(right);
    dlg.append(foot);

    overlay.append(dlg);
    return overlay;
  }

  function buildIOModal() {
    const overlay = el("div", "relay-overlay");
    overlay.onclick = (e) => {
      if (e.target === overlay && !st.ioBusy) {
        st.ioModalOpen = false;
        render();
      }
    };
    const dlg = el("div", "relay-dialog narrow");
    dlg.setAttribute("role", "dialog");
    dlg.setAttribute("aria-modal", "true");

    const head = el("div", "relay-dialog-head");
    head.append(el("h2", "relay-dialog-title", "导入 / 导出站点配置"));
    const closeX = el("button", "relay-dialog-close", "×");
    closeX.type = "button";
    closeX.onclick = () => {
      st.ioModalOpen = false;
      render();
    };
    head.append(closeX);
    dlg.append(head);

    const body = el("div", "relay-dialog-body");
    const tabs = el("div", "relay-io-tabs");
    for (const [id, lbl] of [
      ["export", "导出配置"],
      ["import", "导入配置"],
    ]) {
      const b = el("button", "opt" + (st.ioTab === id ? " on" : ""), lbl);
      b.type = "button";
      b.onclick = () => {
        st.ioTab = id;
        st.ioError = "";
        st.ioResult = "";
        if (id === "export") void loadExportJSON();
        else render();
      };
      tabs.append(b);
    }
    body.append(tabs);

    body.append(el("div", "relay-note-box", "安全说明：导出的 JSON 仅包含站点地址、名称、类型、额度单位与开关，不包含任何 Token 或 Cookie 登录凭据。"));

    if (st.ioTab === "export") {
      const ta = el("textarea", "relay-textarea tall");
      ta.readOnly = true;
      ta.value = st.ioExportText || (st.ioBusy ? "正在生成…" : "");
      body.append(ta);
    } else {
      const fileInp = document.createElement("input");
      fileInp.type = "file";
      fileInp.accept = ".json,application/json";
      fileInp.onchange = async (e) => {
        const f = e.target.files?.[0];
        if (!f) return;
        st.ioImportText = await f.text();
        render();
      };
      body.append(fileInp);

      const ta = el("textarea", "relay-textarea tall");
      ta.dataset.relayFocus = "io-import-json";
      ta.placeholder = '粘贴导出的 JSON（包含 "sites": [...]）';
      ta.value = st.ioImportText;
      ta.oninput = (e) => {
        st.ioImportText = e.target.value;
      };
      body.append(ta);

      const owLbl = el("label", "relay-check-row");
      const owChk = document.createElement("input");
      owChk.type = "checkbox";
      owChk.checked = st.ioOverwrite;
      owChk.onchange = (e) => {
        st.ioOverwrite = e.target.checked;
      };
      owLbl.append(owChk, el("span", "", "覆盖已存在同址站点的元数据（名称、类型、开关等）"));
      body.append(owLbl);
    }

    if (st.ioResult) body.append(el("div", "relay-probe-bar ok", st.ioResult));
    if (st.ioError) body.append(el("div", "relay-dialog-error", st.ioError));
    dlg.append(body);

    const foot = el("div", "relay-dialog-foot");
    const right = el("div", "relay-dialog-foot-right");
    const closeB = el("button", "text", "关闭");
    closeB.type = "button";
    closeB.onclick = () => {
      st.ioModalOpen = false;
      render();
    };
    if (st.ioTab === "export") {
      const cpB = el("button", "text", "复制 JSON");
      cpB.type = "button";
      cpB.disabled = !st.ioExportText;
      cpB.onclick = async () => {
        try {
          await navigator.clipboard.writeText(st.ioExportText);
          setToast("ok", "已复制站点配置 JSON");
        } catch {
          setToast("err", "复制失败，请手动全选复制");
        }
      };
      const dlB = el("button", "text primary", "下载 .json");
      dlB.type = "button";
      dlB.disabled = !st.ioExportText;
      dlB.onclick = () => {
        const blob = new Blob([st.ioExportText], { type: "application/json" });
        const url = URL.createObjectURL(blob);
        const a = document.createElement("a");
        a.href = url;
        a.download = "magpie-relay-sites.json";
        a.click();
        setTimeout(() => URL.revokeObjectURL(url), 1000);
      };
      right.append(closeB, cpB, dlB);
    } else {
      const impB = el("button", "text primary", st.ioBusy ? "导入中…" : "开始导入");
      impB.type = "button";
      impB.disabled = st.ioBusy || !st.ioImportText.trim();
      impB.onclick = () => void submitSitesImport();
      right.append(closeB, impB);
    }
    foot.append(right);
    dlg.append(foot);

    overlay.append(dlg);
    return overlay;
  }

  window.relaysOpen = async function relaysOpen() {
    await loadSites(true);
    await Promise.all([refreshProfile(false), refreshRecords()]);
    if (st.loggedIn && !st.keysLoaded && !st.loadingKeys) {
      await loadKeys();
    }
    if (st.sites.length) {
      void refreshOverview(false);
      if (!st.autoCheckedOnce && st.sites.some((s) => s.autoCheckin && s.loggedIn)) {
        st.autoCheckedOnce = true;
        void doCheckinAll(true);
      }
    }
  };

  window.relayOnLogin = async function relayOnLogin(siteId) {
    stopLoginPoll();
    if (siteId && siteId !== st.activeSiteId) return;
    setToast("ok", `${activeSite()?.name || "中转站"} 登录成功`);
    await Promise.all([loadSites(true), refreshProfile(false), loadKeys(), refreshRecords()]);
  };

  window.relayOnLoginDiag = function relayOnLoginDiag(siteId, msg) {
    if (siteId && siteId !== st.activeSiteId) return;
    if (st.loggedIn) return;
    st.loginError = String(msg || "弹窗内暂未检测到已登录会话");
    render();
  };

  window.relayOnBalanceRefresh = async function relayOnBalanceRefresh(siteId) {
    if (siteId && siteId !== st.activeSiteId) return;
    if (!st.loggedIn) return;
    const prevBal = st.profile?.balance;
    await refreshProfile(true);
    const nextBal = st.profile?.balance;
    if (typeof nextBal === "number" && nextBal !== prevBal) {
      setToast("ok", `余额已更新：$${nextBal.toFixed(2)}`);
      render();
    }
  };

  document.addEventListener("keydown", (e) => {
    if (e.key !== "Escape") return;
    if (st.deleteModalOpen && !st.deletingSiteId) {
      st.deleteModalOpen = false;
      render();
    } else if (st.ioModalOpen && !st.ioBusy) {
      st.ioModalOpen = false;
      render();
    } else if (st.keyEditOpen && !st.savingKeyEdit) {
      st.keyEditOpen = false;
      render();
    } else if (st.siteModalOpen && !st.savingSite) {
      st.siteModalOpen = false;
      render();
    } else if (st.modalOpen && !st.submittingModal) {
      st.modalOpen = false;
      render();
    }
  });

  document.addEventListener("DOMContentLoaded", () => {
    const btn = document.getElementById("addFromRelays");
    if (btn) btn.onclick = () => show("relays");
  });
})();
