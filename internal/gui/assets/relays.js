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
    loggingInToken: false,

    keysLoaded: false,
    loadingKeys: false,
    keysError: "",
    keys: [],
    revealed: {},
    revealingId: "",
    copiedId: "",
    renamingId: "",
    renameValue: "",
    savingRenameId: "",
    confirmDeleteId: "",
    deletingId: "",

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
    detectingSite: false,
    detectHint: "",
    savingSite: false,
    siteModalError: "",
    confirmDeleteSite: false,
    confirmDeleteSiteId: "",
    deletingSiteId: "",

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
    st.userIdInput = activeSite()?.authUserId || "";
    st.keysLoaded = false;
    st.loadingKeys = false;
    st.keysError = "";
    st.keys = [];
    st.revealed = {};
    st.revealingId = "";
    st.renamingId = "";
    st.confirmDeleteId = "";
    st.confirmDeleteSiteId = "";
    st.catalog = null;
    st.modalOpen = false;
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

  async function submitTokenLogin() {
    const site = activeSite();
    const tok = st.tokenInput.trim();
    if (!site || !tok || st.loggingInToken) return;
    st.loggingInToken = true;
    st.loginError = "";
    render();
    try {
      const res = await api("relays/login/token", {
        siteId: site.id,
        token: tok,
        userId: st.userIdInput.trim(),
      });
      st.loggedIn = !!res?.loggedIn;
      st.authMode = res?.authMode || "";
      st.profile = res?.profile || null;
      st.tokenInput = "";
      st.showTokenInput = false;
      setToast("ok", `${site.name} 登录成功`);
      await Promise.all([loadSites(true), loadKeys()]);
    } catch (e) {
      st.loginError = String(e?.message || e);
    } finally {
      st.loggingInToken = false;
      render();
    }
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

  async function deleteSiteById(siteId) {
    if (!siteId || st.deletingSiteId) return;
    st.deletingSiteId = siteId;
    st.savingSite = true;
    st.siteModalError = "";
    render();
    try {
      const targetName = st.sites.find((s) => s.id === siteId)?.name || "";
      const res = await api("relays/sites/delete", { id: siteId });
      st.sites = res?.sites || [];
      st.siteModalOpen = false;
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
      setToast("ok", targetName ? `已删除站点 ${targetName}` : "已删除站点");
      render();
      if (st.activeSiteId) await refreshProfile(false);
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

    // 1. Site Switcher Bar
    const tabs = el("div", "relay-tabs");
    for (const s of st.sites) {
      const b = el("button", "relay-tab" + (site && s.id === site.id ? " on" : ""));
      b.type = "button";
      const dot = el("span", "relay-dot" + (s.loggedIn ? " on" : ""));
      const nm = el("span", "", s.name);
      const kl = el("span", "relay-tab-kind", s.kindLabel || s.kind);
      b.append(dot, nm, kl);
      b.onclick = () => void selectSite(s.id);
      tabs.append(b);
    }
    const addSiteBtn = el("button", "text");
    addSiteBtn.type = "button";
    addSiteBtn.textContent = "＋ 添加站点";
    addSiteBtn.onclick = () => openSiteModal(null);
    tabs.append(addSiteBtn);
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
    if (st.confirmDeleteSiteId === site.id) {
      const yesDelSite = el("button", "text relay-inline-btn relay-danger-text", st.deletingSiteId === site.id ? "删除中…" : "确认删除");
      yesDelSite.type = "button";
      yesDelSite.disabled = st.deletingSiteId === site.id;
      yesDelSite.onclick = () => void deleteSiteById(site.id);
      const noDelSite = el("button", "text relay-inline-btn", "取消");
      noDelSite.type = "button";
      noDelSite.onclick = () => {
        st.confirmDeleteSiteId = "";
        render();
      };
      titleRow.append(yesDelSite, noDelSite);
    } else {
      const delSiteB = el("button", "text danger relay-inline-btn", "删除");
      delSiteB.type = "button";
      delSiteB.onclick = () => {
        st.confirmDeleteSiteId = site.id;
        render();
      };
      titleRow.append(delSiteB);
    }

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

      const tokBtn = el("button", "text", st.showTokenInput ? "收起 Token" : "粘贴 Token");
      tokBtn.onclick = () => {
        st.showTokenInput = !st.showTokenInput;
        render();
      };
      actions.append(tokBtn);
    }
    head.append(left, actions);
    wrap.append(head);

    if (!st.loggedIn && st.showTokenInput) {
      const box = el("div", "relay-token-box");
      const inp = el("input", "relay-input");
      inp.type = "password";
      inp.dataset.relayFocus = "token-input";
      inp.placeholder = isOneAPI(site)
        ? "粘贴系统访问令牌（Access Token）"
        : "粘贴 access_token";
      inp.value = st.tokenInput;
      inp.oninput = (e) => {
        st.tokenInput = e.target.value;
      };
      inp.onkeydown = (e) => {
        if (e.key === "Enter") void submitTokenLogin();
      };
      box.append(inp);
      if (isOneAPI(site)) {
        const uidInp = el("input", "relay-input small");
        uidInp.dataset.relayFocus = "uid-input";
        uidInp.placeholder = "User ID（数字）";
        uidInp.value = st.userIdInput;
        uidInp.oninput = (e) => {
          st.userIdInput = e.target.value;
        };
        box.append(uidInp);
      }
      const subBtn = el("button", "text primary", st.loggingInToken ? "验证中…" : "确认登录");
      subBtn.disabled = st.loggingInToken;
      subBtn.onclick = () => void submitTokenLogin();
      box.append(subBtn);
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
      sec.append(el("div", "relay-section-title", `账号 API Key（${st.keys.length}）`));
      if (!st.keys.length) {
        sec.append(el("div", "relay-empty", "当前账号暂无 API Key。"));
      } else {
        st.keys.forEach((item, idx) => {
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
            if (item.status) top.append(el("span", "relay-badge", item.status));
            if (item.masked) top.append(el("span", "relay-badge warn", "已脱敏"));
            if (item.unlimitedQuota) {
              top.append(el("span", "relay-badge", "无限额度"));
            } else if (typeof item.remainQuota === "number") {
              top.append(el("span", "relay-badge", `余 $${item.remainQuota.toFixed(2)}`));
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

          const addProvB = el("button", "text", "添加到供应商");
          addProvB.disabled = busyReveal;
          addProvB.onclick = () => void openImportModal(rowId, item, "provider");

          const impB = el("button", "text primary", "导入应用");
          impB.disabled = busyReveal;
          impB.onclick = () => void openImportModal(rowId, item, "import");

          btns.append(eyeB, copyB, addProvB, impB);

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

      function makeRow(text, on, onClick) {
        const btn = el("button", "relay-pick-row" + (on ? " on" : ""));
        btn.type = "button";
        btn.append(el("span", "relay-pick-text", text));
        if (on) btn.append(el("span", "relay-pick-check", "✓"));
        btn.onclick = onClick;
        return btn;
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
            makeRow(m.name, m.name === st.selectedModel, () => {
              st.selectedModel = m.name;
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
            makeRow(g.name, g.id === st.selectedGroupId, () => {
              st.selectedGroupId = g.id;
              st.selectedModel = g.models?.[0]?.name || "";
              st.modelQuery = "";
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

    if (st.modalError) body.append(el("div", "relay-dialog-error", st.modalError));
    dlg.append(body);

    const foot = el("div", "relay-dialog-foot");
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

    if (st.siteModalError) body.append(el("div", "relay-dialog-error", st.siteModalError));
    dlg.append(body);

    const foot = el("div", "relay-dialog-foot");
    if (isEdit) {
      if (st.confirmDeleteSite) {
        const yDel = el("button", "text danger relay-danger-text", st.deletingSiteId === st.editingSiteId ? "删除中…" : "确认删除站点");
        yDel.type = "button";
        yDel.disabled = st.savingSite;
        yDel.onclick = () => void deleteSiteById(st.editingSiteId);
        const nDel = el("button", "text", "保留");
        nDel.type = "button";
        nDel.onclick = () => {
          st.confirmDeleteSite = false;
          render();
        };
        const delRow = el("div", "relay-row-actions");
        delRow.append(yDel, nDel);
        foot.append(delRow);
      } else {
        const dBtn = el("button", "text danger relay-danger-text", "删除站点");
        dBtn.type = "button";
        dBtn.onclick = () => {
          st.confirmDeleteSite = true;
          render();
        };
        foot.append(dBtn);
      }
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

  window.relaysOpen = async function relaysOpen() {
    await loadSites(true);
    await Promise.all([refreshProfile(false), refreshRecords()]);
    if (st.loggedIn && !st.keysLoaded && !st.loadingKeys) {
      await loadKeys();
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
    if (st.siteModalOpen && !st.savingSite) {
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
