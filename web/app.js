(() => {
  'use strict';

  const KIND_LABELS = {
    deployments: 'Deployments',
    deploymentconfigs: 'DeploymentConfigs',
    statefulsets: 'StatefulSets',
    daemonsets: 'DaemonSets',
    pods: 'Pods',
    secrets: 'Secrets',
    configmaps: 'ConfigMaps',
    routes: 'Routes',
    services: 'Services',
    events: 'Events',
  };

  const KIND_SINGULAR = {
    deployments: 'Deployment',
    deploymentconfigs: 'DeploymentConfig',
    statefulsets: 'StatefulSet',
    daemonsets: 'DaemonSet',
    pods: 'Pod',
    secrets: 'Secret',
    configmaps: 'ConfigMap',
    routes: 'Route',
    services: 'Service',
    events: 'Event',
  };

  const ALL_KINDS = Object.keys(KIND_LABELS);
  const PREFS_KEY = 'oc_lite_prefs_v1';
  let hasSavedNamespace = false;

  const state = {
    contexts: [],
    currentContext: '',
    loadedPaths: [],
    kubeconfigError: '',
    localOc: null,
    demoMode: false,

    namespaces: [],
    currentNamespace: '_all',
    isOpenShift: false,
    limitedNamespaceAccess: false,

    activeKind: 'deployments',
    items: [],
    supported: true,
    counts: {},
    warningCount: 0,

    filterText: '',
    statusFilter: 'all',
    page: 1,
    pageSize: 100,
    loading: false,
    autoRefreshSeconds: 15,
    refreshTimer: null,
    resourceAbort: null,
    countsAbort: null,
    filterTimer: null,

    tokenExpiredMessage: '',

    drawer: {
      open: false,
      mode: 'yaml', // yaml | logs | workload-logs | overview | secret | configmap
      kind: '',
      namespace: '',
      name: '',
      yamlText: '',
      yamlManagedFields: false,
      yamlSearch: '',
      yamlEditing: false,
      yamlDraft: '',
      secretData: null,
      secretRevealAll: false,
      secretRevealedKeys: new Set(),
      secretSearch: '',
      secretEditing: false,
      secretDraft: {},
      secretRemovedKeys: new Set(),
      configMapData: null,
      configMapSearch: '',
      configMapEditing: false,
      configMapDraft: {},
      podOverview: null,
      podMeta: null,
      logContainer: '',
      logTailLines: 200,
      logFollow: true,
      logPrevious: false,
      logTimestamps: true,
      logFilter: '',
      logPaused: false,
      logAutoScroll: true,
      logStatus: 'idle', // idle | streaming | paused | done | error
      logError: '',
      logs: [],
      pendingLogs: [],
      logPendingAppend: [],
      logEventSource: null,
      logRenderRAF: null,
      logFilterTimer: null,
      logSeq: 0,
      aggPods: [],
      aggSelectedPod: '',
      aggLogs: [],
      aggPendingLogs: [],
      aggPendingAppend: [],
    },

    pendingConfirm: null,
    pendingScale: null,
    pendingDiff: null,
    tokenModalTab: 'paste', // paste | manual
    theme: document.documentElement.getAttribute('data-theme') || 'light',
    cmdkItems: [],
    cmdkActiveIndex: 0,
    lastCompareResult: null,
  };

  // --- DOM Cache ---
  const el = {
    envBadge: document.getElementById('env-badge'),
    contextSelect: document.getElementById('context-select'),
    removeTokenCtxBtn: document.getElementById('remove-token-ctx-btn'),
    namespaceSelect: document.getElementById('namespace-select'),
    manualNsForm: document.getElementById('manual-ns-form'),
    manualNsInput: document.getElementById('manual-ns-input'),
    cmdkTriggerBtn: document.getElementById('cmdk-trigger-btn'),
    autoRefreshSelect: document.getElementById('auto-refresh-select'),
    refreshBtn: document.getElementById('refresh-btn'),
    reloadKubeconfigBtn: document.getElementById('reload-kubeconfig-btn'),
    themeToggleBtn: document.getElementById('theme-toggle-btn'),
    addTokenBtn: document.getElementById('add-token-btn'),

    sidebar: document.getElementById('sidebar'),
    sidebarBackdrop: document.getElementById('sidebar-backdrop'),
    sidebarToggleBtn: document.getElementById('sidebar-toggle-btn'),
    openCompareBtn: document.getElementById('open-compare-btn'),
    connectionDot: document.getElementById('connection-dot'),
    connectionStatusText: document.getElementById('connection-status-text'),
    metaServer: document.getElementById('meta-server'),
    metaSource: document.getElementById('meta-source'),

    compareBackdrop: document.getElementById('compare-modal-backdrop'),
    compareKindSelect: document.getElementById('compare-kind-select'),
    compareSwapBtn: document.getElementById('compare-swap-btn'),
    compareCloseBtn: document.getElementById('compare-close-btn'),
    compareLeftCtx: document.getElementById('compare-left-ctx'),
    compareLeftNs: document.getElementById('compare-left-ns'),
    compareLeftName: document.getElementById('compare-left-name'),
    compareRightCtx: document.getElementById('compare-right-ctx'),
    compareRightNs: document.getElementById('compare-right-ns'),
    compareRightName: document.getElementById('compare-right-name'),
    compareIgnoreNoise: document.getElementById('compare-ignore-noise'),
    compareIgnoreNs: document.getElementById('compare-ignore-ns'),
    compareRevealSecretsWrap: document.getElementById('compare-reveal-secrets-wrap'),
    compareRevealSecrets: document.getElementById('compare-reveal-secrets'),
    compareStats: document.getElementById('compare-stats'),
    compareCopyBtn: document.getElementById('compare-copy-btn'),
    compareRunBtn: document.getElementById('compare-run-btn'),
    compareErrorMsg: document.getElementById('compare-error-msg'),
    compareResultBody: document.getElementById('compare-result-body'),

    cmdkBackdrop: document.getElementById('cmdk-backdrop'),
    cmdkInput: document.getElementById('cmdk-input'),
    cmdkList: document.getElementById('cmdk-list'),

    alertBanner: document.getElementById('alert-banner'),
    alertBannerTitle: document.getElementById('alert-banner-title'),
    alertBannerMessage: document.getElementById('alert-banner-message'),
    bannerReloadBtn: document.getElementById('banner-reload-btn'),
    bannerTokenBtn: document.getElementById('banner-token-btn'),

    viewTitle: document.getElementById('view-title'),
    summaryStrip: document.getElementById('summary-strip'),
    statusFilterPills: document.getElementById('status-filter-pills'),
    resourceFilter: document.getElementById('resource-filter'),
    tableContainer: document.getElementById('table-container'),
    resourceThead: document.getElementById('resource-thead'),
    resourceTbody: document.getElementById('resource-tbody'),
    emptyState: document.getElementById('empty-state'),
    emptyTitle: document.getElementById('empty-title'),
    emptyDesc: document.getElementById('empty-desc'),
    emptyActions: document.getElementById('empty-actions'),
    tablePagination: document.getElementById('table-pagination'),
    paginationInfo: document.getElementById('pagination-info'),
    pageSizeSelect: document.getElementById('page-size-select'),
    pagePrevBtn: document.getElementById('page-prev-btn'),
    pageIndicator: document.getElementById('page-indicator'),
    pageNextBtn: document.getElementById('page-next-btn'),

    drawerBackdrop: document.getElementById('drawer-backdrop'),
    inspectorDrawer: document.getElementById('inspector-drawer'),
    drawerKindBadge: document.getElementById('drawer-kind-badge'),
    drawerNamespace: document.getElementById('drawer-namespace'),
    drawerTitle: document.getElementById('drawer-title'),
    drawerTabs: document.getElementById('drawer-tabs'),
    drawerExpandBtn: document.getElementById('drawer-expand-btn'),
    drawerCloseBtn: document.getElementById('drawer-close-btn'),
    drawerBody: document.getElementById('drawer-body'),

    confirmBackdrop: document.getElementById('confirm-modal-backdrop'),
    confirmTitle: document.getElementById('confirm-modal-title'),
    confirmDesc: document.getElementById('confirm-modal-desc'),
    confirmTargetName: document.getElementById('confirm-target-name'),
    confirmTargetNs: document.getElementById('confirm-target-ns'),
    confirmTargetOp: document.getElementById('confirm-target-op'),
    confirmCloseBtn: document.getElementById('confirm-close-btn'),
    confirmCancelBtn: document.getElementById('confirm-cancel-btn'),
    confirmSubmitBtn: document.getElementById('confirm-submit-btn'),

    scaleBackdrop: document.getElementById('scale-modal-backdrop'),
    scaleTargetName: document.getElementById('scale-target-name'),
    scaleTargetNs: document.getElementById('scale-target-ns'),
    scaleInput: document.getElementById('scale-replicas-input'),
    scaleDecBtn: document.getElementById('scale-dec-btn'),
    scaleIncBtn: document.getElementById('scale-inc-btn'),
    scaleSummaryText: document.getElementById('scale-summary-text'),
    scaleCloseBtn: document.getElementById('scale-close-btn'),
    scaleCancelBtn: document.getElementById('scale-cancel-btn'),
    scaleSubmitBtn: document.getElementById('scale-submit-btn'),

    tokenBackdrop: document.getElementById('token-modal-backdrop'),
    localOcImportBox: document.getElementById('local-oc-import-box'),
    localOcDetails: document.getElementById('local-oc-details'),
    importLocalOcBtn: document.getElementById('import-local-oc-btn'),
    tabPasteCmd: document.getElementById('tab-paste-cmd'),
    tabManualToken: document.getElementById('tab-manual-token'),
    panelPasteCmd: document.getElementById('panel-paste-cmd'),
    panelManualToken: document.getElementById('panel-manual-token'),
    tokenForm: document.getElementById('token-form'),
    ocSessionName: document.getElementById('oc-session-name'),
    ocLoginPaste: document.getElementById('oc-login-paste'),
    pastePreview: document.getElementById('paste-preview'),
    previewServer: document.getElementById('preview-server'),
    previewToken: document.getElementById('preview-token'),
    previewNs: document.getElementById('preview-ns'),
    ocManualServer: document.getElementById('oc-manual-server'),
    ocManualToken: document.getElementById('oc-manual-token'),
    ocManualNamespace: document.getElementById('oc-manual-namespace'),
    ocInsecureTls: document.getElementById('oc-insecure-tls'),
    tokenFormError: document.getElementById('token-form-error'),
    tokenCloseBtn: document.getElementById('token-close-btn'),
    tokenCancelBtn: document.getElementById('token-cancel-btn'),
    tokenSubmitBtn: document.getElementById('token-submit-btn'),

    diffBackdrop: document.getElementById('diff-modal-backdrop'),
    diffTitle: document.getElementById('diff-modal-title'),
    diffTargetLabel: document.getElementById('diff-target-label'),
    diffStats: document.getElementById('diff-stats'),
    diffSecretToggleWrap: document.getElementById('diff-secret-toggle-wrap'),
    diffSecretPlaintextChk: document.getElementById('diff-secret-plaintext-chk'),
    diffPreviewBody: document.getElementById('diff-preview-body'),
    diffErrorMsg: document.getElementById('diff-error-msg'),
    diffCloseBtn: document.getElementById('diff-close-btn'),
    diffCancelBtn: document.getElementById('diff-cancel-btn'),
    diffApplyBtn: document.getElementById('diff-apply-btn'),

    toastStack: document.getElementById('toast-stack'),
  };

  // --- Utilities ---
  function escapeHTML(str) {
    if (str === null || str === undefined) return '';
    return String(str)
      .replace(/&/g, '&amp;')
      .replace(/</g, '&lt;')
      .replace(/>/g, '&gt;')
      .replace(/"/g, '&quot;')
      .replace(/'/g, '&#39;');
  }

  function formatAge(isoTimestamp) {
    if (!isoTimestamp) return '—';
    const ts = Date.parse(isoTimestamp);
    if (Number.isNaN(ts)) return '—';
    const diffSec = Math.max(0, Math.floor((Date.now() - ts) / 1000));
    if (diffSec < 60) return `${diffSec}s`;
    const mins = Math.floor(diffSec / 60);
    if (mins < 60) return `${mins}m`;
    const hours = Math.floor(mins / 60);
    if (hours < 48) return `${hours}h`;
    const days = Math.floor(hours / 24);
    return `${days}d`;
  }

  function showToast(message, type = 'info') {
    const toast = document.createElement('div');
    toast.className = `toast ${type === 'error' ? 'toast-err' : type === 'ok' ? 'toast-ok' : ''}`;
    toast.innerHTML = `<span>${escapeHTML(message)}</span>`;
    el.toastStack.appendChild(toast);
    setTimeout(() => {
      toast.remove();
    }, 3600);
  }

  async function copyToClipboard(text, label = 'Copied to clipboard') {
    try {
      await navigator.clipboard.writeText(text);
      showToast(label, 'ok');
    } catch {
      const ta = document.createElement('textarea');
      ta.value = text;
      ta.style.position = 'fixed';
      ta.style.opacity = '0';
      document.body.appendChild(ta);
      ta.select();
      document.execCommand('copy');
      ta.remove();
      showToast(label, 'ok');
    }
  }

  function downloadFile(filename, content, mime = 'text/plain;charset=utf-8') {
    const blob = new Blob([content], { type: mime });
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = filename;
    document.body.appendChild(a);
    a.click();
    a.remove();
    URL.revokeObjectURL(url);
  }

  async function apiFetch(url, options = {}) {
    const resp = await fetch(url, options);
    let data = null;
    try {
      data = await resp.json();
    } catch {
      data = null;
    }
    if (!resp.ok) {
      const err = new Error((data && data.message) || `Request failed (${resp.status})`);
      err.status = resp.status;
      err.data = data;
      err.tokenExpired = resp.status === 401 || Boolean(data && data.tokenExpired);
      throw err;
    }
    return data;
  }

  function ctxParam() {
    return encodeURIComponent(state.currentContext || '');
  }

  function nsParam() {
    return encodeURIComponent(state.currentNamespace || '_all');
  }

  function setAlertBanner(visible, title = '', msg = '') {
    if (!visible) {
      state.tokenExpiredMessage = '';
      el.alertBanner.classList.add('hidden');
      return;
    }
    state.tokenExpiredMessage = title || 'Session expired';
    el.alertBannerTitle.textContent = title;
    el.alertBannerMessage.innerHTML = msg;
    el.alertBanner.classList.remove('hidden');
  }

  function handleAPIError(err) {
    if (err.tokenExpired) {
      setAlertBanner(
        true,
        'OpenShift Session Expired (401 Unauthorized)',
        'Your bearer token has expired or is invalid. Re-authenticate with <code>oc login</code> in your terminal and click <strong>Reload Config</strong>, or paste a fresh login command.'
      );
      return;
    }
    showToast(err.message || 'Cluster API error', 'error');
  }

  // --- Non-Secret UI Session Persistence ---
  function loadPrefs() {
    try {
      const raw = window.localStorage.getItem(PREFS_KEY);
      if (!raw) return {};
      const parsed = JSON.parse(raw);
      return parsed && typeof parsed === 'object' ? parsed : {};
    } catch {
      return {};
    }
  }

  function applyTheme(theme) {
    const resolved = theme === 'dark' ? 'dark' : 'light';
    state.theme = resolved;
    document.documentElement.setAttribute('data-theme', resolved);
  }

  function toggleTheme() {
    applyTheme(state.theme === 'dark' ? 'light' : 'dark');
    savePrefs();
  }

  function setConnectionState(mode, label) {
    if (!el.connectionDot || !el.connectionStatusText) return;
    el.connectionDot.classList.remove('is-syncing', 'is-error');
    if (mode === 'syncing') {
      el.connectionDot.classList.add('is-syncing');
    } else if (mode === 'error') {
      el.connectionDot.classList.add('is-error');
    }
    el.connectionStatusText.textContent = label || (mode === 'syncing' ? 'Syncing...' : mode === 'error' ? 'Disconnected' : 'Connected');
  }

  function savePrefs() {
    try {
      const prefs = {
        currentContext: state.currentContext || '',
        currentNamespace: state.currentNamespace || '_all',
        activeKind: state.activeKind || 'deployments',
        autoRefreshSeconds: state.autoRefreshSeconds,
        pageSize: state.pageSize,
        theme: state.theme || 'light',
      };
      window.localStorage.setItem(PREFS_KEY, JSON.stringify(prefs));
    } catch {
      // Ignore storage quota or private-mode errors
    }
  }

  function restorePrefs() {
    const prefs = loadPrefs();
    if (prefs.theme === 'dark' || prefs.theme === 'light') {
      applyTheme(prefs.theme);
    }
    if (typeof prefs.activeKind === 'string' && KIND_LABELS[prefs.activeKind]) {
      state.activeKind = prefs.activeKind;
      document.querySelectorAll('.nav-item[data-kind]').forEach((btn) => {
        btn.classList.toggle('active', btn.getAttribute('data-kind') === state.activeKind);
      });
    }
    if (typeof prefs.autoRefreshSeconds === 'number' && Number.isFinite(prefs.autoRefreshSeconds) && prefs.autoRefreshSeconds >= 0) {
      const val = String(prefs.autoRefreshSeconds);
      if (Array.from(el.autoRefreshSelect.options).some((opt) => opt.value === val)) {
        state.autoRefreshSeconds = prefs.autoRefreshSeconds;
        el.autoRefreshSelect.value = val;
      }
    }
    if (typeof prefs.pageSize === 'number' && Number.isFinite(prefs.pageSize) && prefs.pageSize > 0) {
      const val = String(prefs.pageSize);
      if (Array.from(el.pageSizeSelect.options).some((opt) => opt.value === val)) {
        state.pageSize = prefs.pageSize;
        el.pageSizeSelect.value = val;
      }
    }
    if (typeof prefs.currentContext === 'string' && prefs.currentContext) {
      state.currentContext = prefs.currentContext;
    }
    if (typeof prefs.currentNamespace === 'string' && prefs.currentNamespace) {
      state.currentNamespace = prefs.currentNamespace;
      hasSavedNamespace = true;
    }
  }

  // --- Initialization & Context Loading ---
  async function loadContexts(preferredContext = '') {
    try {
      const data = await apiFetch('/api/contexts');
      state.contexts = data.contexts || [];
      state.loadedPaths = data.loadedPaths || [];
      state.kubeconfigError = data.kubeconfigError || '';
      state.localOc = data.localOc || null;
      state.demoMode = Boolean(data.demoMode);

      const prevCtx = state.currentContext;
      if (preferredContext && state.contexts.some((c) => c.id === preferredContext)) {
        state.currentContext = preferredContext;
      } else if (state.currentContext && state.contexts.some((c) => c.id === state.currentContext)) {
        // Keep active / restored context
      } else {
        state.currentContext = data.currentContext || (state.contexts[0] ? state.contexts[0].id : '');
        if (state.currentContext !== prevCtx) {
          hasSavedNamespace = false;
        }
      }

      savePrefs();
      renderTopBar();
      renderLocalOCBox();

      if (!state.currentContext) {
        state.namespaces = [];
        state.items = [];
        renderNamespaces();
        renderView();
        return;
      }

      await loadNamespaces();
      await loadResources();
      refreshSidebarCounts();
    } catch (err) {
      showToast(err.message, 'error');
    }
  }

  function renderTopBar() {
    if (state.demoMode) {
      el.envBadge.textContent = 'DEMO';
      el.envBadge.classList.remove('hidden');
    } else if (state.isOpenShift) {
      el.envBadge.textContent = 'OpenShift';
      el.envBadge.classList.remove('hidden');
    } else {
      el.envBadge.classList.add('hidden');
    }

    el.contextSelect.innerHTML = '';
    if (state.contexts.length === 0) {
      const opt = document.createElement('option');
      opt.value = '';
      opt.textContent = 'No contexts loaded';
      el.contextSelect.appendChild(opt);
      el.contextSelect.disabled = true;
      el.metaServer.textContent = '—';
      el.metaSource.textContent = '—';
      el.removeTokenCtxBtn.classList.add('hidden');
      return;
    }

    el.contextSelect.disabled = false;
    state.contexts.forEach((c) => {
      const opt = document.createElement('option');
      opt.value = c.id;
      const srcTag = c.source === 'oc-token' ? ' [token]' : c.source === 'demo' ? ' [demo]' : '';
      opt.textContent = `${c.name}${srcTag}`;
      if (c.id === state.currentContext) opt.selected = true;
      el.contextSelect.appendChild(opt);
    });

    const active = state.contexts.find((c) => c.id === state.currentContext);
    if (active) {
      el.metaServer.textContent = active.server || '—';
      el.metaServer.title = active.server || '';
      el.metaSource.textContent = active.source;
      el.removeTokenCtxBtn.classList.toggle('hidden', active.source !== 'oc-token');
    }
  }

  async function loadNamespaces() {
    if (!state.currentContext) return;
    setAlertBanner(false);
    const activeCtx = state.contexts.find((c) => c.id === state.currentContext);

    try {
      const data = await apiFetch(`/api/namespaces?context=${ctxParam()}`);
      state.namespaces = data.items || [];
      state.isOpenShift = Boolean(data.isOpenShift);
      state.limitedNamespaceAccess = Boolean(data.limitedAccess);

      const defaultNS = activeCtx && activeCtx.defaultNamespace ? activeCtx.defaultNamespace : '';
      const validNames = new Set(state.namespaces.map((n) => n.name));
      if (state.currentNamespace === '_all' && hasSavedNamespace) {
        // Keep restored "All Projects" selection
      } else if (state.currentNamespace !== '_all' && (validNames.has(state.currentNamespace) || state.limitedNamespaceAccess)) {
        // Keep current / restored selection
      } else if (defaultNS && (validNames.has(defaultNS) || state.limitedNamespaceAccess)) {
        state.currentNamespace = defaultNS;
      } else if (state.namespaces.length > 0) {
        state.currentNamespace = state.namespaces[0].name;
      } else {
        state.currentNamespace = '_all';
      }
      hasSavedNamespace = false;

      savePrefs();
      renderTopBar();
      renderNamespaces();
    } catch (err) {
      handleAPIError(err);
      state.namespaces = [];
      renderNamespaces();
    }
  }

  function renderNamespaces() {
    el.namespaceSelect.innerHTML = '';

    const allOpt = document.createElement('option');
    allOpt.value = '_all';
    allOpt.textContent = state.isOpenShift ? 'All Projects' : 'All Namespaces';
    if (state.currentNamespace === '_all') allOpt.selected = true;
    el.namespaceSelect.appendChild(allOpt);

    state.namespaces.forEach((ns) => {
      const opt = document.createElement('option');
      opt.value = ns.name;
      opt.textContent = ns.displayName && ns.displayName !== ns.name ? `${ns.name} (${ns.displayName})` : ns.name;
      if (ns.name === state.currentNamespace) opt.selected = true;
      el.namespaceSelect.appendChild(opt);
    });

    if (state.currentNamespace !== '_all' && !state.namespaces.some((n) => n.name === state.currentNamespace)) {
      const customOpt = document.createElement('option');
      customOpt.value = state.currentNamespace;
      customOpt.textContent = state.currentNamespace;
      customOpt.selected = true;
      el.namespaceSelect.appendChild(customOpt);
    }

    el.manualNsForm.classList.toggle('hidden', !state.limitedNamespaceAccess);
  }

  function buildSearchIndex(kind, item) {
    const parts = [item.name || '', item.namespace || ''];
    switch (kind) {
      case 'pods':
        parts.push(item.status || '', item.phase || '', item.nodeName || '', item.podIP || '');
        if (item.containers) {
          for (let i = 0; i < item.containers.length; i++) {
            parts.push(item.containers[i].name || '', item.containers[i].image || '');
          }
        }
        break;
      case 'deployments':
      case 'deploymentconfigs':
      case 'statefulsets':
      case 'daemonsets':
        if (item.images) parts.push(item.images.join(' '));
        break;
      case 'secrets':
      case 'configmaps':
        parts.push(item.type || '');
        if (item.keys) parts.push(item.keys.join(' '));
        break;
      case 'routes':
        parts.push(item.host || '', item.path || '', item.targetService || '', item.tlsTermination || '');
        break;
      case 'services':
        parts.push(item.type || '', item.clusterIP || '', item.portsSummary || '');
        break;
      case 'events':
        parts.push(item.type || '', item.reason || '', item.involvedKind || '', item.involvedName || '', item.message || '');
        break;
    }
    return parts.join(' ').toLowerCase();
  }

  function renderTableSkeleton() {
    el.emptyState.classList.add('hidden');
    el.tableContainer.classList.remove('hidden');
    el.tablePagination.classList.add('hidden');
    const colCount = Math.max(4, el.resourceThead.querySelectorAll('th').length || 6);
    const widths = ['62%', '48%', '34%', '72%', '40%', '55%'];
    let rows = '';
    for (let r = 0; r < 6; r++) {
      let cells = '';
      for (let c = 0; c < colCount; c++) {
        const w = widths[(r + c) % widths.length];
        cells += `<td><span class="skeleton-bar" style="width:${w}"></span></td>`;
      }
      rows += `<tr class="skeleton-row">${cells}</tr>`;
    }
    el.resourceTbody.innerHTML = rows;
  }

  // --- Resource Loading ---
  async function loadResources(silent = false) {
    if (!state.currentContext) {
      setConnectionState('error', 'No Context');
      renderView();
      return;
    }

    if (state.resourceAbort) {
      state.resourceAbort.abort();
    }
    const controller = new AbortController();
    state.resourceAbort = controller;

    if (!silent) {
      state.loading = true;
      state.page = 1;
      el.refreshBtn.classList.add('is-loading');
      setConnectionState('syncing', 'Syncing...');
      renderTableSkeleton();
    }
    const targetKind = state.activeKind;
    try {
      const data = await apiFetch(
        `/api/resources/${encodeURIComponent(targetKind)}?context=${ctxParam()}&namespace=${nsParam()}`,
        { signal: controller.signal }
      );
      if (controller.signal.aborted) return;

      setAlertBanner(false);
      setConnectionState('ok', state.demoMode ? 'Demo Connected' : 'Connected');
      state.supported = data.supported !== false;
      const rawItems = data.items || [];
      for (let i = 0; i < rawItems.length; i++) {
        rawItems[i]._search = buildSearchIndex(targetKind, rawItems[i]);
      }
      state.items = rawItems;
      state.counts[targetKind] = rawItems.length;
      if (targetKind === 'events') {
        state.warningCount = rawItems.filter((e) => e.type === 'Warning').length;
      }
      updateSidebarBadges();
      renderView();
    } catch (err) {
      if (err.name === 'AbortError') return;
      if (err.tokenExpired) {
        setConnectionState('error', 'Session Expired');
        handleAPIError(err);
        state.items = [];
        renderView();
        return;
      }
      setConnectionState('error', 'Connection Issue');
      if (!silent) {
        handleAPIError(err);
      }
    } finally {
      if (state.resourceAbort === controller) {
        state.loading = false;
        el.refreshBtn.classList.remove('is-loading');
      }
    }
  }

  async function refreshSidebarCounts() {
    if (!state.currentContext) return;
    if (state.countsAbort) {
      state.countsAbort.abort();
    }

    // Avoid firing 9 cluster-wide full-list calls when viewing "All Projects" on large clusters.
    if (state.currentNamespace === '_all') {
      ALL_KINDS.forEach((k) => {
        if (k !== state.activeKind) delete state.counts[k];
      });
      updateSidebarBadges();
      return;
    }

    const controller = new AbortController();
    state.countsAbort = controller;

    const queue = ALL_KINDS.filter((k) => k !== state.activeKind);
    const worker = async () => {
      while (queue.length > 0 && !controller.signal.aborted) {
        const kind = queue.shift();
        try {
          const data = await apiFetch(
            `/api/resources/${encodeURIComponent(kind)}?context=${ctxParam()}&namespace=${nsParam()}`,
            { signal: controller.signal }
          );
          if (controller.signal.aborted) return;
          const items = data.items || [];
          state.counts[kind] = items.length;
          if (kind === 'events') {
            state.warningCount = items.filter((e) => e.type === 'Warning').length;
          }
          updateSidebarBadges();
        } catch {
          // Ignore background badge errors or aborts
        }
      }
    };

    // Run at most 2 concurrent background count requests to avoid API throttling.
    await Promise.all([worker(), worker()]);
  }

  function updateSidebarBadges() {
    document.querySelectorAll('[data-count-for]').forEach((badge) => {
      const kind = badge.getAttribute('data-count-for');
      const count = state.counts[kind];
      badge.textContent = count !== undefined ? String(count) : '—';
      if (kind === 'events' && state.warningCount > 0) {
        badge.classList.add('warn-count');
        badge.title = `${state.warningCount} warning event(s)`;
      } else {
        badge.classList.remove('warn-count');
        badge.title = '';
      }
    });
  }

  // --- Filtering & Rendering ---
  function getFilteredItems() {
    const q = state.filterText.trim().toLowerCase();
    return state.items.filter((item) => {
      if (state.activeKind === 'pods' && state.statusFilter !== 'all') {
        const healthy = item.status === 'Running' || item.status === 'Completed' || item.status === 'Succeeded';
        if (state.statusFilter === 'running' && !healthy) return false;
        if (state.statusFilter === 'issue' && healthy) return false;
      }
      if (state.activeKind === 'events' && state.statusFilter !== 'all') {
        if (state.statusFilter === 'warning' && item.type !== 'Warning') return false;
        if (state.statusFilter === 'normal' && item.type !== 'Normal') return false;
      }

      if (!q) return true;
      return (item._search || '').includes(q);
    });
  }

  function renderView() {
    el.viewTitle.textContent = KIND_LABELS[state.activeKind] || state.activeKind;
    renderFilterPills();
    renderSummaryStrip();

    if (state.contexts.length === 0) {
      el.tableContainer.classList.add('hidden');
      el.tablePagination.classList.add('hidden');
      el.emptyState.classList.remove('hidden');
      el.emptyTitle.textContent = 'No Kubernetes or OpenShift cluster connected';
      el.emptyDesc.textContent =
        'Run `oc login` in your terminal and click Reload Config, or paste an `oc login --token=... --server=...` command directly.';
      el.emptyActions.innerHTML = `
        <button class="btn btn-secondary" type="button" id="empty-reload-btn">Reload Local Kubeconfig</button>
        <button class="btn btn-primary" type="button" id="empty-token-btn">+ Connect with OC Token</button>
      `;
      document.getElementById('empty-reload-btn').addEventListener('click', handleReloadConfig);
      document.getElementById('empty-token-btn').addEventListener('click', openTokenModal);
      return;
    }

    if (!state.supported) {
      el.tableContainer.classList.add('hidden');
      el.tablePagination.classList.add('hidden');
      el.emptyState.classList.remove('hidden');
      el.emptyTitle.textContent = `${KIND_LABELS[state.activeKind]} not available on this cluster`;
      el.emptyDesc.textContent = 'This resource group is specific to OpenShift clusters and is not registered on this API server.';
      el.emptyActions.innerHTML = '';
      return;
    }

    const filtered = getFilteredItems();
    if (filtered.length === 0) {
      el.tableContainer.classList.add('hidden');
      el.tablePagination.classList.add('hidden');
      el.emptyState.classList.remove('hidden');
      el.emptyTitle.textContent = state.items.length === 0
        ? `No ${KIND_LABELS[state.activeKind]} in this scope`
        : 'No matching resources';
      el.emptyDesc.textContent = state.items.length === 0
        ? 'Try switching to All Projects / Namespaces or another cluster context.'
        : 'Clear or adjust your search filter to see resources.';
      el.emptyActions.innerHTML = state.filterText || state.statusFilter !== 'all'
        ? `<button class="btn btn-secondary btn-sm" type="button" id="clear-filters-btn">Clear Filters</button>`
        : '';
      const clearBtn = document.getElementById('clear-filters-btn');
      if (clearBtn) {
        clearBtn.addEventListener('click', () => {
          state.filterText = '';
          state.statusFilter = 'all';
          state.page = 1;
          el.resourceFilter.value = '';
          renderView();
        });
      }
      return;
    }

    el.emptyState.classList.add('hidden');
    el.tableContainer.classList.remove('hidden');

    const total = filtered.length;
    const totalPages = Math.max(1, Math.ceil(total / state.pageSize));
    if (state.page > totalPages) state.page = totalPages;
    if (state.page < 1) state.page = 1;

    const startIdx = (state.page - 1) * state.pageSize;
    const endIdx = Math.min(total, startIdx + state.pageSize);
    const pageItems = total > state.pageSize ? filtered.slice(startIdx, endIdx) : filtered;

    renderTable(pageItems);

    if (total > state.pageSize) {
      el.tablePagination.classList.remove('hidden');
      el.paginationInfo.textContent = `Showing ${startIdx + 1}–${endIdx} of ${total.toLocaleString()}`;
      el.pageIndicator.textContent = `${state.page} / ${totalPages}`;
      el.pagePrevBtn.disabled = state.page <= 1;
      el.pageNextBtn.disabled = state.page >= totalPages;
    } else {
      el.tablePagination.classList.add('hidden');
    }
  }

  function renderFilterPills() {
    if (state.activeKind === 'pods') {
      el.statusFilterPills.classList.remove('hidden');
      el.statusFilterPills.innerHTML = [
        { key: 'all', label: 'All' },
        { key: 'running', label: 'Running' },
        { key: 'issue', label: 'Issues' },
      ]
        .map(
          (p) =>
            `<button type="button" class="filter-pill ${state.statusFilter === p.key ? 'active' : ''}" data-status-pill="${p.key}">${p.label}</button>`
        )
        .join('');
    } else if (state.activeKind === 'events') {
      el.statusFilterPills.classList.remove('hidden');
      el.statusFilterPills.innerHTML = [
        { key: 'all', label: 'All' },
        { key: 'warning', label: 'Warning' },
        { key: 'normal', label: 'Normal' },
      ]
        .map(
          (p) =>
            `<button type="button" class="filter-pill ${state.statusFilter === p.key ? 'active' : ''}" data-status-pill="${p.key}">${p.label}</button>`
        )
        .join('');
    } else {
      el.statusFilterPills.classList.add('hidden');
      el.statusFilterPills.innerHTML = '';
    }

    el.statusFilterPills.querySelectorAll('[data-status-pill]').forEach((btn) => {
      btn.addEventListener('click', () => {
        state.statusFilter = btn.getAttribute('data-status-pill');
        renderView();
      });
    });
  }

  function renderSummaryStrip() {
    if (state.contexts.length === 0) {
      el.summaryStrip.innerHTML = '';
      return;
    }
    const items = state.items;
    const nsLabel = state.currentNamespace === '_all'
      ? (state.isOpenShift ? 'All Projects' : 'All Namespaces')
      : state.currentNamespace;

    let chips = `<span class="summary-chip">${items.length} ${KIND_LABELS[state.activeKind]} in <strong class="mono">${escapeHTML(nsLabel)}</strong></span>`;

    if (state.activeKind === 'pods') {
      const running = items.filter((p) => p.status === 'Running').length;
      const issues = items.filter((p) => p.status !== 'Running' && p.status !== 'Completed' && p.status !== 'Succeeded').length;
      chips += `<button type="button" class="summary-chip clickable" data-quick-status="running"><span class="badge badge-ok"><span class="status-dot"></span>${running} Running</span></button>`;
      if (issues > 0) {
        chips += `<button type="button" class="summary-chip clickable" data-quick-status="issue"><span class="badge badge-err"><span class="status-dot"></span>${issues} Needs Attention</span></button>`;
      }
    } else if (['deployments', 'deploymentconfigs', 'statefulsets', 'daemonsets'].includes(state.activeKind)) {
      const readySum = items.reduce((acc, d) => acc + (d.readyReplicas || 0), 0);
      const desiredSum = items.reduce((acc, d) => acc + (d.desiredReplicas || 0), 0);
      const badgeCls = readySum === desiredSum ? 'badge-ok' : 'badge-warn';
      chips += `<span class="summary-chip"><span class="badge ${badgeCls}">${readySum}/${desiredSum} Ready Replicas</span></span>`;
    } else if (state.activeKind === 'events') {
      const warns = items.filter((e) => e.type === 'Warning').length;
      if (warns > 0) {
        chips += `<button type="button" class="summary-chip clickable" data-quick-status="warning"><span class="badge badge-warn">${warns} Warnings</span></button>`;
      }
    }

    el.summaryStrip.innerHTML = chips;
    el.summaryStrip.querySelectorAll('[data-quick-status]').forEach((btn) => {
      btn.addEventListener('click', () => {
        state.statusFilter = btn.getAttribute('data-quick-status');
        renderView();
      });
    });
  }

  function renderTable(items) {
    const showNS = state.currentNamespace === '_all';
    const nsCol = showNS ? '<th>Namespace</th>' : '';

    switch (state.activeKind) {
      case 'deployments':
      case 'deploymentconfigs':
      case 'statefulsets':
      case 'daemonsets': {
        const isDC = state.activeKind === 'deploymentconfigs';
        const isDS = state.activeKind === 'daemonsets';
        el.resourceThead.innerHTML = `<tr>
          <th>Name</th>${nsCol}
          <th>Ready</th>
          ${isDC ? '<th>Revision</th>' : ''}
          <th>Images</th>
          <th>Age</th>
          <th class="text-right">Actions</th>
        </tr>`;

        el.resourceTbody.innerHTML = items
          .map((d) => {
            const ready = d.readyReplicas || 0;
            const desired = d.desiredReplicas || 0;
            const badgeCls = desired === 0 ? 'badge-neutral' : ready >= desired ? 'badge-ok' : 'badge-warn';
            const subInfo = d.restartedAt ? `<span class="cell-sub">Restarted ${escapeHTML(formatAge(d.restartedAt))} ago</span>` : '';
            const imagesHtml = (d.images || [])
              .map((img) => `<span class="image-pill" title="${escapeHTML(img)}">${escapeHTML(img)}</span>`)
              .join(' ');
            const scaleBtn = isDS
              ? ''
              : `<button class="btn btn-secondary btn-xs" type="button" data-action="scale" data-kind="${escapeHTML(state.activeKind)}" data-ns="${escapeHTML(d.namespace)}" data-name="${escapeHTML(d.name)}" data-replicas="${desired}">Scale</button>`;

            return `<tr>
              <td><button class="clickable-name" type="button" data-action="workload-logs" data-kind="${escapeHTML(state.activeKind)}" data-ns="${escapeHTML(d.namespace)}" data-name="${escapeHTML(d.name)}">${escapeHTML(d.name)}</button>${subInfo}</td>
              ${showNS ? `<td class="mono">${escapeHTML(d.namespace)}</td>` : ''}
              <td><span class="badge ${badgeCls}">${ready}/${desired}</span></td>
              ${isDC ? `<td class="mono">#${d.latestVersion || 0}</td>` : ''}
              <td>${imagesHtml || '—'}</td>
              <td>${escapeHTML(formatAge(d.creationTimestamp))}</td>
              <td>
                <div class="row-actions">
                  <button class="btn btn-secondary btn-xs" type="button" data-action="workload-logs" data-kind="${escapeHTML(state.activeKind)}" data-ns="${escapeHTML(d.namespace)}" data-name="${escapeHTML(d.name)}">Logs</button>
                  <button class="btn btn-secondary btn-xs" type="button" data-action="restart" data-kind="${escapeHTML(state.activeKind)}" data-ns="${escapeHTML(d.namespace)}" data-name="${escapeHTML(d.name)}">Restart</button>
                  ${scaleBtn}
                  <button class="btn btn-ghost btn-xs" type="button" data-action="compare" data-kind="${escapeHTML(state.activeKind)}" data-ns="${escapeHTML(d.namespace)}" data-name="${escapeHTML(d.name)}">Compare</button>
                  <button class="btn btn-ghost btn-xs" type="button" data-action="yaml" data-kind="${escapeHTML(state.activeKind)}" data-ns="${escapeHTML(d.namespace)}" data-name="${escapeHTML(d.name)}">YAML</button>
                </div>
              </td>
            </tr>`;
          })
          .join('');
        break;
      }

      case 'pods': {
        el.resourceThead.innerHTML = `<tr>
          <th>Name</th>${nsCol}
          <th>Status</th>
          <th>Ready</th>
          <th>Restarts</th>
          <th>Node / IP</th>
          <th>Age</th>
          <th class="text-right">Actions</th>
        </tr>`;

        el.resourceTbody.innerHTML = items
          .map((p) => {
            const st = p.status || p.phase || 'Unknown';
            let badgeCls = 'badge-neutral';
            if (st === 'Running' || st === 'Completed' || st === 'Succeeded') {
              badgeCls = 'badge-ok';
            } else if (st === 'Pending' || st === 'ContainerCreating' || st === 'Terminating' || st.startsWith('Init:')) {
              badgeCls = 'badge-warn';
            } else {
              badgeCls = 'badge-err';
            }
            const restartCls = p.restartCount > 0 ? 'badge badge-warn' : '';
            const nodeText = p.nodeName ? `${p.nodeName}${p.podIP ? ' · ' + p.podIP : ''}` : 'Unscheduled';

            return `<tr>
              <td><button class="clickable-name" type="button" data-action="pod-overview" data-ns="${escapeHTML(p.namespace)}" data-name="${escapeHTML(p.name)}">${escapeHTML(p.name)}</button><span class="cell-sub">${(p.containers || []).map((c) => escapeHTML(c.name)).join(', ')}</span></td>
              ${showNS ? `<td class="mono">${escapeHTML(p.namespace)}</td>` : ''}
              <td><span class="badge ${badgeCls}"><span class="status-dot"></span>${escapeHTML(st)}</span></td>
              <td class="mono">${p.readyCount}/${p.totalCount}</td>
              <td>${p.restartCount > 0 ? `<span class="${restartCls}">${p.restartCount}</span>` : '0'}</td>
              <td class="mono">${escapeHTML(nodeText)}</td>
              <td>${escapeHTML(formatAge(p.creationTimestamp))}</td>
              <td>
                <div class="row-actions">
                  <button class="btn btn-secondary btn-xs" type="button" data-action="pod-overview" data-ns="${escapeHTML(p.namespace)}" data-name="${escapeHTML(p.name)}">Overview</button>
                  <button class="btn btn-secondary btn-xs" type="button" data-action="logs" data-ns="${escapeHTML(p.namespace)}" data-name="${escapeHTML(p.name)}">Logs</button>
                  <button class="btn btn-ghost btn-xs" type="button" data-action="yaml" data-kind="pods" data-ns="${escapeHTML(p.namespace)}" data-name="${escapeHTML(p.name)}">YAML</button>
                  <button class="btn btn-ghost btn-xs" type="button" data-action="delete-pod" data-ns="${escapeHTML(p.namespace)}" data-name="${escapeHTML(p.name)}">Delete</button>
                </div>
              </td>
            </tr>`;
          })
          .join('');
        break;
      }

      case 'secrets': {
        el.resourceThead.innerHTML = `<tr>
          <th>Name</th>${nsCol}
          <th>Type</th>
          <th>Keys</th>
          <th>Age</th>
          <th class="text-right">Actions</th>
        </tr>`;

        el.resourceTbody.innerHTML = items
          .map((s) => {
            const keyList = (s.keys || []).slice(0, 4).map(escapeHTML).join(', ') + (s.keyCount > 4 ? ` +${s.keyCount - 4}` : '');
            return `<tr>
              <td><span class="cell-name">${escapeHTML(s.name)}</span></td>
              ${showNS ? `<td class="mono">${escapeHTML(s.namespace)}</td>` : ''}
              <td><span class="badge badge-neutral mono">${escapeHTML(s.type)}</span></td>
              <td><strong>${s.keyCount}</strong> <span class="muted-text mono">${keyList ? `(${keyList})` : ''}</span></td>
              <td>${escapeHTML(formatAge(s.creationTimestamp))}</td>
              <td>
                <div class="row-actions">
                  <button class="btn btn-secondary btn-xs" type="button" data-action="secret" data-ns="${escapeHTML(s.namespace)}" data-name="${escapeHTML(s.name)}">View Secret</button>
                  <button class="btn btn-ghost btn-xs" type="button" data-action="compare" data-kind="secrets" data-ns="${escapeHTML(s.namespace)}" data-name="${escapeHTML(s.name)}">Compare</button>
                  <button class="btn btn-ghost btn-xs" type="button" data-action="yaml" data-kind="secrets" data-ns="${escapeHTML(s.namespace)}" data-name="${escapeHTML(s.name)}">YAML</button>
                </div>
              </td>
            </tr>`;
          })
          .join('');
        break;
      }

      case 'configmaps': {
        el.resourceThead.innerHTML = `<tr>
          <th>Name</th>${nsCol}
          <th>Keys</th>
          <th>Age</th>
          <th class="text-right">Actions</th>
        </tr>`;

        el.resourceTbody.innerHTML = items
          .map((cm) => {
            const keyList = (cm.keys || []).slice(0, 5).map(escapeHTML).join(', ') + (cm.keyCount > 5 ? ` +${cm.keyCount - 5}` : '');
            return `<tr>
              <td><span class="cell-name">${escapeHTML(cm.name)}</span></td>
              ${showNS ? `<td class="mono">${escapeHTML(cm.namespace)}</td>` : ''}
              <td><strong>${cm.keyCount}</strong> <span class="muted-text mono">${keyList ? `(${keyList})` : ''}</span></td>
              <td>${escapeHTML(formatAge(cm.creationTimestamp))}</td>
              <td>
                <div class="row-actions">
                  <button class="btn btn-secondary btn-xs" type="button" data-action="configmap" data-ns="${escapeHTML(cm.namespace)}" data-name="${escapeHTML(cm.name)}">Inspect</button>
                  <button class="btn btn-ghost btn-xs" type="button" data-action="compare" data-kind="configmaps" data-ns="${escapeHTML(cm.namespace)}" data-name="${escapeHTML(cm.name)}">Compare</button>
                  <button class="btn btn-ghost btn-xs" type="button" data-action="yaml" data-kind="configmaps" data-ns="${escapeHTML(cm.namespace)}" data-name="${escapeHTML(cm.name)}">YAML</button>
                </div>
              </td>
            </tr>`;
          })
          .join('');
        break;
      }

      case 'routes': {
        el.resourceThead.innerHTML = `<tr>
          <th>Name</th>${nsCol}
          <th>Host / Path</th>
          <th>Target Service</th>
          <th>TLS</th>
          <th>Age</th>
          <th class="text-right">Actions</th>
        </tr>`;

        el.resourceTbody.innerHTML = items
          .map((r) => {
            const scheme = r.tlsTermination ? 'https' : 'http';
            const fullUrl = r.host ? `${scheme}://${r.host}${r.path || ''}` : '';
            const tlsBadge = r.tlsTermination
              ? `<span class="badge badge-ok">${escapeHTML(r.tlsTermination)}</span>`
              : `<span class="badge badge-neutral">none</span>`;
            return `<tr>
              <td><span class="cell-name">${escapeHTML(r.name)}</span></td>
              ${showNS ? `<td class="mono">${escapeHTML(r.namespace)}</td>` : ''}
              <td>${fullUrl ? `<a class="route-link" href="${escapeHTML(fullUrl)}" target="_blank" rel="noopener noreferrer">${escapeHTML(r.host + (r.path || ''))}</a>` : '—'}</td>
              <td class="mono">${escapeHTML(r.targetService)}${r.targetPort ? ':' + escapeHTML(r.targetPort) : ''}</td>
              <td>${tlsBadge}</td>
              <td>${escapeHTML(formatAge(r.creationTimestamp))}</td>
              <td>
                <div class="row-actions">
                  <button class="btn btn-ghost btn-xs" type="button" data-action="yaml" data-kind="routes" data-ns="${escapeHTML(r.namespace)}" data-name="${escapeHTML(r.name)}">YAML</button>
                </div>
              </td>
            </tr>`;
          })
          .join('');
        break;
      }

      case 'services': {
        el.resourceThead.innerHTML = `<tr>
          <th>Name</th>${nsCol}
          <th>Type</th>
          <th>Cluster IP</th>
          <th>Ports</th>
          <th>Age</th>
          <th class="text-right">Actions</th>
        </tr>`;

        el.resourceTbody.innerHTML = items
          .map((s) => `<tr>
            <td><span class="cell-name">${escapeHTML(s.name)}</span></td>
            ${showNS ? `<td class="mono">${escapeHTML(s.namespace)}</td>` : ''}
            <td><span class="badge badge-neutral">${escapeHTML(s.type)}</span></td>
            <td class="mono">${escapeHTML(s.clusterIP || '—')}</td>
            <td class="mono">${escapeHTML(s.portsSummary || '—')}</td>
            <td>${escapeHTML(formatAge(s.creationTimestamp))}</td>
            <td>
              <div class="row-actions">
                <button class="btn btn-ghost btn-xs" type="button" data-action="yaml" data-kind="services" data-ns="${escapeHTML(s.namespace)}" data-name="${escapeHTML(s.name)}">YAML</button>
              </div>
            </td>
          </tr>`)
          .join('');
        break;
      }

      case 'events': {
        el.resourceThead.innerHTML = `<tr>
          <th>Type</th>${nsCol}
          <th>Reason</th>
          <th>Object</th>
          <th>Message</th>
          <th>Count</th>
          <th>Last Seen</th>
        </tr>`;

        el.resourceTbody.innerHTML = items
          .map((ev) => {
            const cls = ev.type === 'Warning' ? 'badge-warn' : 'badge-ok';
            return `<tr>
              <td><span class="badge ${cls}">${escapeHTML(ev.type)}</span></td>
              ${showNS ? `<td class="mono">${escapeHTML(ev.namespace)}</td>` : ''}
              <td class="mono"><strong>${escapeHTML(ev.reason)}</strong></td>
              <td class="mono">${escapeHTML(ev.involvedKind)}/${escapeHTML(ev.involvedName)}</td>
              <td>${escapeHTML(ev.message)}</td>
              <td>${ev.count}</td>
              <td>${escapeHTML(formatAge(ev.lastTimestamp || ev.creationTimestamp))}</td>
            </tr>`;
          })
          .join('');
        break;
      }
    }
  }

  // --- Drawer Logic ---
  function openDrawerBase(mode, kind, namespace, name) {
    closeLogStream();
    state.drawer.open = true;
    state.drawer.mode = mode;
    state.drawer.kind = kind;
    state.drawer.namespace = namespace;
    state.drawer.name = name;

    el.drawerKindBadge.textContent = (KIND_SINGULAR[kind] || kind).toUpperCase();
    el.drawerNamespace.textContent = namespace;
    el.drawerTitle.textContent = name;

    renderDrawerTabs();
    el.drawerBackdrop.classList.remove('hidden');
    el.inspectorDrawer.classList.remove('hidden');
  }

  function closeDrawer() {
    closeLogStream();
    state.drawer.open = false;
    state.drawer.yamlEditing = false;
    state.drawer.secretEditing = false;
    state.drawer.configMapEditing = false;
    el.drawerBackdrop.classList.add('hidden');
    el.inspectorDrawer.classList.add('hidden');
    el.drawerBody.innerHTML = '';
  }

  function isWorkloadKind(kind) {
    return ['deployments', 'deploymentconfigs', 'statefulsets', 'daemonsets'].includes(kind);
  }

  function renderDrawerTabs() {
    const { kind, mode } = state.drawer;
    const tabs = [];
    if (kind === 'pods') {
      tabs.push({ key: 'overview', label: 'Overview' });
      tabs.push({ key: 'logs', label: 'Pod Logs' });
      tabs.push({ key: 'yaml', label: 'Raw YAML' });
    } else if (isWorkloadKind(kind)) {
      tabs.push({ key: 'workload-logs', label: 'Aggregated Logs' });
      tabs.push({ key: 'yaml', label: 'YAML' });
    } else if (kind === 'secrets') {
      tabs.push({ key: 'secret', label: 'Decoded Secret' });
      tabs.push({ key: 'yaml', label: 'Raw YAML' });
    } else if (kind === 'configmaps') {
      tabs.push({ key: 'configmap', label: 'ConfigMap Data' });
      tabs.push({ key: 'yaml', label: 'Raw YAML' });
    } else {
      tabs.push({ key: 'yaml', label: 'YAML' });
    }

    el.drawerTabs.innerHTML = tabs
      .map(
        (t) =>
          `<button type="button" class="drawer-tab ${mode === t.key ? 'active' : ''}" data-drawer-tab="${t.key}">${t.label}</button>`
      )
      .join('');

    el.drawerTabs.querySelectorAll('[data-drawer-tab]').forEach((btn) => {
      btn.addEventListener('click', () => {
        const nextMode = btn.getAttribute('data-drawer-tab');
        if (nextMode === state.drawer.mode) return;
        const { kind: k, namespace: ns, name: n } = state.drawer;
        if (nextMode === 'yaml') openYAMLDrawer(k, ns, n);
        else if (nextMode === 'overview') openPodOverviewDrawer(ns, n);
        else if (nextMode === 'logs') openLogsDrawer(ns, n);
        else if (nextMode === 'workload-logs') openWorkloadLogsDrawer(k, ns, n);
        else if (nextMode === 'secret') openSecretDrawer(ns, n);
        else if (nextMode === 'configmap') openConfigMapDrawer(ns, n);
      });
    });
  }

  // --- Pod Overview / Describe ---
  async function openPodOverviewDrawer(namespace, name) {
    openDrawerBase('overview', 'pods', namespace, name);
    state.drawer.podOverview = null;
    el.drawerBody.innerHTML = `<div class="inspector-scroll"><p class="muted-text">Loading Pod overview &amp; events...</p></div>`;

    try {
      const data = await apiFetch(
        `/api/pods/${encodeURIComponent(namespace)}/${encodeURIComponent(name)}/overview?context=${ctxParam()}`
      );
      state.drawer.podOverview = data;
      renderPodOverview();
    } catch (err) {
      handleAPIError(err);
      el.drawerBody.innerHTML = `<div class="inspector-scroll"><p class="form-error">${escapeHTML(err.message)}</p></div>`;
    }
  }

  function renderPodOverview() {
    const ov = state.drawer.podOverview;
    if (!ov) return;

    const st = ov.status || ov.phase || 'Unknown';
    const stCls = st === 'Running' || st === 'Succeeded' || st === 'Completed'
      ? 'badge-ok'
      : st === 'Pending' || st === 'ContainerCreating' || st === 'Terminating'
      ? 'badge-warn'
      : 'badge-err';

    const ownersText = (ov.ownerReferences || []).map((o) => `${o.kind}/${o.name}`).join(', ') || '—';

    const conditionsHtml = (ov.conditions || []).length === 0
      ? '<span class="muted-text">No conditions reported.</span>'
      : ov.conditions
          .map((c) => {
            const cls = c.status === 'True' ? 'badge-ok' : 'badge-warn';
            const title = c.message || c.reason || '';
            return `<span class="badge ${cls}" title="${escapeHTML(title)}">${escapeHTML(c.type)}: ${escapeHTML(c.status)}</span>`;
          })
          .join('');

    const containersHtml = (ov.containers || [])
      .map((c) => {
        const cBadge = c.ready
          ? '<span class="badge badge-ok">Ready</span>'
          : `<span class="badge ${c.state === 'Waiting' ? 'badge-err' : 'badge-warn'}">${escapeHTML(c.stateReason || c.state)}</span>`;

        const crashHtml = c.lastStateReason || (c.exitCode !== undefined && c.exitCode !== null && c.exitCode !== 0)
          ? `<div class="crash-callout">
              <strong>Last Termination:</strong> ${escapeHTML(c.lastStateReason || c.stateReason || 'Terminated')}
              ${c.lastExitCode !== undefined && c.lastExitCode !== null ? `(Exit Code <code>${c.lastExitCode}</code>)` : ''}
              ${c.stateMessage ? ` · ${escapeHTML(c.stateMessage)}` : ''}
            </div>`
          : '';

        const refsHtml = (c.envFromRefs || []).length > 0
          ? `<div style="display:flex;flex-wrap:wrap;gap:6px;align-items:center;">
              <span class="meta-key">EnvFrom:</span>
              ${c.envFromRefs
                .map((r) => {
                  const targetKind = r.kind === 'Secret' ? 'secrets' : 'configmaps';
                  return `<button type="button" class="ref-link-btn" data-open-ref-kind="${targetKind}" data-open-ref-name="${escapeHTML(r.name)}">${escapeHTML(r.kind)}: ${escapeHTML(r.name)}</button>`;
                })
                .join('')}
            </div>`
          : '';

        const mountsHtml = (c.volumeMounts || []).length > 0
          ? `<div class="muted-text mono" style="font-size:11.5px;">Mounts: ${c.volumeMounts
              .map((m) => `${escapeHTML(m.mountPath)} (${escapeHTML(m.name)}${m.readOnly ? ', ro' : ''})`)
              .join(' · ')}</div>`
          : '';

        return `<div class="container-card">
          <div class="container-card-header">
            <div style="display:flex;align-items:center;gap:8px;flex-wrap:wrap;">
              <strong class="mono">${escapeHTML(c.name)}</strong>
              ${c.isInit ? '<span class="badge badge-neutral">Init</span>' : ''}
              ${cBadge}
              <span class="muted-text">Restarts: <strong>${c.restartCount}</strong></span>
            </div>
            <button type="button" class="btn btn-secondary btn-xs" data-ov-logs-container="${escapeHTML(c.name)}">View Logs</button>
          </div>
          <div class="container-card-body">
            <div><span class="meta-key">Image</span> <span class="image-pill" title="${escapeHTML(c.image)}">${escapeHTML(c.image)}</span></div>
            ${crashHtml}
            <div class="container-meta-grid">
              <div><span class="meta-key">CPU Req / Lim</span><div class="mono">${escapeHTML(c.cpuRequest || '—')} / ${escapeHTML(c.cpuLimit || '—')}</div></div>
              <div><span class="meta-key">Memory Req / Lim</span><div class="mono">${escapeHTML(c.memoryRequest || '—')} / ${escapeHTML(c.memoryLimit || '—')}</div></div>
              <div><span class="meta-key">Ports</span><div class="mono">${escapeHTML((c.ports || []).join(', ') || '—')}</div></div>
              <div><span class="meta-key">Probes</span><div class="mono" style="font-size:11.5px;">${escapeHTML([c.livenessProbe ? 'L: ' + c.livenessProbe : '', c.readinessProbe ? 'R: ' + c.readinessProbe : ''].filter(Boolean).join(' · ') || '—')}</div></div>
            </div>
            ${refsHtml}
            ${mountsHtml}
          </div>
        </div>`;
      })
      .join('');

    const volumesHtml = (ov.volumes || []).length === 0
      ? '<span class="muted-text">No volumes mounted.</span>'
      : `<div style="display:flex;flex-wrap:wrap;gap:6px;">${ov.volumes
          .map((v) => {
            if (v.refKind && v.refName) {
              return `<button type="button" class="ref-link-btn" data-open-ref-kind="${escapeHTML(v.refKind)}" data-open-ref-name="${escapeHTML(v.refName)}">${escapeHTML(v.name)} → ${escapeHTML(v.type)}: ${escapeHTML(v.source)}</button>`;
            }
            return `<span class="badge badge-neutral mono">${escapeHTML(v.name)} (${escapeHTML(v.type)}${v.source ? ': ' + escapeHTML(v.source) : ''})</span>`;
          })
          .join('')}</div>`;

    const eventsHtml = (ov.events || []).length === 0
      ? '<p class="muted-text" style="margin:0;">No recent events recorded for this Pod.</p>'
      : `<table class="resource-table" style="border:1px solid var(--border-default);border-radius:6px;overflow:hidden;">
          <thead><tr><th>Type</th><th>Reason</th><th>Message</th><th>Count</th><th>Age</th></tr></thead>
          <tbody>
            ${ov.events
              .map((ev) => `<tr>
                <td><span class="badge ${ev.type === 'Warning' ? 'badge-warn' : 'badge-ok'}">${escapeHTML(ev.type)}</span></td>
                <td class="mono"><strong>${escapeHTML(ev.reason)}</strong></td>
                <td>${escapeHTML(ev.message)}</td>
                <td>${ev.count}</td>
                <td>${escapeHTML(formatAge(ev.lastTimestamp || ev.creationTimestamp))}</td>
              </tr>`)
              .join('')}
          </tbody>
        </table>`;

    el.drawerBody.innerHTML = `
      <div class="inspector-scroll">
        <div class="overview-section">
          <h3 class="overview-section-title">Summary</h3>
          <div class="overview-grid">
            <div class="overview-kv"><span class="meta-key">Status</span><div class="overview-kv-val"><span class="badge ${stCls}">${escapeHTML(st)}</span></div></div>
            <div class="overview-kv"><span class="meta-key">Node</span><div class="overview-kv-val mono">${escapeHTML(ov.nodeName || 'Unscheduled')}</div></div>
            <div class="overview-kv"><span class="meta-key">Pod IP / Host IP</span><div class="overview-kv-val mono">${escapeHTML(ov.podIP || '—')} / ${escapeHTML(ov.hostIP || '—')}</div></div>
            <div class="overview-kv"><span class="meta-key">QoS Class</span><div class="overview-kv-val">${escapeHTML(ov.qosClass || '—')}</div></div>
            <div class="overview-kv"><span class="meta-key">ServiceAccount</span><div class="overview-kv-val mono">${escapeHTML(ov.serviceAccount || 'default')}</div></div>
            <div class="overview-kv"><span class="meta-key">Controlled By</span><div class="overview-kv-val mono">${escapeHTML(ownersText)}</div></div>
            <div class="overview-kv"><span class="meta-key">Restart Policy</span><div class="overview-kv-val">${escapeHTML(ov.restartPolicy || '—')}</div></div>
            <div class="overview-kv"><span class="meta-key">Age</span><div class="overview-kv-val">${escapeHTML(formatAge(ov.creationTimestamp))}</div></div>
          </div>
          <div class="condition-list">${conditionsHtml}</div>
        </div>

        <div class="overview-section">
          <h3 class="overview-section-title">Containers (${(ov.containers || []).length})</h3>
          ${containersHtml}
        </div>

        <div class="overview-section">
          <h3 class="overview-section-title">Volumes</h3>
          ${volumesHtml}
        </div>

        <div class="overview-section">
          <h3 class="overview-section-title">Pod Events (${(ov.events || []).length})</h3>
          ${eventsHtml}
        </div>
      </div>
    `;

    el.drawerBody.querySelectorAll('[data-ov-logs-container]').forEach((btn) => {
      btn.addEventListener('click', () => {
        const cname = btn.getAttribute('data-ov-logs-container');
        openLogsDrawer(ov.namespace, ov.name, cname);
      });
    });

    el.drawerBody.querySelectorAll('[data-open-ref-kind]').forEach((btn) => {
      btn.addEventListener('click', () => {
        const rk = btn.getAttribute('data-open-ref-kind');
        const rn = btn.getAttribute('data-open-ref-name');
        if (rk === 'secrets') openSecretDrawer(ov.namespace, rn);
        else if (rk === 'configmaps') openConfigMapDrawer(ov.namespace, rn);
      });
    });
  }

  // --- Shared High-Performance Log Rendering Helpers ---
  const MAX_LOG_BUFFER = 3000;
  const MAX_DOM_LOG_LINES = 2000;
  const LOG_ERR_RE = /\b(ERROR|FATAL|PANIC|EXCEPTION)\b/i;
  const LOG_WARN_RE = /\b(WARN|WARNING)\b/i;
  const LOG_TS_RE = /^(\d{4}-\d{2}-\d{2}T[\d:.]+Z)\s+(.*)$/;

  function createLogLineNode(line, lineNum, podInfo = null) {
    const row = document.createElement('div');
    let cls = 'code-line';
    if (LOG_ERR_RE.test(line)) cls += ' log-line-err';
    else if (LOG_WARN_RE.test(line)) cls += ' log-line-warn';
    row.className = cls;

    const numSpan = document.createElement('span');
    numSpan.className = 'line-num';
    numSpan.textContent = String(lineNum);

    const contentSpan = document.createElement('span');
    contentSpan.className = 'line-content';

    if (podInfo && podInfo.pod) {
      const badge = document.createElement('span');
      badge.className = `pod-tag ${podColorClass(podInfo.pod)}`;
      const label = podInfo.container ? `${podInfo.pod}/${podInfo.container}` : podInfo.pod;
      badge.textContent = label;
      badge.title = label;
      contentSpan.appendChild(badge);
    }

    const tsMatch = LOG_TS_RE.exec(line);
    if (tsMatch) {
      const tsSpan = document.createElement('span');
      tsSpan.className = 'log-ts';
      tsSpan.textContent = tsMatch[1];
      contentSpan.appendChild(tsSpan);
      contentSpan.appendChild(document.createTextNode(tsMatch[2]));
    } else {
      contentSpan.appendChild(document.createTextNode(line));
    }

    row.appendChild(numSpan);
    row.appendChild(contentSpan);
    return row;
  }

  function attachSmartAutoScroll(termEl, checkboxId) {
    if (!termEl) return;
    termEl.addEventListener(
      'scroll',
      () => {
        const distFromBottom = termEl.scrollHeight - termEl.scrollTop - termEl.clientHeight;
        const atBottom = distFromBottom <= 40;
        if (!atBottom && state.drawer.logAutoScroll) {
          state.drawer.logAutoScroll = false;
          const chk = document.getElementById(checkboxId);
          if (chk) chk.checked = false;
        } else if (atBottom && !state.drawer.logAutoScroll && !state.drawer.logPaused) {
          state.drawer.logAutoScroll = true;
          const chk = document.getElementById(checkboxId);
          if (chk) chk.checked = true;
        }
      },
      { passive: true }
    );
  }

  function scheduleLogFlush(isWorkload) {
    if (state.drawer.logRenderRAF !== null) return;
    state.drawer.logRenderRAF = requestAnimationFrame(() => {
      state.drawer.logRenderRAF = null;
      if (isWorkload) {
        flushWorkloadLogAppend();
      } else {
        flushPodLogAppend();
      }
    });
  }

  function updateLogCountLabel(count) {
    const label = document.getElementById('log-count-label');
    if (label) {
      label.textContent = `${count} lines`;
    }
  }

  // --- Workload Aggregated Logs ---
  function podColorClass(podName) {
    let hash = 0;
    for (let i = 0; i < podName.length; i++) {
      hash = (hash * 31 + podName.charCodeAt(i)) >>> 0;
    }
    return `pod-c${hash % 6}`;
  }

  function openWorkloadLogsDrawer(kind, namespace, name) {
    openDrawerBase('workload-logs', kind, namespace, name);
    state.drawer.aggPods = [];
    state.drawer.aggSelectedPod = '';
    state.drawer.logTailLines = 100;
    state.drawer.logFollow = true;
    state.drawer.logTimestamps = true;
    state.drawer.logFilter = '';
    state.drawer.logPaused = false;
    state.drawer.logAutoScroll = true;
    state.drawer.aggLogs = [];
    state.drawer.aggPendingLogs = [];
    state.drawer.aggPendingAppend = [];
    state.drawer.logSeq = 0;
    state.drawer.logError = '';

    renderWorkloadLogsShell();
    startWorkloadLogStream();
  }

  function renderWorkloadLogsShell() {
    const podOpts = [
      `<option value="">All Pods (${state.drawer.aggPods.length || '…'})</option>`,
      ...state.drawer.aggPods.map(
        (p) =>
          `<option value="${escapeHTML(p.name)}" ${p.name === state.drawer.aggSelectedPod ? 'selected' : ''}>${escapeHTML(p.name)} (${escapeHTML(p.status)})</option>`
      ),
    ].join('');

    el.drawerBody.innerHTML = `
      <div class="drawer-toolbar">
        <div class="drawer-toolbar-group">
          <select id="agg-pod-select" aria-label="Filter by Pod">${podOpts}</select>
          <select id="agg-tail-select" aria-label="Tail lines per pod">
            <option value="50" ${state.drawer.logTailLines === 50 ? 'selected' : ''}>Tail 50/pod</option>
            <option value="100" ${state.drawer.logTailLines === 100 ? 'selected' : ''}>Tail 100/pod</option>
            <option value="250" ${state.drawer.logTailLines === 250 ? 'selected' : ''}>Tail 250/pod</option>
          </select>
          <label class="checkbox-inline"><input id="agg-follow-chk" type="checkbox" ${state.drawer.logFollow ? 'checked' : ''} /> Follow</label>
          <label class="checkbox-inline"><input id="agg-ts-chk" type="checkbox" ${state.drawer.logTimestamps ? 'checked' : ''} /> Timestamps</label>
        </div>
        <div class="drawer-toolbar-group">
          <span id="log-count-label" class="muted-text mono">0 lines</span>
          <span id="log-status-badge" class="badge badge-neutral">Connecting...</span>
        </div>
      </div>
      <div class="drawer-toolbar">
        <div class="drawer-toolbar-group">
          <input id="agg-filter-input" type="search" placeholder="Filter aggregated logs..." value="${escapeHTML(state.drawer.logFilter)}" />
          <label class="checkbox-inline"><input id="agg-autoscroll-chk" type="checkbox" ${state.drawer.logAutoScroll ? 'checked' : ''} /> Auto-scroll</label>
        </div>
        <div class="drawer-toolbar-group">
          <button id="agg-pause-btn" class="btn btn-secondary btn-xs" type="button">${state.drawer.logPaused ? 'Resume' : 'Pause'}</button>
          <button id="agg-clear-btn" class="btn btn-secondary btn-xs" type="button">Clear</button>
          <button id="agg-dl-btn" class="btn btn-secondary btn-xs" type="button">Download .log</button>
        </div>
      </div>
      <div id="agg-log-terminal" class="terminal-pane"></div>
    `;

    attachSmartAutoScroll(document.getElementById('agg-log-terminal'), 'agg-autoscroll-chk');

    document.getElementById('agg-pod-select').addEventListener('change', (e) => {
      state.drawer.aggSelectedPod = e.target.value;
      restartWorkloadLogStream();
    });
    document.getElementById('agg-tail-select').addEventListener('change', (e) => {
      state.drawer.logTailLines = Number(e.target.value);
      restartWorkloadLogStream();
    });
    document.getElementById('agg-follow-chk').addEventListener('change', (e) => {
      state.drawer.logFollow = e.target.checked;
      restartWorkloadLogStream();
    });
    document.getElementById('agg-ts-chk').addEventListener('change', (e) => {
      state.drawer.logTimestamps = e.target.checked;
      restartWorkloadLogStream();
    });
    document.getElementById('agg-filter-input').addEventListener('input', (e) => {
      state.drawer.logFilter = e.target.value;
      clearTimeout(state.drawer.logFilterTimer);
      state.drawer.logFilterTimer = setTimeout(() => {
        renderWorkloadLogLines();
      }, 150);
    });
    document.getElementById('agg-autoscroll-chk').addEventListener('change', (e) => {
      state.drawer.logAutoScroll = e.target.checked;
      if (e.target.checked) {
        const term = document.getElementById('agg-log-terminal');
        if (term) term.scrollTop = term.scrollHeight;
      }
    });
    document.getElementById('agg-pause-btn').addEventListener('click', () => {
      state.drawer.logPaused = !state.drawer.logPaused;
      if (!state.drawer.logPaused && state.drawer.aggPendingLogs.length > 0) {
        enqueueWorkloadEntries(state.drawer.aggPendingLogs);
        state.drawer.aggPendingLogs = [];
      }
      document.getElementById('agg-pause-btn').textContent = state.drawer.logPaused ? 'Resume' : 'Pause';
      updateLogStatusBadge();
    });
    document.getElementById('agg-clear-btn').addEventListener('click', () => {
      state.drawer.aggLogs = [];
      state.drawer.aggPendingLogs = [];
      state.drawer.aggPendingAppend = [];
      state.drawer.logSeq = 0;
      renderWorkloadLogLines();
    });
    document.getElementById('agg-dl-btn').addEventListener('click', () => {
      const content = state.drawer.aggLogs
        .map((m) => `[${m.pod}${m.container ? '/' + m.container : ''}] ${m.line}`)
        .join('\n');
      downloadFile(`${state.drawer.name}-aggregated.log`, content);
    });

    renderWorkloadLogLines();
  }

  function enqueueWorkloadEntries(entries) {
    for (let i = 0; i < entries.length; i++) {
      const entry = entries[i];
      state.drawer.logSeq++;
      const item = { ...entry, seq: state.drawer.logSeq };
      state.drawer.aggLogs.push(item);
      state.drawer.aggPendingAppend.push(item);
    }
    if (state.drawer.aggLogs.length > MAX_LOG_BUFFER) {
      state.drawer.aggLogs.splice(0, state.drawer.aggLogs.length - MAX_LOG_BUFFER);
    }
    scheduleLogFlush(true);
  }

  function restartWorkloadLogStream() {
    state.drawer.aggLogs = [];
    state.drawer.aggPendingLogs = [];
    state.drawer.aggPendingAppend = [];
    state.drawer.logSeq = 0;
    state.drawer.logError = '';
    renderWorkloadLogLines();
    startWorkloadLogStream();
  }

  function startWorkloadLogStream() {
    closeLogStream();
    const { kind, namespace, name, aggSelectedPod, logTailLines, logFollow, logTimestamps } = state.drawer;
    const params = new URLSearchParams({
      context: state.currentContext,
      tailLines: String(logTailLines),
      follow: String(logFollow),
      timestamps: String(logTimestamps),
    });
    if (aggSelectedPod) params.set('pod', aggSelectedPod);

    state.drawer.logStatus = 'streaming';
    updateLogStatusBadge();

    const url = `/api/workloads/${encodeURIComponent(kind)}/${encodeURIComponent(namespace)}/${encodeURIComponent(name)}/logs/stream?${params.toString()}`;
    const es = new EventSource(url);
    state.drawer.logEventSource = es;

    es.addEventListener('open', () => {
      if (state.drawer.logStatus !== 'streaming') {
        state.drawer.logStatus = 'streaming';
        updateLogStatusBadge();
      }
    });

    es.addEventListener('meta', (ev) => {
      try {
        const parsed = JSON.parse(ev.data);
        state.drawer.aggPods = parsed.pods || [];
        const sel = document.getElementById('agg-pod-select');
        if (sel) {
          sel.innerHTML = [
            `<option value="">All Pods (${state.drawer.aggPods.length})</option>`,
            ...state.drawer.aggPods.map(
              (p) =>
                `<option value="${escapeHTML(p.name)}" ${p.name === state.drawer.aggSelectedPod ? 'selected' : ''}>${escapeHTML(p.name)} (${escapeHTML(p.status)})</option>`
            ),
          ].join('');
        }
      } catch {
        // Ignore malformed meta
      }
    });

    es.addEventListener('log', (ev) => {
      let incoming = [];
      try {
        const parsed = JSON.parse(ev.data);
        if (Array.isArray(parsed.entries)) {
          incoming = parsed.entries;
        } else {
          incoming = [parsed];
        }
      } catch {
        incoming = [{ pod: '', container: '', line: ev.data || '' }];
      }

      if (state.drawer.logPaused) {
        for (let i = 0; i < incoming.length; i++) {
          state.drawer.aggPendingLogs.push(incoming[i]);
        }
        if (state.drawer.aggPendingLogs.length > MAX_LOG_BUFFER) {
          state.drawer.aggPendingLogs.splice(0, state.drawer.aggPendingLogs.length - MAX_LOG_BUFFER);
        }
        updateLogStatusBadge();
        return;
      }

      enqueueWorkloadEntries(incoming);
    });

    es.addEventListener('done', (ev) => {
      state.drawer.logStatus = 'done';
      updateLogStatusBadge();
      closeLogStream();
      try {
        const d = JSON.parse(ev.data || '{}');
        if (d.message && state.drawer.aggLogs.length === 0) {
          state.drawer.logError = d.message;
        }
      } catch {
        // ignore
      }
      if (state.drawer.aggPendingAppend.length > 0) {
        flushWorkloadLogAppend();
      } else if (state.drawer.aggLogs.length === 0 || state.drawer.logError) {
        renderWorkloadLogLines();
      }
    });

    es.addEventListener('error', (ev) => {
      if (ev.data) {
        try {
          const payload = JSON.parse(ev.data);
          state.drawer.logError = payload.message || 'Aggregated log stream error';
        } catch {
          state.drawer.logError = 'Aggregated log stream failed';
        }
        state.drawer.logStatus = 'error';
        updateLogStatusBadge();
        closeLogStream();
        renderWorkloadLogLines();
      } else if (es.readyState === EventSource.CONNECTING) {
        if (state.drawer.logStatus === 'streaming') {
          state.drawer.logStatus = 'reconnecting';
          updateLogStatusBadge();
        }
      } else if (es.readyState === EventSource.CLOSED && (state.drawer.logStatus === 'streaming' || state.drawer.logStatus === 'reconnecting')) {
        state.drawer.logStatus = 'done';
        updateLogStatusBadge();
      }
    });
  }

  function workloadEntryMatches(m, q) {
    if (!q) return true;
    return (
      (m.line || '').toLowerCase().includes(q) ||
      (m.pod || '').toLowerCase().includes(q) ||
      (m.container || '').toLowerCase().includes(q)
    );
  }

  function flushWorkloadLogAppend() {
    const term = document.getElementById('agg-log-terminal');
    if (!term || state.drawer.aggPendingAppend.length === 0) return;

    const batch = state.drawer.aggPendingAppend;
    state.drawer.aggPendingAppend = [];
    const q = state.drawer.logFilter.trim().toLowerCase();

    const emptyEl = term.querySelector('.terminal-empty');
    const frag = document.createDocumentFragment();
    let added = 0;

    for (let i = 0; i < batch.length; i++) {
      const m = batch[i];
      if (!workloadEntryMatches(m, q)) continue;
      frag.appendChild(createLogLineNode(m.line || '', m.seq, m));
      added++;
    }

    if (added > 0) {
      if (emptyEl) emptyEl.remove();
      term.appendChild(frag);
      while (term.childElementCount > MAX_DOM_LOG_LINES) {
        term.firstElementChild.remove();
      }
      if (state.drawer.logAutoScroll && !state.drawer.logPaused) {
        term.scrollTop = term.scrollHeight;
      }
    }
    updateLogCountLabel(state.drawer.aggLogs.length);
  }

  function renderWorkloadLogLines() {
    const term = document.getElementById('agg-log-terminal');
    if (!term) return;
    state.drawer.aggPendingAppend = [];

    if (state.drawer.logError) {
      term.innerHTML = `<div class="terminal-empty" style="color: var(--term-err)">${escapeHTML(state.drawer.logError)}</div>`;
      return;
    }

    const q = state.drawer.logFilter.trim().toLowerCase();
    const filtered = q ? state.drawer.aggLogs.filter((m) => workloadEntryMatches(m, q)) : state.drawer.aggLogs;
    updateLogCountLabel(state.drawer.aggLogs.length);

    if (filtered.length === 0) {
      term.innerHTML = `<div class="terminal-empty">${
        state.drawer.aggLogs.length === 0 ? 'Waiting for logs from workload pods...' : 'No log lines match the current filter.'
      }</div>`;
      return;
    }

    const slice = filtered.length > MAX_DOM_LOG_LINES ? filtered.slice(-MAX_DOM_LOG_LINES) : filtered;
    const frag = document.createDocumentFragment();
    for (let i = 0; i < slice.length; i++) {
      const m = slice[i];
      frag.appendChild(createLogLineNode(m.line || '', m.seq || i + 1, m));
    }
    term.textContent = '';
    term.appendChild(frag);

    if (state.drawer.logAutoScroll && !state.drawer.logPaused) {
      term.scrollTop = term.scrollHeight;
    }
  }

  // --- YAML Viewer & Editor ---
  async function openYAMLDrawer(kind, namespace, name) {
    openDrawerBase('yaml', kind, namespace, name);
    state.drawer.yamlText = '';
    state.drawer.yamlSearch = '';
    state.drawer.yamlEditing = false;
    state.drawer.yamlDraft = '';
    el.drawerBody.innerHTML = `<div class="terminal-pane"><div class="terminal-empty">Loading YAML...</div></div>`;

    await fetchAndRenderYAML();
  }

  async function fetchAndRenderYAML() {
    const { kind, namespace, name, yamlManagedFields } = state.drawer;
    try {
      const data = await apiFetch(
        `/api/yaml/${encodeURIComponent(kind)}/${encodeURIComponent(namespace)}/${encodeURIComponent(name)}?context=${ctxParam()}&managedFields=${yamlManagedFields ? 'true' : 'false'}`
      );
      state.drawer.yamlText = data.yaml || '';
      state.drawer.yamlEditing = false;
      renderYAMLView();
    } catch (err) {
      handleAPIError(err);
      el.drawerBody.innerHTML = `<div class="inspector-scroll"><p class="form-error">${escapeHTML(err.message)}</p></div>`;
    }
  }

  function renderYAMLView() {
    const editable = state.drawer.kind !== 'events';

    if (state.drawer.yamlEditing) {
      el.drawerBody.innerHTML = `
        <div class="drawer-toolbar">
          <div class="drawer-toolbar-group">
            <span class="badge badge-warn">Editing YAML</span>
            <span class="muted-text">Changes will be previewed as a diff before applying.</span>
          </div>
          <div class="drawer-toolbar-group">
            <button id="yaml-edit-cancel-btn" class="btn btn-secondary btn-xs" type="button">Cancel</button>
            <button id="yaml-review-diff-btn" class="btn btn-primary btn-xs" type="button">Review Diff &amp; Apply</button>
          </div>
        </div>
        <div class="yaml-editor-wrap">
          <textarea id="yaml-editor-textarea" class="yaml-editor-textarea" spellcheck="false">${escapeHTML(state.drawer.yamlDraft)}</textarea>
        </div>
      `;

      const ta = document.getElementById('yaml-editor-textarea');
      ta.addEventListener('input', (e) => {
        state.drawer.yamlDraft = e.target.value;
      });
      document.getElementById('yaml-edit-cancel-btn').addEventListener('click', () => {
        state.drawer.yamlEditing = false;
        renderYAMLView();
      });
      document.getElementById('yaml-review-diff-btn').addEventListener('click', () => {
        if (state.drawer.yamlDraft === state.drawer.yamlText) {
          showToast('No changes detected in YAML', 'info');
          return;
        }
        const { kind, namespace, name } = state.drawer;
        openDiffPreviewModal({
          title: 'Review YAML Changes',
          targetLabel: `${KIND_SINGULAR[kind] || kind}/${name} (${namespace})`,
          beforeText: state.drawer.yamlText,
          afterText: state.drawer.yamlDraft,
          isSecret: false,
          onApply: async () => {
            const res = await apiFetch(
              `/api/yaml/${encodeURIComponent(kind)}/${encodeURIComponent(namespace)}/${encodeURIComponent(name)}?context=${ctxParam()}`,
              {
                method: 'PUT',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({ yaml: state.drawer.yamlDraft }),
              }
            );
            showToast(res.message || 'YAML updated', 'ok');
            await fetchAndRenderYAML();
            await loadResources(true);
          },
        });
      });
      return;
    }

    const search = state.drawer.yamlSearch.trim().toLowerCase();
    const lines = state.drawer.yamlText.split('\n');
    let matchCount = 0;

    const codeHtml = lines
      .map((line, i) => {
        const isMatch = search !== '' && line.toLowerCase().includes(search);
        if (isMatch) matchCount++;
        return `<div class="code-line ${isMatch ? 'match-line' : ''}"><span class="line-num">${i + 1}</span><span class="line-content">${highlightYAMLLine(line)}</span></div>`;
      })
      .join('');

    el.drawerBody.innerHTML = `
      <div class="drawer-toolbar">
        <div class="drawer-toolbar-group">
          <label class="checkbox-inline">
            <input id="yaml-hide-mf" type="checkbox" ${!state.drawer.yamlManagedFields ? 'checked' : ''} />
            <span>Hide managedFields</span>
          </label>
          <input id="yaml-search" type="search" placeholder="Find in YAML..." value="${escapeHTML(state.drawer.yamlSearch)}" />
          ${search ? `<span class="muted-text">${matchCount} match(es)</span>` : ''}
        </div>
        <div class="drawer-toolbar-group">
          ${editable ? '<button id="yaml-edit-btn" class="btn btn-primary btn-xs" type="button">Edit YAML</button>' : ''}
          <button id="yaml-copy-btn" class="btn btn-secondary btn-xs" type="button">Copy YAML</button>
          <button id="yaml-dl-btn" class="btn btn-secondary btn-xs" type="button">Download</button>
        </div>
      </div>
      <div id="yaml-terminal" class="terminal-pane">${codeHtml}</div>
    `;

    document.getElementById('yaml-hide-mf').addEventListener('change', (e) => {
      state.drawer.yamlManagedFields = !e.target.checked;
      fetchAndRenderYAML();
    });
    const searchInput = document.getElementById('yaml-search');
    searchInput.addEventListener('input', (e) => {
      const pos = e.target.selectionStart;
      state.drawer.yamlSearch = e.target.value;
      renderYAMLView();
      const elAgain = document.getElementById('yaml-search');
      if (elAgain) {
        elAgain.focus();
        elAgain.setSelectionRange(pos, pos);
      }
    });
    const editBtn = document.getElementById('yaml-edit-btn');
    if (editBtn) {
      editBtn.addEventListener('click', () => {
        state.drawer.yamlEditing = true;
        state.drawer.yamlDraft = state.drawer.yamlText;
        renderYAMLView();
      });
    }
    document.getElementById('yaml-copy-btn').addEventListener('click', () => {
      copyToClipboard(state.drawer.yamlText, 'YAML copied to clipboard');
    });
    document.getElementById('yaml-dl-btn').addEventListener('click', () => {
      downloadFile(`${state.drawer.name}.yaml`, state.drawer.yamlText, 'text/yaml;charset=utf-8');
    });
  }

  function highlightYAMLLine(line) {
    if (!line) return '&nbsp;';
    const trimmed = line.trimStart();
    if (trimmed.startsWith('#')) {
      return `<span class="yaml-comment">${escapeHTML(line)}</span>`;
    }

    const kvMatch = line.match(/^(\s*(?:-\s+)?)([^:#\s][^:]*?)(:\s*)(.*)$/);
    if (kvMatch) {
      const [, indent, key, colon, val] = kvMatch;
      return `${escapeHTML(indent)}<span class="yaml-key">${escapeHTML(key)}</span><span class="yaml-punct">${escapeHTML(colon)}</span>${highlightYAMLValue(val)}`;
    }
    const listMatch = line.match(/^(\s*-\s+)(.*)$/);
    if (listMatch) {
      const [, prefix, val] = listMatch;
      return `<span class="yaml-punct">${escapeHTML(prefix)}</span>${highlightYAMLValue(val)}`;
    }
    return `<span class="yaml-str">${escapeHTML(line)}</span>`;
  }

  function highlightYAMLValue(val) {
    if (!val) return '';
    const trimmed = val.trim();
    if (/^(true|false|null|~|-?\d+(?:\.\d+)?)$/.test(trimmed)) {
      return `<span class="yaml-num">${escapeHTML(val)}</span>`;
    }
    if (trimmed === '|' || trimmed === '>' || trimmed === '|-' || trimmed === '>-') {
      return `<span class="yaml-punct">${escapeHTML(val)}</span>`;
    }
    return `<span class="yaml-str">${escapeHTML(val)}</span>`;
  }

  // --- Pod Logs Streaming ---
  function openLogsDrawer(namespace, name, preferredContainer = '') {
    openDrawerBase('logs', 'pods', namespace, name);

    const pod = state.items.find((p) => p.namespace === namespace && p.name === name && p.containers);
    state.drawer.podMeta = pod || (state.drawer.podOverview && state.drawer.podOverview.name === name ? state.drawer.podOverview : null);
    const containers = state.drawer.podMeta && state.drawer.podMeta.containers ? state.drawer.podMeta.containers : [];
    const primary = containers.find((c) => !c.isInit) || containers[0];

    state.drawer.logContainer = preferredContainer || (primary ? primary.name : '');
    state.drawer.logTailLines = 200;
    state.drawer.logFollow = true;
    state.drawer.logPrevious = false;
    state.drawer.logTimestamps = true;
    state.drawer.logFilter = '';
    state.drawer.logPaused = false;
    state.drawer.logAutoScroll = true;
    state.drawer.logs = [];
    state.drawer.pendingLogs = [];
    state.drawer.logPendingAppend = [];
    state.drawer.logSeq = 0;
    state.drawer.logError = '';

    renderLogsShell();
    startLogStream();
  }

  function closeLogStream() {
    if (state.drawer.logEventSource) {
      state.drawer.logEventSource.close();
      state.drawer.logEventSource = null;
    }
    if (state.drawer.logRenderRAF !== null) {
      cancelAnimationFrame(state.drawer.logRenderRAF);
      state.drawer.logRenderRAF = null;
    }
    if (state.drawer.logFilterTimer !== null) {
      clearTimeout(state.drawer.logFilterTimer);
      state.drawer.logFilterTimer = null;
    }
  }

  function renderLogsShell() {
    const containers = (state.drawer.podMeta && state.drawer.podMeta.containers) || [];
    const containerOptions = containers.length > 0
      ? containers
          .map(
            (c) =>
              `<option value="${escapeHTML(c.name)}" ${c.name === state.drawer.logContainer ? 'selected' : ''}>${escapeHTML(c.name)}${c.isInit ? ' (init)' : ''}</option>`
          )
          .join('')
      : '<option value="">default</option>';

    el.drawerBody.innerHTML = `
      <div class="drawer-toolbar">
        <div class="drawer-toolbar-group">
          <select id="log-container-select" aria-label="Container">${containerOptions}</select>
          <select id="log-tail-select" aria-label="Tail lines">
            <option value="100" ${state.drawer.logTailLines === 100 ? 'selected' : ''}>Tail 100</option>
            <option value="200" ${state.drawer.logTailLines === 200 ? 'selected' : ''}>Tail 200</option>
            <option value="500" ${state.drawer.logTailLines === 500 ? 'selected' : ''}>Tail 500</option>
            <option value="1000" ${state.drawer.logTailLines === 1000 ? 'selected' : ''}>Tail 1000</option>
          </select>
          <label class="checkbox-inline"><input id="log-follow-chk" type="checkbox" ${state.drawer.logFollow ? 'checked' : ''} /> Follow</label>
          <label class="checkbox-inline"><input id="log-prev-chk" type="checkbox" ${state.drawer.logPrevious ? 'checked' : ''} /> Previous</label>
          <label class="checkbox-inline"><input id="log-ts-chk" type="checkbox" ${state.drawer.logTimestamps ? 'checked' : ''} /> Timestamps</label>
        </div>
        <div class="drawer-toolbar-group">
          <span id="log-count-label" class="muted-text mono">0 lines</span>
          <span id="log-status-badge" class="badge badge-neutral">Connecting...</span>
        </div>
      </div>
      <div class="drawer-toolbar">
        <div class="drawer-toolbar-group">
          <input id="log-filter-input" type="search" placeholder="Filter log lines..." value="${escapeHTML(state.drawer.logFilter)}" />
          <label class="checkbox-inline"><input id="log-autoscroll-chk" type="checkbox" ${state.drawer.logAutoScroll ? 'checked' : ''} /> Auto-scroll</label>
        </div>
        <div class="drawer-toolbar-group">
          <button id="log-pause-btn" class="btn btn-secondary btn-xs" type="button">${state.drawer.logPaused ? 'Resume' : 'Pause'}</button>
          <button id="log-clear-btn" class="btn btn-secondary btn-xs" type="button">Clear</button>
          <button id="log-dl-btn" class="btn btn-secondary btn-xs" type="button">Download .log</button>
        </div>
      </div>
      <div id="log-terminal" class="terminal-pane"></div>
    `;

    attachSmartAutoScroll(document.getElementById('log-terminal'), 'log-autoscroll-chk');

    document.getElementById('log-container-select').addEventListener('change', (e) => {
      state.drawer.logContainer = e.target.value;
      restartLogStream();
    });
    document.getElementById('log-tail-select').addEventListener('change', (e) => {
      state.drawer.logTailLines = Number(e.target.value);
      restartLogStream();
    });
    document.getElementById('log-follow-chk').addEventListener('change', (e) => {
      state.drawer.logFollow = e.target.checked;
      restartLogStream();
    });
    document.getElementById('log-prev-chk').addEventListener('change', (e) => {
      state.drawer.logPrevious = e.target.checked;
      restartLogStream();
    });
    document.getElementById('log-ts-chk').addEventListener('change', (e) => {
      state.drawer.logTimestamps = e.target.checked;
      restartLogStream();
    });
    document.getElementById('log-filter-input').addEventListener('input', (e) => {
      state.drawer.logFilter = e.target.value;
      clearTimeout(state.drawer.logFilterTimer);
      state.drawer.logFilterTimer = setTimeout(() => {
        renderLogLines();
      }, 150);
    });
    document.getElementById('log-autoscroll-chk').addEventListener('change', (e) => {
      state.drawer.logAutoScroll = e.target.checked;
      if (e.target.checked) {
        const term = document.getElementById('log-terminal');
        if (term) term.scrollTop = term.scrollHeight;
      }
    });
    document.getElementById('log-pause-btn').addEventListener('click', () => {
      state.drawer.logPaused = !state.drawer.logPaused;
      if (!state.drawer.logPaused && state.drawer.pendingLogs.length > 0) {
        enqueuePodLogLines(state.drawer.pendingLogs);
        state.drawer.pendingLogs = [];
      }
      document.getElementById('log-pause-btn').textContent = state.drawer.logPaused ? 'Resume' : 'Pause';
      updateLogStatusBadge();
    });
    document.getElementById('log-clear-btn').addEventListener('click', () => {
      state.drawer.logs = [];
      state.drawer.pendingLogs = [];
      state.drawer.logPendingAppend = [];
      state.drawer.logSeq = 0;
      renderLogLines();
    });
    document.getElementById('log-dl-btn').addEventListener('click', () => {
      downloadFile(
        `${state.drawer.name}-${state.drawer.logContainer || 'pod'}.log`,
        state.drawer.logs.map((x) => x.line).join('\n')
      );
    });

    renderLogLines();
  }

  function enqueuePodLogLines(lines) {
    for (let i = 0; i < lines.length; i++) {
      state.drawer.logSeq++;
      const item = { line: lines[i], seq: state.drawer.logSeq };
      state.drawer.logs.push(item);
      state.drawer.logPendingAppend.push(item);
    }
    if (state.drawer.logs.length > MAX_LOG_BUFFER) {
      state.drawer.logs.splice(0, state.drawer.logs.length - MAX_LOG_BUFFER);
    }
    scheduleLogFlush(false);
  }

  function restartLogStream() {
    state.drawer.logs = [];
    state.drawer.pendingLogs = [];
    state.drawer.logPendingAppend = [];
    state.drawer.logSeq = 0;
    state.drawer.logError = '';
    renderLogLines();
    startLogStream();
  }

  function startLogStream() {
    closeLogStream();
    const { namespace, name, logContainer, logTailLines, logFollow, logPrevious, logTimestamps } = state.drawer;
    const params = new URLSearchParams({
      context: state.currentContext,
      tailLines: String(logTailLines),
      follow: String(logFollow),
      previous: String(logPrevious),
      timestamps: String(logTimestamps),
    });
    if (logContainer) params.set('container', logContainer);

    state.drawer.logStatus = 'streaming';
    updateLogStatusBadge();

    const url = `/api/pods/${encodeURIComponent(namespace)}/${encodeURIComponent(name)}/logs/stream?${params.toString()}`;
    const es = new EventSource(url);
    state.drawer.logEventSource = es;

    es.addEventListener('open', () => {
      if (state.drawer.logStatus !== 'streaming') {
        state.drawer.logStatus = 'streaming';
        updateLogStatusBadge();
      }
    });

    es.addEventListener('log', (ev) => {
      let incoming = [];
      try {
        const parsed = JSON.parse(ev.data);
        if (Array.isArray(parsed.lines)) {
          incoming = parsed.lines;
        } else {
          incoming = [parsed.line ?? ''];
        }
      } catch {
        incoming = [ev.data || ''];
      }

      if (state.drawer.logPaused) {
        for (let i = 0; i < incoming.length; i++) {
          state.drawer.pendingLogs.push(incoming[i]);
        }
        if (state.drawer.pendingLogs.length > MAX_LOG_BUFFER) {
          state.drawer.pendingLogs.splice(0, state.drawer.pendingLogs.length - MAX_LOG_BUFFER);
        }
        updateLogStatusBadge();
        return;
      }

      enqueuePodLogLines(incoming);
    });

    es.addEventListener('done', () => {
      state.drawer.logStatus = 'done';
      updateLogStatusBadge();
      closeLogStream();
      if (state.drawer.logPendingAppend.length > 0) {
        flushPodLogAppend();
      } else if (state.drawer.logs.length === 0 && !state.drawer.logError) {
        renderLogLines();
      }
    });

    es.addEventListener('error', (ev) => {
      if (ev.data) {
        try {
          const payload = JSON.parse(ev.data);
          state.drawer.logError = payload.message || 'Log stream error';
          if (payload.tokenExpired) {
            setAlertBanner(
              true,
              'OpenShift Session Expired (401 Unauthorized)',
              'Cannot stream logs because your token expired. Run <code>oc login</code> and click Reload Config, or paste a fresh token.'
            );
          }
        } catch {
          state.drawer.logError = 'Log stream failed';
        }
        state.drawer.logStatus = 'error';
        updateLogStatusBadge();
        closeLogStream();
        renderLogLines();
      } else if (es.readyState === EventSource.CONNECTING) {
        if (state.drawer.logStatus === 'streaming') {
          state.drawer.logStatus = 'reconnecting';
          updateLogStatusBadge();
        }
      } else if (es.readyState === EventSource.CLOSED) {
        if (state.drawer.logStatus === 'streaming' || state.drawer.logStatus === 'reconnecting') {
          state.drawer.logStatus = 'done';
          updateLogStatusBadge();
        }
      }
    });
  }

  function updateLogStatusBadge() {
    const badge = document.getElementById('log-status-badge');
    if (!badge) return;
    if (state.drawer.logPaused) {
      const bufCount = state.drawer.mode === 'workload-logs'
        ? state.drawer.aggPendingLogs.length
        : state.drawer.pendingLogs.length;
      badge.className = 'badge badge-warn';
      badge.textContent = `Paused (${bufCount} buffered)`;
      return;
    }
    switch (state.drawer.logStatus) {
      case 'streaming':
        badge.className = 'badge badge-ok';
        badge.textContent = state.drawer.logFollow ? 'Live Streaming' : 'Loading Tail';
        break;
      case 'reconnecting':
        badge.className = 'badge badge-warn';
        badge.textContent = 'Reconnecting...';
        break;
      case 'done':
        badge.className = 'badge badge-neutral';
        badge.textContent = 'Stream Completed';
        break;
      case 'error':
        badge.className = 'badge badge-err';
        badge.textContent = 'Stream Error';
        break;
      default:
        badge.className = 'badge badge-neutral';
        badge.textContent = 'Idle';
    }
  }

  function flushPodLogAppend() {
    const term = document.getElementById('log-terminal');
    if (!term || state.drawer.logPendingAppend.length === 0) return;

    const batch = state.drawer.logPendingAppend;
    state.drawer.logPendingAppend = [];
    const q = state.drawer.logFilter.trim().toLowerCase();

    const emptyEl = term.querySelector('.terminal-empty');
    const frag = document.createDocumentFragment();
    let added = 0;

    for (let i = 0; i < batch.length; i++) {
      const item = batch[i];
      if (q && !item.line.toLowerCase().includes(q)) continue;
      frag.appendChild(createLogLineNode(item.line, item.seq, null));
      added++;
    }

    if (added > 0) {
      if (emptyEl) emptyEl.remove();
      term.appendChild(frag);
      while (term.childElementCount > MAX_DOM_LOG_LINES) {
        term.firstElementChild.remove();
      }
      if (state.drawer.logAutoScroll && !state.drawer.logPaused) {
        term.scrollTop = term.scrollHeight;
      }
    }
    updateLogCountLabel(state.drawer.logs.length);
  }

  function renderLogLines() {
    const term = document.getElementById('log-terminal');
    if (!term) return;
    state.drawer.logPendingAppend = [];

    if (state.drawer.logError) {
      term.innerHTML = `<div class="terminal-empty" style="color: var(--term-err)">${escapeHTML(state.drawer.logError)}</div>`;
      return;
    }

    const q = state.drawer.logFilter.trim().toLowerCase();
    const filtered = q ? state.drawer.logs.filter((x) => x.line.toLowerCase().includes(q)) : state.drawer.logs;
    updateLogCountLabel(state.drawer.logs.length);

    if (filtered.length === 0) {
      term.innerHTML = `<div class="terminal-empty">${
        state.drawer.logs.length === 0 ? 'Waiting for log output...' : 'No log lines match the current filter.'
      }</div>`;
      return;
    }

    const slice = filtered.length > MAX_DOM_LOG_LINES ? filtered.slice(-MAX_DOM_LOG_LINES) : filtered;
    const frag = document.createDocumentFragment();
    for (let i = 0; i < slice.length; i++) {
      const item = slice[i];
      frag.appendChild(createLogLineNode(item.line, item.seq, null));
    }
    term.textContent = '';
    term.appendChild(frag);

    if (state.drawer.logAutoScroll && !state.drawer.logPaused) {
      term.scrollTop = term.scrollHeight;
    }
  }

  // --- Secret Inspector & Editor ---
  async function openSecretDrawer(namespace, name) {
    openDrawerBase('secret', 'secrets', namespace, name);
    state.drawer.secretData = null;
    state.drawer.secretRevealAll = false;
    state.drawer.secretRevealedKeys = new Set();
    state.drawer.secretSearch = '';
    state.drawer.secretEditing = false;
    state.drawer.secretDraft = {};
    state.drawer.secretRemovedKeys = new Set();

    el.drawerBody.innerHTML = `<div class="inspector-scroll"><p class="muted-text">Decoding Secret keys in memory...</p></div>`;
    try {
      const data = await apiFetch(
        `/api/secrets/${encodeURIComponent(namespace)}/${encodeURIComponent(name)}/decoded?context=${ctxParam()}`
      );
      state.drawer.secretData = data;
      renderSecretShell();
      renderSecretEntries();
    } catch (err) {
      handleAPIError(err);
      el.drawerBody.innerHTML = `<div class="inspector-scroll"><p class="form-error">${escapeHTML(err.message)}</p></div>`;
    }
  }

  function enterSecretEditMode() {
    const entries = (state.drawer.secretData && state.drawer.secretData.entries) || [];
    const draft = {};
    entries.forEach((e) => {
      if (!e.isBinary) draft[e.key] = e.value;
    });
    state.drawer.secretEditing = true;
    state.drawer.secretDraft = draft;
    state.drawer.secretRemovedKeys = new Set();
    renderSecretShell();
    renderSecretEntries();
  }

  function renderSecretShell() {
    const data = state.drawer.secretData;
    if (!data) return;

    if (state.drawer.secretEditing) {
      el.drawerBody.innerHTML = `
        <div class="drawer-toolbar">
          <div class="drawer-toolbar-group">
            <span class="badge badge-warn">Editing Secret</span>
            <input id="secret-search" type="search" placeholder="Filter keys..." value="${escapeHTML(state.drawer.secretSearch)}" />
          </div>
          <div class="drawer-toolbar-group">
            <button id="secret-edit-cancel-btn" class="btn btn-secondary btn-xs" type="button">Cancel</button>
            <button id="secret-review-diff-btn" class="btn btn-primary btn-xs" type="button">Review Diff &amp; Apply</button>
          </div>
        </div>
        <div id="secret-scroll" class="inspector-scroll"></div>
      `;

      document.getElementById('secret-search').addEventListener('input', (e) => {
        state.drawer.secretSearch = e.target.value;
        renderSecretEntries();
      });
      document.getElementById('secret-edit-cancel-btn').addEventListener('click', () => {
        state.drawer.secretEditing = false;
        renderSecretShell();
        renderSecretEntries();
      });
      document.getElementById('secret-review-diff-btn').addEventListener('click', reviewSecretDiff);
      return;
    }

    el.drawerBody.innerHTML = `
      <div class="drawer-toolbar">
        <div class="drawer-toolbar-group">
          <span class="badge badge-neutral mono">${escapeHTML(data.type || 'Opaque')}</span>
          <span id="secret-count-label" class="muted-text"></span>
          <input id="secret-search" type="search" placeholder="Filter keys..." value="${escapeHTML(state.drawer.secretSearch)}" />
        </div>
        <div class="drawer-toolbar-group">
          <button id="secret-edit-btn" class="btn btn-primary btn-xs" type="button">Edit Secret</button>
          <button id="secret-reveal-all-btn" class="btn btn-secondary btn-xs" type="button">${
            state.drawer.secretRevealAll ? 'Mask All' : 'Reveal All'
          }</button>
        </div>
      </div>
      <div id="secret-scroll" class="inspector-scroll"></div>
    `;

    document.getElementById('secret-search').addEventListener('input', (e) => {
      state.drawer.secretSearch = e.target.value;
      renderSecretEntries();
    });

    document.getElementById('secret-edit-btn').addEventListener('click', enterSecretEditMode);

    document.getElementById('secret-reveal-all-btn').addEventListener('click', () => {
      state.drawer.secretRevealAll = !state.drawer.secretRevealAll;
      if (!state.drawer.secretRevealAll) {
        state.drawer.secretRevealedKeys.clear();
      }
      document.getElementById('secret-reveal-all-btn').textContent = state.drawer.secretRevealAll
        ? 'Mask All'
        : 'Reveal All';
      renderSecretEntries();
    });
  }

  function formatKVMapForDiff(mapObj, masked = false) {
    const keys = Object.keys(mapObj).sort();
    return keys
      .map((k) => {
        const val = mapObj[k] ?? '';
        if (masked) {
          return `${k}: •••••••• (${val.length} chars)`;
        }
        if (val.includes('\n')) {
          const indented = val
            .split('\n')
            .map((l) => `  ${l}`)
            .join('\n');
          return `${k}: |\n${indented}`;
        }
        return `${k}: ${val}`;
      })
      .join('\n');
  }

  function reviewSecretDiff() {
    const data = state.drawer.secretData;
    if (!data) return;

    const origMap = {};
    (data.entries || []).forEach((e) => {
      if (!e.isBinary) origMap[e.key] = e.value;
    });
    const nextMap = { ...state.drawer.secretDraft };

    const origPlain = formatKVMapForDiff(origMap, false);
    const nextPlain = formatKVMapForDiff(nextMap, false);
    if (origPlain === nextPlain && state.drawer.secretRemovedKeys.size === 0) {
      showToast('No changes detected in Secret', 'info');
      return;
    }

    const origMasked = formatKVMapForDiff(origMap, true);
    const nextMasked = formatKVMapForDiff(nextMap, true);

    const changedEntries = {};
    Object.keys(nextMap).forEach((k) => {
      if (origMap[k] !== nextMap[k]) {
        changedEntries[k] = nextMap[k];
      }
    });
    const removeKeys = Array.from(state.drawer.secretRemovedKeys);
    Object.keys(origMap).forEach((k) => {
      if (!(k in nextMap) && !removeKeys.includes(k)) {
        removeKeys.push(k);
      }
    });

    const { namespace, name } = state.drawer;
    openDiffPreviewModal({
      title: 'Review Secret Changes',
      targetLabel: `Secret/${name} (${namespace})`,
      beforeText: origPlain,
      afterText: nextPlain,
      beforeMaskedText: origMasked,
      afterMaskedText: nextMasked,
      isSecret: true,
      onApply: async () => {
        const res = await apiFetch(
          `/api/secrets/${encodeURIComponent(namespace)}/${encodeURIComponent(name)}/data?context=${ctxParam()}`,
          {
            method: 'PUT',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ entries: changedEntries, removeKeys }),
          }
        );
        showToast(res.message || 'Secret updated', 'ok');
        await openSecretDrawer(namespace, name);
        await loadResources(true);
      },
    });
  }

  function renderSecretEntries() {
    const data = state.drawer.secretData;
    const scrollEl = document.getElementById('secret-scroll');
    const countLabel = document.getElementById('secret-count-label');
    if (!data || !scrollEl) return;

    const prevScrollTop = scrollEl.scrollTop;
    const q = state.drawer.secretSearch.trim().toLowerCase();

    if (state.drawer.secretEditing) {
      const draftKeys = Object.keys(state.drawer.secretDraft).sort();
      const filteredKeys = q ? draftKeys.filter((k) => k.toLowerCase().includes(q)) : draftKeys;

      const addBoxHtml = `
        <div class="kv-add-card">
          <div class="kv-add-row">
            <input id="secret-new-key" class="kv-edit-input" type="text" placeholder="NEW_SECRET_KEY" />
            <button id="secret-add-key-btn" class="btn btn-secondary btn-xs" type="button">+ Add Key</button>
            <span class="muted-text" style="font-size:12px;">Values are auto Base64-encoded on save.</span>
          </div>
        </div>
      `;

      const cardsHtml = filteredKeys
        .map(
          (k) => `<div class="kv-card">
            <div class="kv-card-header">
              <span class="kv-key">${escapeHTML(k)}</span>
              <div class="kv-meta">
                <button class="btn btn-ghost btn-xs" type="button" data-secret-remove="${escapeHTML(k)}">Remove</button>
              </div>
            </div>
            <textarea class="kv-edit-textarea" data-secret-input="${escapeHTML(k)}" spellcheck="false">${escapeHTML(state.drawer.secretDraft[k])}</textarea>
          </div>`
        )
        .join('');

      scrollEl.innerHTML = addBoxHtml + (cardsHtml || '<p class="muted-text">No editable text keys.</p>');
      scrollEl.scrollTop = prevScrollTop;

      document.getElementById('secret-add-key-btn').addEventListener('click', () => {
        const keyInput = document.getElementById('secret-new-key');
        const newKey = keyInput.value.trim();
        if (!newKey) {
          showToast('Enter a key name first', 'error');
          return;
        }
        if (newKey in state.drawer.secretDraft) {
          showToast(`Key "${newKey}" already exists`, 'error');
          return;
        }
        state.drawer.secretDraft[newKey] = '';
        state.drawer.secretRemovedKeys.delete(newKey);
        renderSecretEntries();
      });

      scrollEl.querySelectorAll('[data-secret-input]').forEach((ta) => {
        ta.addEventListener('input', (e) => {
          const k = ta.getAttribute('data-secret-input');
          state.drawer.secretDraft[k] = e.target.value;
        });
      });

      scrollEl.querySelectorAll('[data-secret-remove]').forEach((btn) => {
        btn.addEventListener('click', () => {
          const k = btn.getAttribute('data-secret-remove');
          delete state.drawer.secretDraft[k];
          state.drawer.secretRemovedKeys.add(k);
          renderSecretEntries();
        });
      });
      return;
    }

    const entries = data.entries || [];
    const allRevealed = state.drawer.secretRevealAll;

    const filtered = q
      ? entries.filter((entry) => {
          if (entry.key.toLowerCase().includes(q)) return true;
          const revealed = allRevealed || state.drawer.secretRevealedKeys.has(entry.key);
          return revealed && !entry.isBinary && entry.value.toLowerCase().includes(q);
        })
      : entries;

    if (countLabel) {
      countLabel.textContent = q
        ? `${filtered.length} of ${entries.length} keys`
        : `${entries.length} ${entries.length === 1 ? 'key' : 'keys'}`;
    }

    const noticeHtml = `
      <div class="secret-notice">
        <span>Decoded from Base64 in memory and masked by default.</span>
      </div>
    `;

    const cardsHtml = entries.length === 0
      ? `<p class="muted-text">This Secret contains no data entries.</p>`
      : filtered.length === 0
      ? `<p class="muted-text">No Secret keys match "${escapeHTML(state.drawer.secretSearch)}".</p>`
      : filtered
          .map((entry) => {
            const revealed = allRevealed || state.drawer.secretRevealedKeys.has(entry.key);
            return `<div class="kv-card">
              <div class="kv-card-header">
                <span class="kv-key">${escapeHTML(entry.key)}</span>
                <div class="kv-meta">
                  <span class="badge badge-neutral">${entry.sizeBytes} B</span>
                  ${entry.isBinary ? '<span class="badge badge-warn">Binary</span>' : ''}
                  <button class="btn btn-secondary btn-xs" type="button" data-secret-toggle="${escapeHTML(entry.key)}">${revealed ? 'Hide' : 'Show'}</button>
                  <button class="btn btn-secondary btn-xs" type="button" data-secret-copy="${escapeHTML(entry.key)}">Copy</button>
                </div>
              </div>
              <pre class="kv-value-wrap ${revealed ? '' : 'kv-masked'}">${
                revealed ? escapeHTML(entry.value) : '••••••••••••••••••••'
              }</pre>
            </div>`;
          })
          .join('');

    scrollEl.innerHTML = noticeHtml + cardsHtml;
    scrollEl.scrollTop = prevScrollTop;

    scrollEl.querySelectorAll('[data-secret-toggle]').forEach((btn) => {
      btn.addEventListener('click', () => {
        const key = btn.getAttribute('data-secret-toggle');
        if (state.drawer.secretRevealedKeys.has(key)) {
          state.drawer.secretRevealedKeys.delete(key);
        } else {
          state.drawer.secretRevealedKeys.add(key);
        }
        renderSecretEntries();
      });
    });

    scrollEl.querySelectorAll('[data-secret-copy]').forEach((btn) => {
      btn.addEventListener('click', () => {
        const key = btn.getAttribute('data-secret-copy');
        const entry = entries.find((e) => e.key === key);
        if (entry) {
          copyToClipboard(entry.isBinary && entry.base64Value ? entry.base64Value : entry.value, `Copied ${key}`);
        }
      });
    });
  }

  // --- ConfigMap Inspector & Editor ---
  async function openConfigMapDrawer(namespace, name) {
    openDrawerBase('configmap', 'configmaps', namespace, name);
    state.drawer.configMapData = null;
    state.drawer.configMapSearch = '';
    state.drawer.configMapEditing = false;
    state.drawer.configMapDraft = {};
    el.drawerBody.innerHTML = `<div class="inspector-scroll"><p class="muted-text">Loading ConfigMap entries...</p></div>`;

    try {
      const data = await apiFetch(
        `/api/configmaps/${encodeURIComponent(namespace)}/${encodeURIComponent(name)}/detail?context=${ctxParam()}`
      );
      state.drawer.configMapData = data;
      renderConfigMapShell();
      renderConfigMapEntries();
    } catch (err) {
      handleAPIError(err);
      el.drawerBody.innerHTML = `<div class="inspector-scroll"><p class="form-error">${escapeHTML(err.message)}</p></div>`;
    }
  }

  function enterConfigMapEditMode() {
    const entries = (state.drawer.configMapData && state.drawer.configMapData.entries) || [];
    const draft = {};
    entries.forEach((e) => {
      if (!e.isBinary) draft[e.key] = e.value;
    });
    state.drawer.configMapEditing = true;
    state.drawer.configMapDraft = draft;
    renderConfigMapShell();
    renderConfigMapEntries();
  }

  function renderConfigMapShell() {
    const data = state.drawer.configMapData;
    if (!data) return;

    if (state.drawer.configMapEditing) {
      el.drawerBody.innerHTML = `
        <div class="drawer-toolbar">
          <div class="drawer-toolbar-group">
            <span class="badge badge-warn">Editing ConfigMap</span>
            <input id="cm-search" type="search" placeholder="Filter keys..." value="${escapeHTML(state.drawer.configMapSearch)}" />
          </div>
          <div class="drawer-toolbar-group">
            <button id="cm-edit-cancel-btn" class="btn btn-secondary btn-xs" type="button">Cancel</button>
            <button id="cm-review-diff-btn" class="btn btn-primary btn-xs" type="button">Review Diff &amp; Apply</button>
          </div>
        </div>
        <div id="cm-scroll" class="inspector-scroll"></div>
      `;

      document.getElementById('cm-search').addEventListener('input', (e) => {
        state.drawer.configMapSearch = e.target.value;
        renderConfigMapEntries();
      });
      document.getElementById('cm-edit-cancel-btn').addEventListener('click', () => {
        state.drawer.configMapEditing = false;
        renderConfigMapShell();
        renderConfigMapEntries();
      });
      document.getElementById('cm-review-diff-btn').addEventListener('click', reviewConfigMapDiff);
      return;
    }

    el.drawerBody.innerHTML = `
      <div class="drawer-toolbar">
        <div class="drawer-toolbar-group">
          <span id="cm-count-label" class="muted-text"></span>
          <input id="cm-search" type="search" placeholder="Filter keys or values..." value="${escapeHTML(state.drawer.configMapSearch)}" />
        </div>
        <div class="drawer-toolbar-group">
          <button id="cm-edit-btn" class="btn btn-primary btn-xs" type="button">Edit ConfigMap</button>
        </div>
      </div>
      <div id="cm-scroll" class="inspector-scroll"></div>
    `;

    document.getElementById('cm-search').addEventListener('input', (e) => {
      state.drawer.configMapSearch = e.target.value;
      renderConfigMapEntries();
    });
    document.getElementById('cm-edit-btn').addEventListener('click', enterConfigMapEditMode);
  }

  function reviewConfigMapDiff() {
    const data = state.drawer.configMapData;
    if (!data) return;

    const origMap = {};
    (data.entries || []).forEach((e) => {
      if (!e.isBinary) origMap[e.key] = e.value;
    });
    const nextMap = { ...state.drawer.configMapDraft };

    const beforeText = formatKVMapForDiff(origMap, false);
    const afterText = formatKVMapForDiff(nextMap, false);
    if (beforeText === afterText) {
      showToast('No changes detected in ConfigMap', 'info');
      return;
    }

    const { namespace, name } = state.drawer;
    openDiffPreviewModal({
      title: 'Review ConfigMap Changes',
      targetLabel: `ConfigMap/${name} (${namespace})`,
      beforeText,
      afterText,
      isSecret: false,
      onApply: async () => {
        const res = await apiFetch(
          `/api/configmaps/${encodeURIComponent(namespace)}/${encodeURIComponent(name)}/data?context=${ctxParam()}`,
          {
            method: 'PUT',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ data: nextMap }),
          }
        );
        showToast(res.message || 'ConfigMap updated', 'ok');
        await openConfigMapDrawer(namespace, name);
        await loadResources(true);
      },
    });
  }

  function renderConfigMapEntries() {
    const data = state.drawer.configMapData;
    const scrollEl = document.getElementById('cm-scroll');
    const countLabel = document.getElementById('cm-count-label');
    if (!data || !scrollEl) return;

    const prevScrollTop = scrollEl.scrollTop;
    const q = state.drawer.configMapSearch.trim().toLowerCase();

    if (state.drawer.configMapEditing) {
      const draftKeys = Object.keys(state.drawer.configMapDraft).sort();
      const filteredKeys = q ? draftKeys.filter((k) => k.toLowerCase().includes(q)) : draftKeys;

      const addBoxHtml = `
        <div class="kv-add-card">
          <div class="kv-add-row">
            <input id="cm-new-key" class="kv-edit-input" type="text" placeholder="new-key.yaml or KEY_NAME" />
            <button id="cm-add-key-btn" class="btn btn-secondary btn-xs" type="button">+ Add Key</button>
          </div>
        </div>
      `;

      const cardsHtml = filteredKeys
        .map(
          (k) => `<div class="kv-card">
            <div class="kv-card-header">
              <span class="kv-key">${escapeHTML(k)}</span>
              <div class="kv-meta">
                <button class="btn btn-ghost btn-xs" type="button" data-cm-remove="${escapeHTML(k)}">Remove</button>
              </div>
            </div>
            <textarea class="kv-edit-textarea" data-cm-input="${escapeHTML(k)}" spellcheck="false">${escapeHTML(state.drawer.configMapDraft[k])}</textarea>
          </div>`
        )
        .join('');

      scrollEl.innerHTML = addBoxHtml + (cardsHtml || '<p class="muted-text">No ConfigMap keys yet.</p>');
      scrollEl.scrollTop = prevScrollTop;

      document.getElementById('cm-add-key-btn').addEventListener('click', () => {
        const keyInput = document.getElementById('cm-new-key');
        const newKey = keyInput.value.trim();
        if (!newKey) {
          showToast('Enter a key name first', 'error');
          return;
        }
        if (newKey in state.drawer.configMapDraft) {
          showToast(`Key "${newKey}" already exists`, 'error');
          return;
        }
        state.drawer.configMapDraft[newKey] = '';
        renderConfigMapEntries();
      });

      scrollEl.querySelectorAll('[data-cm-input]').forEach((ta) => {
        ta.addEventListener('input', (e) => {
          const k = ta.getAttribute('data-cm-input');
          state.drawer.configMapDraft[k] = e.target.value;
        });
      });

      scrollEl.querySelectorAll('[data-cm-remove]').forEach((btn) => {
        btn.addEventListener('click', () => {
          const k = btn.getAttribute('data-cm-remove');
          delete state.drawer.configMapDraft[k];
          renderConfigMapEntries();
        });
      });
      return;
    }

    const entries = data.entries || [];

    const filtered = q
      ? entries.filter(
          (entry) =>
            entry.key.toLowerCase().includes(q) ||
            (!entry.isBinary && entry.value.toLowerCase().includes(q))
        )
      : entries;

    if (countLabel) {
      countLabel.textContent = q
        ? `${filtered.length} of ${entries.length} keys`
        : `${entries.length} ${entries.length === 1 ? 'key' : 'keys'}`;
    }

    scrollEl.innerHTML =
      entries.length === 0
        ? '<p class="muted-text">This ConfigMap has no entries.</p>'
        : filtered.length === 0
        ? `<p class="muted-text">No ConfigMap keys match "${escapeHTML(state.drawer.configMapSearch)}".</p>`
        : filtered
            .map(
              (entry) => `
          <div class="kv-card">
            <div class="kv-card-header">
              <span class="kv-key">${escapeHTML(entry.key)}</span>
              <div class="kv-meta">
                <span class="badge badge-neutral">${entry.sizeBytes} B</span>
                <button class="btn btn-secondary btn-xs" type="button" data-cm-copy="${escapeHTML(entry.key)}">Copy</button>
              </div>
            </div>
            <pre class="kv-value-wrap">${escapeHTML(entry.value)}</pre>
          </div>
        `
            )
            .join('');

    scrollEl.scrollTop = prevScrollTop;

    scrollEl.querySelectorAll('[data-cm-copy]').forEach((btn) => {
      btn.addEventListener('click', () => {
        const k = btn.getAttribute('data-cm-copy');
        const entry = entries.find((e) => e.key === k);
        if (entry) copyToClipboard(entry.value, `Copied ${k}`);
      });
    });
  }

  // --- Unified Line Diff Engine & Diff Preview Modal ---
  function computeLineDiff(beforeText, afterText) {
    const a = beforeText === '' ? [] : beforeText.split('\n');
    const b = afterText === '' ? [] : afterText.split('\n');
    const m = a.length;
    const n = b.length;

    // For very large files, fall back to simple prefix/suffix diff to keep UI snappy.
    if (m * n > 250000) {
      const out = [];
      let i = 0;
      while (i < m && i < n && a[i] === b[i]) {
        out.push({ type: 'ctx', text: a[i] });
        i++;
      }
      for (let x = i; x < m; x++) out.push({ type: 'del', text: a[x] });
      for (let y = i; y < n; y++) out.push({ type: 'add', text: b[y] });
      return out;
    }

    const dp = Array.from({ length: m + 1 }, () => new Uint32Array(n + 1));
    for (let i = m - 1; i >= 0; i--) {
      for (let j = n - 1; j >= 0; j--) {
        if (a[i] === b[j]) {
          dp[i][j] = dp[i + 1][j + 1] + 1;
        } else {
          dp[i][j] = dp[i + 1][j] >= dp[i][j + 1] ? dp[i + 1][j] : dp[i][j + 1];
        }
      }
    }

    const ops = [];
    let i = 0;
    let j = 0;
    while (i < m && j < n) {
      if (a[i] === b[j]) {
        ops.push({ type: 'ctx', text: a[i] });
        i++;
        j++;
      } else if (dp[i + 1][j] >= dp[i][j + 1]) {
        ops.push({ type: 'del', text: a[i] });
        i++;
      } else {
        ops.push({ type: 'add', text: b[j] });
        j++;
      }
    }
    while (i < m) ops.push({ type: 'del', text: a[i++] });
    while (j < n) ops.push({ type: 'add', text: b[j++] });
    return ops;
  }

  function openDiffPreviewModal(config) {
    state.pendingDiff = config;
    el.diffTitle.textContent = config.title || 'Review Changes (Diff Preview)';
    el.diffTargetLabel.textContent = config.targetLabel || '';
    el.diffErrorMsg.classList.add('hidden');
    el.diffErrorMsg.textContent = '';
    el.diffApplyBtn.disabled = false;
    el.diffApplyBtn.textContent = 'Apply Changes';

    if (config.isSecret) {
      el.diffSecretToggleWrap.classList.remove('hidden');
      el.diffSecretPlaintextChk.checked = false;
    } else {
      el.diffSecretToggleWrap.classList.add('hidden');
    }

    renderDiffPreviewBody();
    el.diffBackdrop.classList.remove('hidden');
  }

  function closeDiffPreviewModal() {
    state.pendingDiff = null;
    el.diffBackdrop.classList.add('hidden');
  }

  function renderDiffPreviewBody() {
    const cfg = state.pendingDiff;
    if (!cfg) return;

    const useMasked = cfg.isSecret && !el.diffSecretPlaintextChk.checked;
    const before = useMasked && cfg.beforeMaskedText !== undefined ? cfg.beforeMaskedText : cfg.beforeText;
    const after = useMasked && cfg.afterMaskedText !== undefined ? cfg.afterMaskedText : cfg.afterText;

    const ops = computeLineDiff(before, after);
    let additions = 0;
    let deletions = 0;
    ops.forEach((o) => {
      if (o.type === 'add') additions++;
      else if (o.type === 'del') deletions++;
    });

    el.diffStats.innerHTML = `<span class="diff-stats-add">+${additions} additions</span><span class="diff-stats-del">−${deletions} deletions</span>`;

    // Show changed lines with 3 lines of surrounding context
    const keep = new Array(ops.length).fill(false);
    ops.forEach((o, idx) => {
      if (o.type !== 'ctx') {
        for (let k = Math.max(0, idx - 3); k <= Math.min(ops.length - 1, idx + 3); k++) {
          keep[k] = true;
        }
      }
    });

    const rows = [];
    let skipped = false;
    for (let idx = 0; idx < ops.length; idx++) {
      if (!keep[idx]) {
        if (!skipped) {
          rows.push('<div class="diff-sep">··· unchanged lines hidden ···</div>');
          skipped = true;
        }
        continue;
      }
      skipped = false;
      const o = ops[idx];
      const cls = o.type === 'add' ? 'diff-add' : o.type === 'del' ? 'diff-del' : 'diff-ctx';
      const sym = o.type === 'add' ? '+' : o.type === 'del' ? '−' : ' ';
      rows.push(`<div class="diff-line ${cls}"><span class="diff-gutter">${sym}</span><span class="line-content">${escapeHTML(o.text) || '&nbsp;'}</span></div>`);
    }

    el.diffPreviewBody.innerHTML = rows.length > 0
      ? rows.join('')
      : '<div class="terminal-empty">No textual differences detected (values may only differ in plaintext; toggle "Show plaintext values" if editing a Secret).</div>';
  }

  async function applyPendingDiff() {
    const cfg = state.pendingDiff;
    if (!cfg || !cfg.onApply) return;
    el.diffErrorMsg.classList.add('hidden');
    el.diffApplyBtn.disabled = true;
    el.diffApplyBtn.textContent = 'Applying...';
    try {
      await cfg.onApply();
      closeDiffPreviewModal();
    } catch (err) {
      el.diffErrorMsg.textContent = err.message || 'Failed to apply changes';
      el.diffErrorMsg.classList.remove('hidden');
      el.diffApplyBtn.disabled = false;
      el.diffApplyBtn.textContent = 'Apply Changes';
    }
  }

  // --- Operational Action Modals ---
  function openRestartModal(kind, namespace, name) {
    state.pendingConfirm = { type: 'restart', kind, namespace, name };
    el.confirmTitle.textContent = 'Confirm Rollout Restart';
    el.confirmDesc.textContent =
      kind === 'deploymentconfigs'
        ? 'This triggers a new OpenShift DeploymentConfig instantiation (rollout) with the latest configuration.'
        : 'This updates the pod template annotation `kubectl.kubernetes.io/restartedAt` to trigger a zero-downtime rolling restart.';
    el.confirmTargetName.textContent = `${KIND_SINGULAR[kind] || kind}/${name}`;
    el.confirmTargetNs.textContent = namespace;
    el.confirmTargetOp.textContent = kind === 'deploymentconfigs' ? 'Instantiate Rollout' : 'Rollout Restart';
    el.confirmSubmitBtn.className = 'btn btn-primary';
    el.confirmSubmitBtn.textContent = 'Restart Now';
    el.confirmSubmitBtn.disabled = false;
    el.confirmBackdrop.classList.remove('hidden');
  }

  function openDeletePodModal(namespace, name) {
    state.pendingConfirm = { type: 'delete-pod', kind: 'pods', namespace, name };
    el.confirmTitle.textContent = 'Delete Pod';
    el.confirmDesc.textContent =
      'Deleting this Pod terminates it immediately. If managed by a Deployment or StatefulSet, Kubernetes will schedule a replacement Pod.';
    el.confirmTargetName.textContent = `Pod/${name}`;
    el.confirmTargetNs.textContent = namespace;
    el.confirmTargetOp.textContent = 'DELETE Pod';
    el.confirmSubmitBtn.className = 'btn btn-danger';
    el.confirmSubmitBtn.textContent = 'Delete Pod';
    el.confirmSubmitBtn.disabled = false;
    el.confirmBackdrop.classList.remove('hidden');
  }

  function closeConfirmModal() {
    state.pendingConfirm = null;
    el.confirmBackdrop.classList.add('hidden');
  }

  async function submitConfirmModal() {
    const p = state.pendingConfirm;
    if (!p) return;
    el.confirmSubmitBtn.disabled = true;
    try {
      let res;
      if (p.type === 'restart') {
        res = await apiFetch('/api/actions/restart', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({
            context: state.currentContext,
            kind: p.kind,
            namespace: p.namespace,
            name: p.name,
          }),
        });
      } else {
        res = await apiFetch(
          `/api/pods/${encodeURIComponent(p.namespace)}/${encodeURIComponent(p.name)}?context=${ctxParam()}`,
          { method: 'DELETE' }
        );
      }
      showToast(res.message || 'Action completed', 'ok');
      closeConfirmModal();
      await loadResources(true);
      refreshSidebarCounts();
    } catch (err) {
      el.confirmSubmitBtn.disabled = false;
      handleAPIError(err);
    }
  }

  function openScaleModal(kind, namespace, name, currentReplicas) {
    state.pendingScale = { kind, namespace, name, currentReplicas };
    el.scaleTargetName.textContent = `${KIND_SINGULAR[kind] || kind}/${name}`;
    el.scaleTargetNs.textContent = namespace;
    el.scaleInput.value = String(currentReplicas);
    updateScaleSummaryText();
    el.scaleSubmitBtn.disabled = false;
    el.scaleBackdrop.classList.remove('hidden');
  }

  function closeScaleModal() {
    state.pendingScale = null;
    el.scaleBackdrop.classList.add('hidden');
  }

  function updateScaleSummaryText() {
    if (!state.pendingScale) return;
    const val = Math.max(0, Math.min(100, Number(el.scaleInput.value) || 0));
    el.scaleSummaryText.textContent = `Replicas will change from ${state.pendingScale.currentReplicas} → ${val}`;
  }

  async function submitScaleModal() {
    const p = state.pendingScale;
    if (!p) return;
    const replicas = Math.max(0, Math.min(100, parseInt(el.scaleInput.value, 10) || 0));
    el.scaleSubmitBtn.disabled = true;
    try {
      const res = await apiFetch('/api/actions/scale', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          context: state.currentContext,
          kind: p.kind,
          namespace: p.namespace,
          name: p.name,
          replicas,
        }),
      });
      showToast(res.message || 'Scaled replicas', 'ok');
      closeScaleModal();
      await loadResources(true);
    } catch (err) {
      el.scaleSubmitBtn.disabled = false;
      handleAPIError(err);
    }
  }

  // --- OC Token Modal ---
  function renderLocalOCBox() {
    const info = state.localOc;
    if (info && info.available && info.loggedIn) {
      el.localOcDetails.textContent = `${info.user} @ ${info.server}${info.namespace ? ` (project: ${info.namespace})` : ''}`;
      el.localOcImportBox.classList.remove('hidden');
    } else {
      el.localOcImportBox.classList.add('hidden');
    }
  }

  function openTokenModal() {
    el.tokenFormError.classList.add('hidden');
    el.tokenFormError.textContent = '';
    el.tokenSubmitBtn.disabled = false;
    el.tokenSubmitBtn.textContent = 'Test & Connect';
    updatePastePreview();
    el.tokenBackdrop.classList.remove('hidden');
  }

  function closeTokenModal() {
    el.tokenBackdrop.classList.add('hidden');
  }

  function switchTokenTab(tab) {
    state.tokenModalTab = tab;
    el.tabPasteCmd.classList.toggle('active', tab === 'paste');
    el.tabManualToken.classList.toggle('active', tab === 'manual');
    el.panelPasteCmd.classList.toggle('hidden', tab !== 'paste');
    el.panelManualToken.classList.toggle('hidden', tab !== 'manual');
    el.tokenFormError.classList.add('hidden');
  }

  function clientParseOCLogin(text) {
    const cleaned = text.replace(/\\\r?\n/g, ' ').trim();
    if (!cleaned) return null;
    const serverMatch = cleaned.match(/(?:--server|-s)(?:=|\s+)["']?([^\s"']+)["']?/);
    const urlPositional = !serverMatch ? cleaned.match(/\b(https?:\/\/[^\s"']+)/) : null;
    const tokenMatch = cleaned.match(/(?:--token|-t)(?:=|\s+)["']?([^\s"']+)["']?/);
    const nsMatch = cleaned.match(/(?:--namespace|-n)(?:=|\s+)["']?([^\s"']+)["']?/);
    const insecure = /--insecure-skip-tls-verify(?:=(?:true|1))?(?:\s|$)/i.test(cleaned);

    const server = serverMatch ? serverMatch[1] : urlPositional ? urlPositional[1] : '';
    const token = tokenMatch ? tokenMatch[1] : '';
    const namespace = nsMatch ? nsMatch[1] : '';
    if (!server && !token) return null;
    return { server, token, namespace, insecure };
  }

  function maskToken(tok) {
    if (!tok) return '(missing)';
    if (tok.length <= 12) return '••••••••';
    return `${tok.slice(0, 10)}••••${tok.slice(-4)}`;
  }

  function updatePastePreview() {
    const parsed = clientParseOCLogin(el.ocLoginPaste.value);
    if (!parsed) {
      el.pastePreview.classList.add('hidden');
      return;
    }
    el.previewServer.textContent = parsed.server || '(missing --server)';
    el.previewToken.textContent = maskToken(parsed.token);
    el.previewNs.textContent = parsed.namespace || '(cluster default)';
    if (parsed.insecure) {
      el.ocInsecureTls.checked = true;
    }
    el.pastePreview.classList.remove('hidden');
  }

  async function submitTokenForm(e) {
    e.preventDefault();
    el.tokenFormError.classList.add('hidden');
    el.tokenSubmitBtn.disabled = true;
    el.tokenSubmitBtn.textContent = 'Connecting...';

    const payload = {
      name: el.ocSessionName.value.trim(),
      insecureSkipTls: el.ocInsecureTls.checked,
    };

    if (state.tokenModalTab === 'paste') {
      payload.rawCommand = el.ocLoginPaste.value.trim();
    } else {
      payload.server = el.ocManualServer.value.trim();
      payload.token = el.ocManualToken.value.trim();
      payload.namespace = el.ocManualNamespace.value.trim();
    }

    try {
      const data = await apiFetch('/api/contexts/oc-token', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(payload),
      });
      el.ocLoginPaste.value = '';
      el.ocManualToken.value = '';
      closeTokenModal();
      showToast(`Connected to ${data.context.name}`, 'ok');
      state.currentNamespace = '_all';
      hasSavedNamespace = false;
      await loadContexts(data.context.id);
    } catch (err) {
      el.tokenFormError.textContent = err.message;
      el.tokenFormError.classList.remove('hidden');
    } finally {
      el.tokenSubmitBtn.disabled = false;
      el.tokenSubmitBtn.textContent = 'Test & Connect';
    }
  }

  async function importLocalOCSession() {
    el.importLocalOcBtn.disabled = true;
    try {
      const data = await apiFetch('/api/contexts/import-oc', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ name: el.ocSessionName.value.trim() }),
      });
      closeTokenModal();
      showToast(`Imported local oc session (${data.context.name})`, 'ok');
      state.currentNamespace = '_all';
      hasSavedNamespace = false;
      await loadContexts(data.context.id);
    } catch (err) {
      el.tokenFormError.textContent = err.message;
      el.tokenFormError.classList.remove('hidden');
    } finally {
      el.importLocalOcBtn.disabled = false;
    }
  }

  async function handleReloadConfig() {
    try {
      const data = await apiFetch('/api/contexts/reload', { method: 'POST' });
      state.contexts = data.contexts || [];
      showToast('Kubeconfig reloaded (read-only)', 'ok');
      await loadContexts();
    } catch (err) {
      showToast(err.message, 'error');
    }
  }

  async function removeActiveTokenSession() {
    if (!state.currentContext) return;
    try {
      await apiFetch(`/api/contexts/session?id=${ctxParam()}`, { method: 'DELETE' });
      showToast('Disconnected ephemeral OC token session', 'info');
      state.currentContext = '';
      state.currentNamespace = '_all';
      hasSavedNamespace = false;
      savePrefs();
      await loadContexts();
    } catch (err) {
      showToast(err.message, 'error');
    }
  }

  // --- Auto-Refresh ---
  function setupAutoRefresh() {
    if (state.refreshTimer) {
      clearInterval(state.refreshTimer);
      state.refreshTimer = null;
    }
    if (state.autoRefreshSeconds > 0) {
      state.refreshTimer = setInterval(() => {
        if (!state.currentContext) return;
        const anyModalOpen =
          !el.confirmBackdrop.classList.contains('hidden') ||
          !el.scaleBackdrop.classList.contains('hidden') ||
          !el.tokenBackdrop.classList.contains('hidden') ||
          !el.diffBackdrop.classList.contains('hidden');
        const streamingLogs =
          state.drawer.open &&
          (state.drawer.mode === 'logs' || state.drawer.mode === 'workload-logs');
        if (!anyModalOpen && !streamingLogs && !state.tokenExpiredMessage) {
          loadResources(true);
        }
      }, state.autoRefreshSeconds * 1000);
    }
  }

  // --- Event Listeners ---
  function bindEvents() {
    document.querySelectorAll('.nav-item[data-kind]').forEach((btn) => {
      btn.addEventListener('click', () => {
        document.querySelectorAll('.nav-item').forEach((n) => n.classList.remove('active'));
        btn.classList.add('active');
        state.activeKind = btn.getAttribute('data-kind');
        state.statusFilter = 'all';
        savePrefs();
        closeMobileSidebar();
        loadResources();
      });
    });

    el.contextSelect.addEventListener('change', async (e) => {
      state.currentContext = e.target.value;
      state.currentNamespace = '_all';
      hasSavedNamespace = false;
      savePrefs();
      closeDrawer();
      renderTopBar();
      await loadNamespaces();
      await loadResources();
      refreshSidebarCounts();
    });

    el.namespaceSelect.addEventListener('change', async (e) => {
      state.currentNamespace = e.target.value;
      savePrefs();
      await loadResources();
      refreshSidebarCounts();
    });

    el.manualNsForm.addEventListener('submit', async (e) => {
      e.preventDefault();
      const ns = el.manualNsInput.value.trim();
      if (!ns) return;
      state.currentNamespace = ns;
      savePrefs();
      renderNamespaces();
      await loadResources();
      refreshSidebarCounts();
    });

    el.resourceTbody.addEventListener('click', (e) => {
      const btn = e.target.closest('[data-action]');
      if (!btn) return;
      const action = btn.getAttribute('data-action');
      const kind = btn.getAttribute('data-kind');
      const ns = btn.getAttribute('data-ns');
      const name = btn.getAttribute('data-name');
      if (action === 'yaml') openYAMLDrawer(kind, ns, name);
      else if (action === 'logs') openLogsDrawer(ns, name);
      else if (action === 'pod-overview') openPodOverviewDrawer(ns, name);
      else if (action === 'workload-logs') openWorkloadLogsDrawer(kind, ns, name);
      else if (action === 'secret') openSecretDrawer(ns, name);
      else if (action === 'configmap') openConfigMapDrawer(ns, name);
      else if (action === 'restart') openRestartModal(kind, ns, name);
      else if (action === 'scale') openScaleModal(kind, ns, name, Number(btn.getAttribute('data-replicas') || 1));
      else if (action === 'delete-pod') openDeletePodModal(ns, name);
      else if (action === 'compare') openCompareModal({ kind, leftCtx: state.currentContext, leftNs: ns, leftName: name });
    });

    el.resourceFilter.addEventListener('input', (e) => {
      state.filterText = e.target.value;
      state.page = 1;
      clearTimeout(state.filterTimer);
      state.filterTimer = setTimeout(() => {
        renderView();
      }, 120);
    });

    el.pageSizeSelect.addEventListener('change', (e) => {
      state.pageSize = Number(e.target.value) || 100;
      state.page = 1;
      savePrefs();
      renderView();
    });
    el.pagePrevBtn.addEventListener('click', () => {
      if (state.page > 1) {
        state.page--;
        renderView();
        el.tableContainer.scrollTop = 0;
      }
    });
    el.pageNextBtn.addEventListener('click', () => {
      state.page++;
      renderView();
      el.tableContainer.scrollTop = 0;
    });

    el.autoRefreshSelect.addEventListener('change', (e) => {
      state.autoRefreshSeconds = Number(e.target.value);
      savePrefs();
      setupAutoRefresh();
    });

    el.refreshBtn.addEventListener('click', () => {
      loadResources();
      refreshSidebarCounts();
    });

    el.reloadKubeconfigBtn.addEventListener('click', handleReloadConfig);
    el.bannerReloadBtn.addEventListener('click', handleReloadConfig);
    el.addTokenBtn.addEventListener('click', openTokenModal);
    el.bannerTokenBtn.addEventListener('click', openTokenModal);
    el.removeTokenCtxBtn.addEventListener('click', removeActiveTokenSession);

    // Mobile sidebar
    el.sidebarToggleBtn.addEventListener('click', () => {
      el.sidebar.classList.toggle('open');
      el.sidebarBackdrop.classList.toggle('hidden');
    });
    el.sidebarBackdrop.addEventListener('click', closeMobileSidebar);

    // Drawer
    el.drawerCloseBtn.addEventListener('click', closeDrawer);
    el.drawerBackdrop.addEventListener('click', closeDrawer);
    el.drawerExpandBtn.addEventListener('click', () => {
      el.inspectorDrawer.classList.toggle('expanded');
    });

    // Confirm Modal
    el.confirmCloseBtn.addEventListener('click', closeConfirmModal);
    el.confirmCancelBtn.addEventListener('click', closeConfirmModal);
    el.confirmSubmitBtn.addEventListener('click', submitConfirmModal);

    // Scale Modal
    el.scaleCloseBtn.addEventListener('click', closeScaleModal);
    el.scaleCancelBtn.addEventListener('click', closeScaleModal);
    el.scaleDecBtn.addEventListener('click', () => {
      el.scaleInput.value = String(Math.max(0, (parseInt(el.scaleInput.value, 10) || 0) - 1));
      updateScaleSummaryText();
    });
    el.scaleIncBtn.addEventListener('click', () => {
      el.scaleInput.value = String(Math.min(100, (parseInt(el.scaleInput.value, 10) || 0) + 1));
      updateScaleSummaryText();
    });
    el.scaleInput.addEventListener('input', updateScaleSummaryText);
    el.scaleSubmitBtn.addEventListener('click', submitScaleModal);

    // OC Token Modal
    el.tabPasteCmd.addEventListener('click', () => switchTokenTab('paste'));
    el.tabManualToken.addEventListener('click', () => switchTokenTab('manual'));
    el.ocLoginPaste.addEventListener('input', updatePastePreview);
    el.tokenForm.addEventListener('submit', submitTokenForm);
    el.importLocalOcBtn.addEventListener('click', importLocalOCSession);
    el.tokenCloseBtn.addEventListener('click', closeTokenModal);
    el.tokenCancelBtn.addEventListener('click', closeTokenModal);

    // Diff Preview Modal
    el.diffCloseBtn.addEventListener('click', closeDiffPreviewModal);
    el.diffCancelBtn.addEventListener('click', closeDiffPreviewModal);
    el.diffApplyBtn.addEventListener('click', applyPendingDiff);
    el.diffSecretPlaintextChk.addEventListener('change', renderDiffPreviewBody);

    // Compare / Configuration Drift Modal
    if (el.openCompareBtn) {
      el.openCompareBtn.addEventListener('click', () => {
        closeMobileSidebar();
        openCompareModal();
      });
    }
    if (el.compareCloseBtn) {
      el.compareCloseBtn.addEventListener('click', closeCompareModal);
    }
    if (el.compareBackdrop) {
      el.compareBackdrop.addEventListener('click', (e) => {
        if (e.target === el.compareBackdrop) closeCompareModal();
      });
    }
    if (el.compareKindSelect) {
      el.compareKindSelect.addEventListener('change', async () => {
        updateCompareKindControls();
        await Promise.all([
          loadCompareResources('left', el.compareLeftName.value),
          loadCompareResources('right', el.compareRightName.value),
        ]);
      });
    }
    if (el.compareLeftCtx) {
      el.compareLeftCtx.addEventListener('change', () => loadCompareNamespaces('left'));
    }
    if (el.compareRightCtx) {
      el.compareRightCtx.addEventListener('change', () => loadCompareNamespaces('right'));
    }
    if (el.compareLeftNs) {
      el.compareLeftNs.addEventListener('change', () => loadCompareResources('left'));
    }
    if (el.compareRightNs) {
      el.compareRightNs.addEventListener('change', () => loadCompareResources('right', el.compareLeftName.value));
    }
    if (el.compareSwapBtn) {
      el.compareSwapBtn.addEventListener('click', swapCompareSides);
    }
    if (el.compareRunBtn) {
      el.compareRunBtn.addEventListener('click', runCompare);
    }
    if (el.compareCopyBtn) {
      el.compareCopyBtn.addEventListener('click', copyCompareDiff);
    }
    [el.compareIgnoreNoise, el.compareIgnoreNs, el.compareRevealSecrets].forEach((chk) => {
      if (chk) {
        chk.addEventListener('change', () => {
          if (state.lastCompareResult) runCompare();
        });
      }
    });

    // Theme Toggle & Command Palette
    if (el.themeToggleBtn) {
      el.themeToggleBtn.addEventListener('click', toggleTheme);
    }
    if (el.cmdkTriggerBtn) {
      el.cmdkTriggerBtn.addEventListener('click', openCmdk);
    }
    if (el.cmdkBackdrop) {
      el.cmdkBackdrop.addEventListener('click', (e) => {
        if (e.target === el.cmdkBackdrop) closeCmdk();
      });
    }
    if (el.cmdkInput) {
      el.cmdkInput.addEventListener('input', () => {
        state.cmdkActiveIndex = 0;
        renderCmdkList();
      });
      el.cmdkInput.addEventListener('keydown', (e) => {
        if (e.key === 'ArrowDown') {
          e.preventDefault();
          if (state.cmdkItems.length > 0) {
            state.cmdkActiveIndex = (state.cmdkActiveIndex + 1) % state.cmdkItems.length;
            updateCmdkActiveRow();
          }
        } else if (e.key === 'ArrowUp') {
          e.preventDefault();
          if (state.cmdkItems.length > 0) {
            state.cmdkActiveIndex = (state.cmdkActiveIndex - 1 + state.cmdkItems.length) % state.cmdkItems.length;
            updateCmdkActiveRow();
          }
        } else if (e.key === 'Enter') {
          e.preventDefault();
          executeCmdkItem(state.cmdkActiveIndex);
        }
      });
    }
    if (el.cmdkList) {
      el.cmdkList.addEventListener('click', (e) => {
        const btn = e.target.closest('.cmdk-item');
        if (!btn) return;
        const idx = Number(btn.getAttribute('data-cmdk-idx'));
        executeCmdkItem(idx);
      });
    }

    // Keyboard shortcuts
    document.addEventListener('keydown', (e) => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'k') {
        e.preventDefault();
        if (el.cmdkBackdrop && !el.cmdkBackdrop.classList.contains('hidden')) {
          closeCmdk();
        } else {
          openCmdk();
        }
        return;
      }

      const tag = (document.activeElement && document.activeElement.tagName) || '';
      const isTyping = tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT';

      if (e.key === 'Escape') {
        if (el.cmdkBackdrop && !el.cmdkBackdrop.classList.contains('hidden')) closeCmdk();
        else if (el.compareBackdrop && !el.compareBackdrop.classList.contains('hidden')) closeCompareModal();
        else if (!el.diffBackdrop.classList.contains('hidden')) closeDiffPreviewModal();
        else if (!el.confirmBackdrop.classList.contains('hidden')) closeConfirmModal();
        else if (!el.scaleBackdrop.classList.contains('hidden')) closeScaleModal();
        else if (!el.tokenBackdrop.classList.contains('hidden')) closeTokenModal();
        else if (state.drawer.open) closeDrawer();
        return;
      }

      if (isTyping || e.metaKey || e.ctrlKey || e.altKey) return;

      if (e.key === '/') {
        e.preventDefault();
        el.resourceFilter.focus();
      } else if (e.key.toLowerCase() === 'r') {
        e.preventDefault();
        loadResources();
        refreshSidebarCounts();
      }
    });
  }

  // --- Quick Command Palette (⌘K) ---
  function selectResourceKind(kind) {
    if (!KIND_LABELS[kind]) return;
    document.querySelectorAll('.nav-item[data-kind]').forEach((btn) => {
      btn.classList.toggle('active', btn.getAttribute('data-kind') === kind);
    });
    state.activeKind = kind;
    state.statusFilter = 'all';
    savePrefs();
    closeMobileSidebar();
    loadResources();
  }

  function openCmdk() {
    if (!el.cmdkBackdrop || !el.cmdkInput) return;
    el.cmdkBackdrop.classList.remove('hidden');
    el.cmdkInput.value = '';
    state.cmdkActiveIndex = 0;
    renderCmdkList();
    requestAnimationFrame(() => el.cmdkInput.focus());
  }

  function closeCmdk() {
    if (!el.cmdkBackdrop) return;
    el.cmdkBackdrop.classList.add('hidden');
  }

  function buildCmdkCatalog(query) {
    const q = (query || '').trim().toLowerCase();
    const groups = [];

    // 1. Matching items in current view (up to 8)
    const itemMatches = [];
    for (let i = 0; i < state.items.length && itemMatches.length < 8; i++) {
      const it = state.items[i];
      const name = it.name || '';
      const ns = it.namespace || '';
      if (q && !name.toLowerCase().includes(q) && !ns.toLowerCase().includes(q)) continue;
      itemMatches.push({
        title: name,
        sub: `${KIND_SINGULAR[state.activeKind] || state.activeKind} · ${ns || 'cluster'}`,
        run: () => {
          if (state.activeKind === 'pods') openPodOverviewDrawer(ns, name);
          else if (state.activeKind === 'secrets') openSecretDrawer(ns, name);
          else if (state.activeKind === 'configmaps') openConfigMapDrawer(ns, name);
          else openYAMLDrawer(state.activeKind, ns, name);
        },
      });
    }
    if (itemMatches.length > 0) {
      groups.push({ label: `Current ${KIND_LABELS[state.activeKind] || 'Resources'}`, items: itemMatches });
    }

    // 2. Resource views
    const viewItems = ALL_KINDS.filter((k) => {
      if (!q) return true;
      return KIND_LABELS[k].toLowerCase().includes(q) || k.includes(q);
    }).map((k) => ({
      title: KIND_LABELS[k],
      sub: state.counts[k] !== undefined ? `${state.counts[k]} items` : 'View',
      run: () => selectResourceKind(k),
    }));
    if (viewItems.length > 0) {
      groups.push({ label: 'Switch Resource View', items: viewItems });
    }

    // 3. Projects / Namespaces (up to 6)
    const nsChoices = [
      { name: '_all', label: state.isOpenShift ? 'All Projects' : 'All Namespaces' },
      ...state.namespaces.map((n) => ({ name: n.name, label: n.name })),
    ].filter((n) => !q || n.label.toLowerCase().includes(q) || n.name.toLowerCase().includes(q)).slice(0, 6);
    if (nsChoices.length > 0) {
      groups.push({
        label: state.isOpenShift ? 'Switch Project' : 'Switch Namespace',
        items: nsChoices.map((n) => ({
          title: n.label,
          sub: n.name === state.currentNamespace ? 'Active' : 'Switch',
          run: async () => {
            state.currentNamespace = n.name;
            el.namespaceSelect.value = n.name;
            savePrefs();
            await loadResources();
            refreshSidebarCounts();
          },
        })),
      });
    }

    // 4. Quick actions
    const actions = [
      {
        title: 'Compare Resources (Staging vs Prod Drift)',
        sub: 'Diff',
        run: () => openCompareModal(),
      },
      {
        title: state.theme === 'dark' ? 'Switch to Light Theme' : 'Switch to Dark Theme',
        sub: 'Theme',
        run: () => toggleTheme(),
      },
      {
        title: 'Connect with OpenShift Token (+ OC Token)',
        sub: 'Auth',
        run: () => openTokenModal(),
      },
      {
        title: 'Refresh Current View',
        sub: 'R',
        run: () => {
          loadResources();
          refreshSidebarCounts();
        },
      },
      {
        title: 'Reload Kubeconfig (Read-Only)',
        sub: 'Config',
        run: () => handleReloadConfig(),
      },
    ].filter((a) => !q || a.title.toLowerCase().includes(q) || a.sub.toLowerCase().includes(q));
    if (actions.length > 0) {
      groups.push({ label: 'Actions', items: actions });
    }

    return groups;
  }

  function renderCmdkList() {
    if (!el.cmdkList) return;
    const groups = buildCmdkCatalog(el.cmdkInput ? el.cmdkInput.value : '');
    const flat = [];
    let html = '';

    groups.forEach((g) => {
      html += `<div class="cmdk-group-label">${escapeHTML(g.label)}</div>`;
      g.items.forEach((item) => {
        const idx = flat.length;
        flat.push(item);
        html += `<button type="button" class="cmdk-item${idx === state.cmdkActiveIndex ? ' active' : ''}" data-cmdk-idx="${idx}" role="option">
          <span class="cmdk-item-main"><span class="cmdk-item-title">${escapeHTML(item.title)}</span></span>
          <span class="cmdk-item-sub">${escapeHTML(item.sub)}</span>
        </button>`;
      });
    });

    state.cmdkItems = flat;
    if (flat.length === 0) {
      el.cmdkList.innerHTML = '<div class="cmdk-empty">No matching commands or resources.</div>';
      return;
    }
    if (state.cmdkActiveIndex >= flat.length) {
      state.cmdkActiveIndex = 0;
    }
    el.cmdkList.innerHTML = html;
  }

  function updateCmdkActiveRow() {
    if (!el.cmdkList) return;
    const rows = el.cmdkList.querySelectorAll('.cmdk-item');
    rows.forEach((row, idx) => {
      const isActive = idx === state.cmdkActiveIndex;
      row.classList.toggle('active', isActive);
      if (isActive) {
        row.scrollIntoView({ block: 'nearest' });
      }
    });
  }

  function executeCmdkItem(idx) {
    const item = state.cmdkItems[idx];
    if (!item) return;
    closeCmdk();
    item.run();
  }

  // --- Resource Compare / Configuration Drift ---
  const COMPARE_SUPPORTED_KINDS = new Set([
    'deployments',
    'deploymentconfigs',
    'statefulsets',
    'daemonsets',
    'configmaps',
    'secrets',
    'routes',
    'services',
  ]);

  function updateCompareKindControls() {
    const isSecret = el.compareKindSelect && el.compareKindSelect.value === 'secrets';
    if (el.compareRevealSecretsWrap) {
      el.compareRevealSecretsWrap.classList.toggle('hidden', !isSecret);
    }
    if (!isSecret && el.compareRevealSecrets) {
      el.compareRevealSecrets.checked = false;
    }
  }

  function populateCompareContexts(preferredLeft, preferredRight) {
    const populate = (sel, chosen) => {
      sel.innerHTML = '';
      state.contexts.forEach((c) => {
        const opt = document.createElement('option');
        opt.value = c.id;
        opt.textContent = c.name;
        if (c.id === chosen) opt.selected = true;
        sel.appendChild(opt);
      });
    };
    const leftCtx = preferredLeft || state.currentContext || (state.contexts[0] ? state.contexts[0].id : '');
    let rightCtx = preferredRight || '';
    if (!rightCtx) {
      const other = state.contexts.find((c) => c.id !== leftCtx);
      rightCtx = other ? other.id : leftCtx;
    }
    populate(el.compareLeftCtx, leftCtx);
    populate(el.compareRightCtx, rightCtx);
  }

  async function loadCompareNamespaces(side, preferredNs = '', preferredName = '') {
    const ctxSel = side === 'left' ? el.compareLeftCtx : el.compareRightCtx;
    const nsSel = side === 'left' ? el.compareLeftNs : el.compareRightNs;
    const nameSel = side === 'left' ? el.compareLeftName : el.compareRightName;
    const ctxId = ctxSel.value;
    if (!ctxId) {
      nsSel.innerHTML = '<option value="">No namespaces</option>';
      nameSel.innerHTML = '<option value="">No resources</option>';
      return;
    }
    nsSel.innerHTML = '<option value="">Loading...</option>';
    try {
      const data = await apiFetch(`/api/namespaces?context=${encodeURIComponent(ctxId)}`);
      const namespaces = data.items || [];
      nsSel.innerHTML = '';
      if (namespaces.length === 0) {
        const opt = document.createElement('option');
        opt.value = preferredNs || '';
        opt.textContent = preferredNs || '(no namespaces)';
        nsSel.appendChild(opt);
      } else {
        const activeCtx = state.contexts.find((c) => c.id === ctxId);
        let chosen = preferredNs;
        if (!chosen || !namespaces.some((n) => n.name === chosen)) {
          if (side === 'right' && el.compareLeftCtx.value === ctxId && namespaces.length > 1) {
            const diffNs = namespaces.find((n) => n.name !== el.compareLeftNs.value);
            chosen = diffNs ? diffNs.name : namespaces[0].name;
          } else if (activeCtx && activeCtx.defaultNamespace && namespaces.some((n) => n.name === activeCtx.defaultNamespace)) {
            chosen = activeCtx.defaultNamespace;
          } else {
            chosen = namespaces[0].name;
          }
        }
        namespaces.forEach((ns) => {
          const opt = document.createElement('option');
          opt.value = ns.name;
          opt.textContent = ns.name;
          if (ns.name === chosen) opt.selected = true;
          nsSel.appendChild(opt);
        });
      }
      await loadCompareResources(side, preferredName || (side === 'right' ? el.compareLeftName.value : ''));
    } catch (err) {
      nsSel.innerHTML = `<option value="">Error loading NS</option>`;
      nameSel.innerHTML = `<option value="">—</option>`;
    }
  }

  async function loadCompareResources(side, preferredName = '') {
    const ctxSel = side === 'left' ? el.compareLeftCtx : el.compareRightCtx;
    const nsSel = side === 'left' ? el.compareLeftNs : el.compareRightNs;
    const nameSel = side === 'left' ? el.compareLeftName : el.compareRightName;
    const ctxId = ctxSel.value;
    const ns = nsSel.value;
    const kind = el.compareKindSelect.value;

    if (!ctxId || !ns) {
      nameSel.innerHTML = '<option value="">Select namespace</option>';
      return;
    }
    nameSel.innerHTML = '<option value="">Loading...</option>';
    try {
      const data = await apiFetch(
        `/api/resources/${encodeURIComponent(kind)}?context=${encodeURIComponent(ctxId)}&namespace=${encodeURIComponent(ns)}`
      );
      const items = data.items || [];
      nameSel.innerHTML = '';
      if (items.length === 0) {
        const opt = document.createElement('option');
        opt.value = '';
        opt.textContent = `(no ${kind})`;
        nameSel.appendChild(opt);
        return;
      }
      const chosen = preferredName && items.some((i) => i.name === preferredName) ? preferredName : items[0].name;
      items.forEach((it) => {
        const opt = document.createElement('option');
        opt.value = it.name;
        opt.textContent = it.name;
        if (it.name === chosen) opt.selected = true;
        nameSel.appendChild(opt);
      });
    } catch {
      nameSel.innerHTML = '<option value="">Error loading</option>';
    }
  }

  async function openCompareModal(prefill = {}) {
    if (!el.compareBackdrop) return;
    if (state.contexts.length === 0) {
      showToast('Connect to at least one cluster first', 'error');
      return;
    }

    const chosenKind =
      prefill.kind && COMPARE_SUPPORTED_KINDS.has(prefill.kind)
        ? prefill.kind
        : COMPARE_SUPPORTED_KINDS.has(state.activeKind)
          ? state.activeKind
          : 'deployments';
    el.compareKindSelect.value = chosenKind;
    el.compareRevealSecrets.checked = false;
    updateCompareKindControls();

    state.lastCompareResult = null;
    el.compareStats.innerHTML = '';
    el.compareCopyBtn.classList.add('hidden');
    el.compareErrorMsg.classList.add('hidden');
    el.compareResultBody.innerHTML =
      '<div class="compare-placeholder">Loading cluster resources for comparison...</div>';

    el.compareBackdrop.classList.remove('hidden');

    populateCompareContexts(prefill.leftCtx || state.currentContext, prefill.rightCtx || '');
    const leftNsPref = prefill.leftNs || (state.currentNamespace !== '_all' ? state.currentNamespace : '');
    await loadCompareNamespaces('left', leftNsPref, prefill.leftName || '');
    await loadCompareNamespaces('right', prefill.rightNs || '', prefill.rightName || prefill.leftName || el.compareLeftName.value);

    if (el.compareLeftName.value && el.compareRightName.value) {
      await runCompare();
    } else {
      el.compareResultBody.innerHTML =
        '<div class="compare-placeholder">Select Left &amp; Right resources and click <strong>Compare</strong> to inspect configuration drift.</div>';
    }
  }

  function closeCompareModal() {
    if (!el.compareBackdrop) return;
    el.compareBackdrop.classList.add('hidden');
  }

  async function swapCompareSides() {
    const lCtx = el.compareLeftCtx.value;
    const lNs = el.compareLeftNs.value;
    const lName = el.compareLeftName.value;
    const rCtx = el.compareRightCtx.value;
    const rNs = el.compareRightNs.value;
    const rName = el.compareRightName.value;

    el.compareLeftCtx.value = rCtx;
    el.compareRightCtx.value = lCtx;
    await Promise.all([
      loadCompareNamespaces('left', rNs, rName),
      loadCompareNamespaces('right', lNs, lName),
    ]);
    if (el.compareLeftName.value && el.compareRightName.value) {
      await runCompare();
    }
  }

  async function runCompare() {
    const leftName = el.compareLeftName.value;
    const rightName = el.compareRightName.value;
    if (!leftName || !rightName) {
      el.compareErrorMsg.textContent = 'Please select both a Left (baseline) and Right (target) resource.';
      el.compareErrorMsg.classList.remove('hidden');
      return;
    }

    el.compareErrorMsg.classList.add('hidden');
    el.compareRunBtn.disabled = true;
    el.compareRunBtn.textContent = 'Comparing...';
    el.compareResultBody.innerHTML = '<div class="compare-placeholder">Fetching and diffing resources...</div>';

    try {
      const data = await apiFetch('/api/compare', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          kind: el.compareKindSelect.value,
          left: {
            context: el.compareLeftCtx.value,
            namespace: el.compareLeftNs.value,
            name: leftName,
          },
          right: {
            context: el.compareRightCtx.value,
            namespace: el.compareRightNs.value,
            name: rightName,
          },
          ignoreNoise: el.compareIgnoreNoise.checked,
          ignoreNamespace: el.compareIgnoreNs.checked,
          revealSecrets: el.compareRevealSecrets.checked,
        }),
      });
      state.lastCompareResult = data;
      renderCompareResult(data);
    } catch (err) {
      el.compareErrorMsg.textContent = err.message || 'Compare failed';
      el.compareErrorMsg.classList.remove('hidden');
      el.compareResultBody.innerHTML =
        '<div class="compare-placeholder">Unable to compare the selected resources. Check the error above.</div>';
    } finally {
      el.compareRunBtn.disabled = false;
      el.compareRunBtn.textContent = 'Compare';
    }
  }

  function renderCompareResult(data) {
    el.compareCopyBtn.classList.remove('hidden');
    if (data.identical) {
      el.compareStats.innerHTML = '<span class="badge badge-ok">Identical · No Drift</span>';
    } else {
      el.compareStats.innerHTML = `
        <span class="diff-stats-add">+${data.added} added</span>
        <span class="diff-stats-del">−${data.removed} removed</span>
      `;
    }

    const sections = [];

    if (data.identical) {
      sections.push(`
        <div class="compare-identical-banner">
          <span>No configuration drift detected between <code>${escapeHTML(data.left.namespace)}/${escapeHTML(data.left.name)}</code> and <code>${escapeHTML(data.right.namespace)}/${escapeHTML(data.right.name)}</code>.</span>
        </div>
      `);
    }

    // Key Drift Matrix for Secrets & ConfigMaps
    if (Array.isArray(data.keyDiffs) && data.keyDiffs.length > 0) {
      const ks = data.keySummary || {};
      const isSecret = data.kind === 'secrets';
      const masked = Boolean(data.secretsMasked);
      const rowsHtml = data.keyDiffs
        .map((kd) => {
          let statusBadge = '<span class="badge badge-ok">Match</span>';
          let rowCls = '';
          if (kd.status === 'changed') {
            statusBadge = '<span class="badge badge-warn">Value Differs</span>';
            rowCls = 'drift-changed';
          } else if (kd.status === 'only-left') {
            statusBadge = '<span class="badge badge-err">Missing in Right</span>';
            rowCls = 'drift-only-left';
          } else if (kd.status === 'only-right') {
            statusBadge = '<span class="badge badge-ok">Only in Right</span>';
            rowCls = 'drift-only-right';
          }

          const formatCell = (present, size, hash, val) => {
            if (!present) return '<span class="muted-text">— missing —</span>';
            if (isSecret && masked) {
              return `<span class="mono">${size} B · sha256:<code>${escapeHTML(hash)}</code></span>`;
            }
            const preview = (val || '').length > 90 ? `${val.slice(0, 90)}…` : (val || '');
            return `<span class="mono">${escapeHTML(preview)}</span>`;
          };

          return `<tr class="${rowCls}">
            <td class="mono"><strong>${escapeHTML(kd.key)}</strong></td>
            <td>${formatCell(kd.leftPresent, kd.leftSize, kd.leftHash, kd.leftValue)}</td>
            <td>${formatCell(kd.rightPresent, kd.rightSize, kd.rightHash, kd.rightValue)}</td>
            <td>${statusBadge}</td>
          </tr>`;
        })
        .join('');

      sections.push(`
        <div class="compare-section">
          <div class="compare-section-header">
            <span>${isSecret ? (masked ? 'Secret Key Drift Matrix (Values Masked · SHA-256 Fingerprint)' : 'Secret Key Drift Matrix (Plaintext Revealed)') : 'ConfigMap Key Drift Matrix'}</span>
            <span class="mono">${ks.total || 0} keys · ${ks.same || 0} match · ${ks.changed || 0} changed · ${ks.onlyLeft || 0} missing in right · ${ks.onlyRight || 0} only in right</span>
          </div>
          <table class="compare-key-table">
            <thead>
              <tr>
                <th>Key</th>
                <th>Left (${escapeHTML(data.left.namespace)}/${escapeHTML(data.left.name)})</th>
                <th>Right (${escapeHTML(data.right.namespace)}/${escapeHTML(data.right.name)})</th>
                <th>Status</th>
              </tr>
            </thead>
            <tbody>${rowsHtml}</tbody>
          </table>
        </div>
      `);
    }

    // Unified YAML Diff Viewer
    const diffLines = data.diffLines || [];
    if (diffLines.length > 0) {
      const diffHtml = diffLines
        .map((line) => {
          if (line.type === 'sep') {
            return `<div class="diff-sep">${escapeHTML(line.text)}</div>`;
          }
          const cls = line.type === 'add' ? 'diff-add' : line.type === 'del' ? 'diff-del' : 'diff-ctx';
          const sign = line.type === 'add' ? '+' : line.type === 'del' ? '-' : ' ';
          const lNum = line.leftLine ? String(line.leftLine) : '';
          const rNum = line.rightLine ? String(line.rightLine) : '';
          return `<div class="diff-line ${cls}"><span class="compare-line-num">${lNum}</span><span class="compare-line-num">${rNum}</span><span class="diff-gutter">${sign}</span><span class="line-content">${escapeHTML(line.text)}</span></div>`;
        })
        .join('');

      sections.push(`
        <div class="compare-section">
          <div class="compare-section-header">
            <span>Unified YAML Diff</span>
            <span class="mono">− ${escapeHTML(data.left.namespace)}/${escapeHTML(data.left.name)} &nbsp;→&nbsp; + ${escapeHTML(data.right.namespace)}/${escapeHTML(data.right.name)}</span>
          </div>
          <div class="compare-diff-viewer">${diffHtml}</div>
        </div>
      `);
    }

    el.compareResultBody.innerHTML = sections.join('');
  }

  function copyCompareDiff() {
    const data = state.lastCompareResult;
    if (!data) return;
    const header = `--- ${data.left.context} ${data.left.namespace}/${data.left.name}\n+++ ${data.right.context} ${data.right.namespace}/${data.right.name}\n`;
    const body = (data.diffLines || [])
      .map((l) => {
        if (l.type === 'sep') return '@@ ... @@';
        const sign = l.type === 'add' ? '+' : l.type === 'del' ? '-' : ' ';
        return `${sign}${l.text}`;
      })
      .join('\n');
    copyToClipboard(header + (body || '(identical)'), 'Copied unified diff to clipboard');
  }

  function closeMobileSidebar() {
    el.sidebar.classList.remove('open');
    el.sidebarBackdrop.classList.add('hidden');
  }

  // --- Boot ---
  restorePrefs();
  bindEvents();
  setupAutoRefresh();
  loadContexts();
})();
