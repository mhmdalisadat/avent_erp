const state = {
  token: localStorage.getItem("avent_token") || "",
  user: null,
  orgs: [],
  selectedOrgId: localStorage.getItem("avent_org") || "",
  fiscalYears: [],
  accounts: [],
  customTypes: [],
  typesEditId: "",
  tafzili: [],
  tafziliLinks: [],
  selectedFyId: "",
  journalEntries: [],
  repSeq: 0,
  authMode: "login",
  panel: "dashboard",
  orgSearch: "",
  orgEditId: "",
  fySort: { key: "start_date", dir: "desc" },
  fySearch: "",
  fyStatusFilter: "",
  accMode: "group",
  accContextId: "",
  accSearch: "",
  accSelectedId: "",
  jeSort: { key: "entry_no", dir: "desc" },
  jeSearch: "",
  jeStatusFilter: "",
  jeEditId: "",
  jeEditNo: null,
  report: null,
};

const levelDepth = { group: 0, ledger: 1, detail: 2 };
const levelLabel = { group: "کل", ledger: "معین", detail: "تفصیلی" };
const typeLabel = {
  asset: "دارایی",
  liability: "بدهی",
  equity: "سرمایه",
  revenue: "درآمد",
  expense: "هزینه",
  memorandum: "انتظامی",
};

const natureLabel = { debit: "بدهکار", credit: "بستانکار", none: "هر دو" };
const baseNature = {
  asset: "debit",
  expense: "debit",
  liability: "credit",
  equity: "credit",
  revenue: "credit",
  memorandum: "none",
  custom: "none",
};

/* Independent groups (base "custom") stand beside the six standard groups; older custom types
   with a standard base are subtypes of that group. */
function isIndependentGroup(t) {
  return t?.base_type === "custom";
}

function customTypeGroupLabel(t) {
  return isIndependentGroup(t) ? "گروه مستقل" : `زیرمجموعه ${typeLabel[t.base_type] || t.base_type}`;
}

function customTypeById(id) {
  return id ? state.customTypes.find((t) => t.id === id) || null : null;
}

/* Normal balance side: the custom type's own nature, else the base type's usual side. */
function accountNature(a) {
  if (!a) return "none";
  return customTypeById(a.custom_type_id)?.nature || baseNature[a.account_type] || "none";
}

function isAgainstNature(nature, side) {
  return (nature === "debit" && side === "credit") || (nature === "credit" && side === "debit");
}

/* Custom type name when the account has one, otherwise its base nature. */
function accountTypeName(a) {
  if (!a) return "";
  const ct = customTypeById(a.custom_type_id);
  return ct ? ct.name : (typeLabel[a.account_type] || a.account_type || "");
}

function reportTypeName(row) {
  const a = accountById(row.account_id);
  return a ? accountTypeName(a) : (typeLabel[row.account_type] || row.account_type || "");
}

function accountTypeBadge(a) {
  const ct = customTypeById(a.custom_type_id);
  const group = ct ? customTypeGroupLabel(ct) : (typeLabel[a.account_type] || a.account_type);
  const title = ` title="${escapeHtml(group)} · ماهیت: ${natureLabel[accountNature(a)]}"`;
  return `<span class="badge type-${escapeHtml(a.account_type)}${ct ? " type-user" : ""}"${title}>${escapeHtml(accountTypeName(a))}</span>`;
}

const statusFa = {
  draft: "پیش‌نویس",
  open: "باز",
  closed: "بسته",
  posted: "ثبت‌شده",
};
const panelTitles = {
  dashboard: "داشبورد",
  companies: "شرکت‌ها",
  fiscal: "سال مالی",
  accounts: "کدینگ حساب‌ها",
  journal: "اسناد حسابداری",
  sales: "فروش و فاکتور",
  inventory: "انبار",
  reports: "گزارش‌ها",
};

const $ = (id) => document.getElementById(id);

/* ——— Active scope: company → fiscal year. Each company remembers its own year. ——— */
const fyStorageKey = (orgId) => `avent_fy:${orgId}`;

function activeOrg() {
  return state.orgs.find((o) => o.id === state.selectedOrgId) || null;
}

function activeFy() {
  return state.fiscalYears.find((f) => f.id === state.selectedFyId) || null;
}

function isFyWritable() {
  return activeFy()?.status === "open";
}

function scopeKey() {
  return `${state.selectedOrgId}|${state.selectedFyId}`;
}

function setActiveFy(fyId) {
  state.selectedFyId = fyId || "";
  if (!state.selectedOrgId) return;
  if (state.selectedFyId) localStorage.setItem(fyStorageKey(state.selectedOrgId), state.selectedFyId);
  else localStorage.removeItem(fyStorageKey(state.selectedOrgId));
}

function resolveActiveFy() {
  const years = state.fiscalYears;
  const remembered = state.selectedOrgId ? localStorage.getItem(fyStorageKey(state.selectedOrgId)) : "";
  const pick = years.find((f) => f.id === state.selectedFyId)
    || years.find((f) => f.id === remembered)
    || years.find((f) => f.status === "open")
    || years[0]
    || null;
  setActiveFy(pick?.id || "");
}

function fillFySelect() {
  const sel = $("fySelect");
  if (!sel) return;
  const wrap = sel.closest(".fy-switch");
  if (!state.fiscalYears.length) {
    sel.innerHTML = `<option value="">— سال مالی تعریف نشده —</option>`;
    sel.value = "";
    sel.disabled = true;
    wrap?.classList.remove("fy-readonly");
    return;
  }
  sel.disabled = false;
  sel.innerHTML = state.fiscalYears
    .map((fy) => `<option value="${escapeHtml(fy.id)}">سال مالی ${escapeHtml(fy.name)} (${statusFa[fy.status] || fy.status})</option>`)
    .join("");
  sel.value = state.selectedFyId;
  wrap?.classList.toggle("fy-readonly", !isFyWritable());
}

function scopeSummaryHtml() {
  const org = activeOrg();
  const fy = activeFy();
  const fyTxt = fy
    ? `<strong>${escapeHtml(fy.name)}</strong> ${badgeStatus(fy.status)} <span class="muted">${formatDate(fy.start_date)} تا ${formatDate(fy.end_date)}</span>`
    : "<strong>—</strong>";
  return `<span>شرکت: <strong>${escapeHtml(org?.name || "—")}</strong></span><span>سال مالی: ${fyTxt}</span>`;
}

function renderScopeBars() {
  const summary = scopeSummaryHtml();
  const fy = activeFy();
  const writable = isFyWritable();

  const je = $("jeScopeBar");
  if (je) {
    let note = "";
    if (!state.selectedOrgId) note = "ابتدا شرکت را انتخاب کنید";
    else if (!fy) note = "برای این شرکت سال مالی تعریف نشده است";
    else if (!writable) note = "سال مالی باز نیست — اسناد این سال فقط قابل مشاهده‌اند";
    je.innerHTML = `${summary}${note ? `<span class="scope-note">${note}</span>` : ""}`;
    je.classList.toggle("readonly", !writable);
  }
  $("jeForm")?.classList.toggle("is-readonly", !writable);

  const rep = $("repScopeBar");
  if (rep) {
    const note = fy ? "" : `<span class="scope-note">سال مالی فعال را از نوار بالا انتخاب کنید</span>`;
    rep.innerHTML = `${summary}${note}`;
  }
  fillFySelect();
}

async function switchFiscalYear(fyId) {
  if (!fyId || fyId === state.selectedFyId) {
    fillFySelect();
    return;
  }
  const fy = state.fiscalYears.find((f) => f.id === fyId);
  if (!fy) {
    toast("سال مالی یافت نشد", "err");
    fillFySelect();
    return;
  }
  setActiveFy(fy.id);
  state.journalEntries = [];
  resetJeForm();
  renderScopeBars();
  renderFiscalYearsTable();
  const rerunKind = state.report?.kind;
  state.repSeq++;
  clearRepView();
  try {
    await loadJournal();
    salesScopeChanged();
    if (rerunKind && state.panel === "reports") await runReport(rerunKind);
    toast(`سال مالی «${fy.name}» فعال شد`, "ok");
  } catch (e) {
    toast(e.message, "err");
  }
}

let toastTimer = null;
function toast(msg, type = "") {
  const el = $("toast");
  el.textContent = msg;
  el.className = `toast show ${type}`.trim();
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => {
    el.classList.remove("show");
  }, type === "warn" ? 7000 : 3200);
}

async function api(path, options = {}) {
  const headers = { "Content-Type": "application/json", ...(options.headers || {}) };
  if (state.token) headers.Authorization = `Bearer ${state.token}`;
  const res = await fetch(`/api/v1${path}`, { ...options, headers });
  const text = await res.text();
  let env = null;
  try { env = text ? JSON.parse(text) : null; } catch { env = { message: { en: text, fa: text } }; }

  const msgFa = env?.message?.fa || env?.message?.en || res.statusText || "خطا";
  const msgEn = env?.message?.en || msgFa;

  if (!res.ok || env?.success === false) {
    const err = new Error(msgFa);
    err.en = msgEn;
    err.code = env?.error_code || "";
    err.status = env?.status_code || res.status;
    throw err;
  }
  if (env && Object.prototype.hasOwnProperty.call(env, "data")) {
    return env.data;
  }
  return env;
}

function setLoggedIn(loggedIn) {
  $("authSection").classList.toggle("hidden", loggedIn);
  $("appSection").classList.toggle("hidden", !loggedIn);
  if (loggedIn) {
    updateUserChrome();
    showPanel(state.panel || "dashboard");
  }
}

function updateUserChrome() {
  const name = state.user?.full_name || state.user?.phone || "";
  $("userLabel").textContent = name;
  const avatar = $("userAvatar");
  if (avatar) avatar.textContent = (name.trim()[0] || "؟").toUpperCase();
  updateCompanyName();
}

function updateCompanyName() {
  const org = state.orgs.find((o) => o.id === state.selectedOrgId);
  const name = org?.name || "بدون شرکت";
  const side = $("companyNameSide");
  if (side) side.textContent = name;
  fillCompanySelect();
}

function fillCompanySelect() {
  const sel = $("companySelect");
  if (!sel) return;
  const prev = state.selectedOrgId;
  if (!state.orgs.length) {
    sel.innerHTML = `<option value="">— شرکتی نیست —</option>`;
    sel.value = "";
    sel.disabled = true;
    return;
  }
  sel.disabled = false;
  sel.innerHTML = state.orgs
    .map((o) => `<option value="${escapeHtml(o.id)}">${escapeHtml(o.name)}</option>`)
    .join("");
  if (prev && state.orgs.some((o) => o.id === prev)) sel.value = prev;
  else sel.value = state.orgs[0].id;
}

function showPanel(name) {
  if (name === "orgs") name = "companies";
  state.panel = name;
  document.querySelectorAll(".panel").forEach((p) => {
    p.classList.toggle("active", p.dataset.panel === name);
  });
  document.querySelectorAll(".nav-item").forEach((btn) => {
    btn.classList.toggle("active", btn.dataset.panel === name);
  });
  $("pageTitle").textContent = panelTitles[name] || name;
  if (name === "accounts") syncAccForm();
  if (name === "companies") renderCompaniesTable();
  if (name === "sales") refreshSalesPanel();
  if (name === "inventory") refreshStockPanel();
  closeSidebar();
}

function openSidebar() {
  $("sidebar")?.classList.add("open");
  const bd = $("sidebarBackdrop");
  if (bd) bd.hidden = false;
}

function closeSidebar() {
  $("sidebar")?.classList.remove("open");
  const bd = $("sidebarBackdrop");
  if (bd) bd.hidden = true;
}

function setAuthMode(mode) {
  state.authMode = mode;
  document.querySelectorAll(".auth-tab").forEach((t) => {
    t.classList.toggle("active", t.dataset.authTab === mode);
  });
  const isReg = mode === "register";
  document.querySelectorAll(".register-only").forEach((el) => el.classList.toggle("hidden", !isReg));
  $("loginBtn").classList.toggle("hidden", isReg);
  $("registerBtn").classList.toggle("hidden", !isReg);
}

function badgeStatus(status) {
  const label = statusFa[status] || status;
  return `<span class="badge status-${escapeHtml(status || "")}">${escapeHtml(label)}</span>`;
}

function formatDate(iso) {
  return window.Jalali ? Jalali.formatJalali(iso) : iso || "—";
}

function resetFyForm() {
  $("fyEditId").value = "";
  $("fyName").value = "";
  if (window.Jalali) {
    Jalali.setInputFromISO($("fyStart"), "");
    Jalali.setInputFromISO($("fyEnd"), "");
  } else {
    $("fyStart").value = "";
    $("fyEnd").value = "";
  }
  $("createFyBtn").textContent = "ایجاد سال مالی";
  $("cancelFyEditBtn").classList.add("hidden");
  $("fyStart").disabled = false;
  $("fyEnd").disabled = false;
}

function fillFyForm(fy) {
  $("fyEditId").value = fy.id;
  $("fyName").value = fy.name || "";
  Jalali.setInputFromISO($("fyStart"), fy.start_date);
  Jalali.setInputFromISO($("fyEnd"), fy.end_date);
  const datesLocked = fy.status !== "draft";
  $("fyStart").disabled = datesLocked;
  $("fyEnd").disabled = datesLocked;
  $("createFyBtn").textContent = "ذخیره تغییرات";
  $("cancelFyEditBtn").classList.remove("hidden");
}

function normalizeSearch(s) {
  return window.Jalali
    ? Jalali.toLatinDigits(String(s || "").replace(/[\u2066-\u2069]/g, "")).toLowerCase().trim()
    : String(s || "").replace(/[\u2066-\u2069]/g, "").toLowerCase().trim();
}

function fyMatchesQuery(fy, q) {
  if (!q) return true;
  const hay = [
    fy.name,
    statusFa[fy.status] || fy.status,
    fy.status,
    formatDate(fy.start_date),
    formatDate(fy.end_date),
    fy.start_date,
    fy.end_date,
  ].map(normalizeSearch).join(" ");
  return normalizeSearch(hay).includes(q);
}

function compareFy(a, b, key, dir) {
  const mul = dir === "asc" ? 1 : -1;
  let av = a[key];
  let bv = b[key];
  if (key === "name" || key === "status") {
    av = String(av || "");
    bv = String(bv || "");
    return av.localeCompare(bv, "fa") * mul;
  }
  av = String(av || "");
  bv = String(bv || "");
  if (av < bv) return -1 * mul;
  if (av > bv) return 1 * mul;
  return 0;
}

function getFilteredSortedFiscalYears() {
  const q = normalizeSearch(state.fySearch);
  const status = state.fyStatusFilter;
  let rows = state.fiscalYears.slice();
  if (status) rows = rows.filter((fy) => fy.status === status);
  if (q) rows = rows.filter((fy) => fyMatchesQuery(fy, q));
  const { key, dir } = state.fySort;
  rows.sort((a, b) => compareFy(a, b, key, dir));
  return rows;
}

function updateFySortIndicators() {
  document.querySelectorAll("[data-fy-sort]").forEach((btn) => {
    const ind = btn.querySelector(".sort-ind");
    if (!ind) return;
    if (btn.getAttribute("data-fy-sort") === state.fySort.key) {
      ind.textContent = state.fySort.dir === "asc" ? "↑" : "↓";
      btn.classList.add("active");
    } else {
      ind.textContent = "";
      btn.classList.remove("active");
    }
  });
}

function renderFiscalYearsTable() {
  const tbody = $("fyTableBody");
  const empty = $("fyEmpty");
  const count = $("fyCount");
  if (!tbody) return;

  if (!state.selectedOrgId) {
    tbody.innerHTML = "";
    if (empty) {
      empty.textContent = "سال مالی‌ای تعریف نشده است";
      empty.classList.remove("hidden");
    }
    if (count) count.textContent = "";
    updateFySortIndicators();
    return;
  }

  const rows = getFilteredSortedFiscalYears();
  updateFySortIndicators();
  if (count) {
    count.textContent = state.fiscalYears.length
      ? `${formatNum(rows.length)} از ${formatNum(state.fiscalYears.length)}`
      : "";
  }

  if (!state.fiscalYears.length) {
    tbody.innerHTML = "";
    if (empty) {
      empty.textContent = "هنوز سال مالی‌ای تعریف نشده است";
      empty.classList.remove("hidden");
    }
    return;
  }
  if (!rows.length) {
    tbody.innerHTML = "";
    if (empty) {
      empty.textContent = "موردی با این فیلتر یافت نشد";
      empty.classList.remove("hidden");
    }
    return;
  }
  if (empty) empty.classList.add("hidden");

  tbody.innerHTML = rows.map((fy) => {
    const active = fy.id === state.selectedFyId;
    return `
    <tr class="status-row-${escapeHtml(fy.status)}${active ? " row-active" : ""}">
      <td><strong>${escapeHtml(fy.name)}</strong>${active ? ' <span class="badge status-open">فعال</span>' : ""}</td>
      <td class="num">${formatDate(fy.start_date)}</td>
      <td class="num">${formatDate(fy.end_date)}</td>
      <td>${badgeStatus(fy.status)}</td>
      <td class="col-actions">
        <div class="actions">
          ${active ? "" : `<button type="button" class="small" data-fy-activate="${fy.id}">انتخاب</button>`}
          <button type="button" class="small secondary" data-edit="${fy.id}">ویرایش</button>
          ${fy.status === "draft" || fy.status === "closed" ? `<button type="button" class="small" data-open="${fy.id}">باز کردن</button>` : ""}
          ${fy.status === "open" ? `<button type="button" class="small secondary" data-close="${fy.id}">بستن</button>` : ""}
        </div>
      </td>
    </tr>`;
  }).join("");

  tbody.querySelectorAll("[data-fy-activate]").forEach((btn) => {
    btn.addEventListener("click", () => switchFiscalYear(btn.getAttribute("data-fy-activate")));
  });

  tbody.querySelectorAll("[data-edit]").forEach((btn) => {
    btn.addEventListener("click", () => {
      const fy = state.fiscalYears.find((x) => x.id === btn.getAttribute("data-edit"));
      if (fy) {
        fillFyForm(fy);
        $("fyName").focus();
      }
    });
  });
  tbody.querySelectorAll("[data-open]").forEach((btn) => {
    btn.addEventListener("click", async () => {
      try {
        await api(`/fiscal-years/${btn.getAttribute("data-open")}/open`, { method: "POST" });
        toast("سال مالی باز شد", "ok");
        await loadFiscalYears();
        await loadJournal();
      } catch (e) { toast(e.message, "err"); }
    });
  });
  tbody.querySelectorAll("[data-close]").forEach((btn) => {
    btn.addEventListener("click", async () => {
      try {
        await api(`/fiscal-years/${btn.getAttribute("data-close")}/close`, { method: "POST" });
        toast("سال مالی بسته شد", "ok");
        await loadFiscalYears();
        await loadJournal();
      } catch (e) { toast(e.message, "err"); }
    });
  });
}

function updateDashboard() {
  $("kpiFy").textContent = formatNum(state.fiscalYears.length);
  $("kpiAccounts").textContent = formatNum(state.accounts.length);
  $("kpiJournal").textContent = formatNum(state.journalEntries.length);
  updateCompanyName();

  const list = $("dashStatusList");
  const orgName = activeOrg()?.name || "—";
  const fy = activeFy();
  const activeAccounts = state.accounts.filter((a) => a.is_active).length;
  list.innerHTML = `
    <li><span>شرکت فعال</span><strong>${escapeHtml(orgName)}</strong></li>
    <li><span>سال مالی فعال</span><strong>${fy ? `${escapeHtml(fy.name)} (${statusFa[fy.status] || fy.status})` : "—"}</strong></li>
    <li><span>حساب‌های فعال</span><strong>${formatNum(activeAccounts)}</strong></li>
    <li><span>اسناد سال مالی فعال</span><strong>${formatNum(state.journalEntries.length)}</strong></li>
  `;
}

/* Persian digits, grouped in threes with a comma: ۱,۲۵۰,۰۰۰ */
function formatNum(n) {
  try {
    return Number(n).toLocaleString("fa-IR").replace(/\u066C/g, ",");
  } catch {
    return String(n);
  }
}

async function refreshMe() {
  const me = await api("/auth/me");
  state.user = me;
  setLoggedIn(true);
}

async function ensureCompany() {
  state.orgs = await api("/organizations");
  let org = state.orgs.find((o) => o.id === state.selectedOrgId) || state.orgs[0] || null;
  if (!org) {
    state.selectedOrgId = "";
    localStorage.removeItem("avent_org");
    updateCompanyName();
    renderCompaniesTable();
    updateDashboard();
    return false;
  }
  state.selectedOrgId = org.id;
  localStorage.setItem("avent_org", org.id);
  updateCompanyName();
  renderCompaniesTable();
  updateDashboard();
  return true;
}

function resetOrgForm() {
  state.orgEditId = "";
  const editId = $("orgEditId");
  if (editId) editId.value = "";
  if ($("orgName")) $("orgName").value = "";
  if ($("createOrgBtn")) $("createOrgBtn").textContent = "ایجاد شرکت";
  $("cancelOrgEditBtn")?.classList.add("hidden");
}

function startOrgEdit(org) {
  state.orgEditId = org.id;
  $("orgEditId").value = org.id;
  $("orgName").value = org.name;
  $("createOrgBtn").textContent = "ذخیره نام";
  $("cancelOrgEditBtn")?.classList.remove("hidden");
  $("orgName")?.focus();
  showPanel("companies");
}

function renderCompaniesTable() {
  const tbody = $("orgTableBody");
  const empty = $("orgEmpty");
  const count = $("orgCount");
  if (!tbody) return;

  const q = (state.orgSearch || "").trim().toLowerCase();
  let rows = state.orgs.slice();
  if (q) {
    rows = rows.filter((o) => (o.name || "").toLowerCase().includes(q));
  }

  if (count) count.textContent = `${formatNum(rows.length)} شرکت`;

  if (!rows.length) {
    tbody.innerHTML = "";
    empty?.classList.remove("hidden");
    if (empty) {
      empty.textContent = state.orgs.length
        ? "موردی یافت نشد"
        : "هنوز شرکتی ندارید — اولین شرکت را بسازید";
    }
    return;
  }
  empty?.classList.add("hidden");

  tbody.innerHTML = rows
    .map((o) => {
      const active = o.id === state.selectedOrgId;
      return `<tr class="${active ? "row-active" : ""}">
        <td><strong>${escapeHtml(o.name)}</strong></td>
        <td>${active ? '<span class="badge status-open">فعال</span>' : '<span class="muted">—</span>'}</td>
        <td class="col-actions">
          <div class="actions">
            ${active ? "" : `<button type="button" class="small" data-org-switch="${escapeHtml(o.id)}">انتخاب</button>`}
            <button type="button" class="small secondary" data-org-edit="${escapeHtml(o.id)}">ویرایش نام</button>
          </div>
        </td>
      </tr>`;
    })
    .join("");

  tbody.querySelectorAll("[data-org-switch]").forEach((btn) => {
    btn.addEventListener("click", () => switchCompany(btn.getAttribute("data-org-switch")));
  });
  tbody.querySelectorAll("[data-org-edit]").forEach((btn) => {
    btn.addEventListener("click", () => {
      const org = state.orgs.find((o) => o.id === btn.getAttribute("data-org-edit"));
      if (org) startOrgEdit(org);
    });
  });
}

async function switchCompany(orgId, { silent = false } = {}) {
  if (!orgId || orgId === state.selectedOrgId) {
    fillCompanySelect();
    return;
  }
  const org = state.orgs.find((o) => o.id === orgId);
  if (!org) {
    toast("شرکت یافت نشد", "err");
    fillCompanySelect();
    return;
  }
  state.selectedOrgId = org.id;
  localStorage.setItem("avent_org", org.id);
  state.selectedFyId = "";
  state.fiscalYears = [];
  state.accounts = [];
  state.tafzili = [];
  state.tafziliLinks = [];
  state.journalEntries = [];
  state.repSeq++;
  clearRepView();
  resetJeForm();
  renderScopeBars();
  updateCompanyName();
  renderCompaniesTable();
  try {
    await loadFiscalYears();
    await loadAccounts();
    await loadJournal();
    salesScopeChanged();
    if (!silent) toast(`شرکت «${org.name}» فعال شد`, "ok");
  } catch (e) {
    toast(e.message, "err");
  }
}

async function saveOrganization() {
  const name = ($("orgName")?.value || "").trim();
  if (!name) {
    toast("نام شرکت الزامی است", "err");
    return;
  }
  const editId = $("orgEditId")?.value || state.orgEditId;
  try {
    if (editId) {
      const updated = await api(`/organizations/${editId}`, {
        method: "PATCH",
        body: JSON.stringify({ name }),
      });
      state.orgs = state.orgs.map((o) => (o.id === updated.id ? updated : o));
      toast("نام شرکت به‌روزرسانی شد", "ok");
      resetOrgForm();
      updateCompanyName();
      renderCompaniesTable();
    } else {
      const created = await api("/organizations", {
        method: "POST",
        body: JSON.stringify({ name }),
      });
      state.orgs = [created, ...state.orgs.filter((o) => o.id !== created.id)];
      toast(`شرکت «${created.name}» ایجاد شد`, "ok");
      resetOrgForm();
      const isFirst = state.orgs.length === 1 || !state.selectedOrgId;
      if (isFirst) {
        await switchCompany(created.id, { silent: true });
        showPanel("fiscal");
      } else {
        updateCompanyName();
        renderCompaniesTable();
      }
    }
  } catch (e) {
    toast(e.message, "err");
  }
}

async function loadFiscalYears() {
  if (!state.selectedOrgId) {
    state.fiscalYears = [];
    setActiveFy("");
    renderScopeBars();
    updateDashboard();
    resetFyForm();
    renderFiscalYearsTable();
    return;
  }
  const orgId = state.selectedOrgId;
  const years = await api(`/organizations/${orgId}/fiscal-years`);
  if (orgId !== state.selectedOrgId) return;
  state.fiscalYears = years;
  resolveActiveFy();
  renderScopeBars();
  renderFiscalYearsTable();
  updateDashboard();
}

function fillParentSelect() {
  syncAccForm();
}

function accountById(id) {
  return state.accounts.find((a) => a.id === id) || null;
}

function tafziliById(id) {
  return state.tafzili.find((t) => t.id === id) || null;
}

const tafModeLabel = { floating: "شناور", nested: "زیرمجموعه" };

function isNestedLedger(a) {
  return Boolean(a) && a.level === "ledger" && a.tafzili_mode === "nested";
}

function nestedTafziliOf(ledgerId) {
  return state.tafzili.filter((t) => t.account_id === ledgerId);
}

/* A nested معین accepts only its own تفصیلی; a floating معین only the shared catalog. */
function tafziliAllowedOn(t, ledger) {
  if (!t || !ledger) return false;
  return isNestedLedger(ledger) ? t.account_id === ledger.id : !t.account_id;
}

function childrenOf(parentId) {
  if (!parentId) return state.accounts.filter((a) => !a.parent_id);
  return state.accounts.filter((a) => a.parent_id === parentId);
}

/* Coding tabs: کل (group) · معین (ledger) · تفصیلی (detail, nested under a معین) · شناور (floating catalog). */
function isTafMode(mode) {
  return mode === "detail" || mode === "floating";
}

function tafScopeLedgerId(mode) {
  return mode === "detail" ? ($("accTafParent")?.value || "") : "";
}

function suggestNextCode(parentId, mode) {
  const parent = parentId ? accountById(parentId) : null;
  if (mode === "group") {
    const groups = state.accounts.filter((a) => a.level === "group");
    let max = 0;
    for (const g of groups) {
      const n = Number(g.code);
      if (Number.isFinite(n) && n > max) max = n;
    }
    return String(max > 0 ? max + 1 : 1);
  }
  if (isTafMode(mode)) {
    const ledgerId = tafScopeLedgerId(mode);
    if (mode === "detail" && !ledgerId) return "";
    const scope = ledgerId ? nestedTafziliOf(ledgerId) : state.tafzili.filter((t) => !t.account_id);
    let max = 0;
    for (const t of scope) {
      const n = Number(t.code);
      if (Number.isFinite(n) && n > max) max = n;
    }
    if (ledgerId) return String(max + 1).padStart(3, "0");
    return String(max > 0 ? max + 1 : 1);
  }
  if (!parent) return "";
  const used = new Set(childrenOf(parent.id).map((s) => String(s.code)));
  let i = 1;
  while (used.has(`${parent.code}${String(i).padStart(2, "0")}`)) i += 1;
  return `${parent.code}${String(i).padStart(2, "0")}`;
}

function isCodeTaken(code) {
  const c = String(code || "").trim();
  if (!c) return false;
  const mode = state.accMode || "group";
  if (mode === "ledger") {
    const parent = accountById($("accParent")?.value);
    if (!parent) return false;
    const seg = ledgerSegment({ code: c }, parent);
    return childrenOf(parent.id).some((a) => a.level === "ledger" && ledgerSegment(a, parent) === seg);
  }
  if (mode === "group") {
    return state.accounts.some((a) => a.level === "group" && a.code === c);
  }
  const ledgerId = tafScopeLedgerId(mode);
  if (mode === "detail" && !ledgerId) return false;
  return state.tafzili.some((t) => (t.account_id || "") === ledgerId && t.code === c);
}

function codeTakenMessage() {
  const mode = state.accMode || "group";
  if (mode === "detail") return "کد تفصیلی زیر این معین تکراری است";
  if (mode === "floating") return "کد شناور تکراری است";
  if (mode === "ledger") return "کد معین زیر این حساب کل تکراری است";
  return "کد حساب کل تکراری است";
}

function updateAccCodeMsg() {
  const msg = $("accCodeMsg");
  const code = $("accCode")?.value?.trim() || "";
  if (!msg) return;
  if (!code) {
    msg.classList.add("hidden");
    msg.textContent = "";
    $("accCode")?.classList.remove("input-error");
    return;
  }
  if (isCodeTaken(code)) {
    msg.textContent = codeTakenMessage();
    msg.className = "field-msg";
    $("accCode")?.classList.add("input-error");
  } else {
    msg.textContent = "کد آزاد است";
    msg.className = "field-msg ok";
    $("accCode")?.classList.remove("input-error");
  }
}

function setAccMode(mode) {
  state.accMode = mode;
  document.querySelectorAll(".coa-mode").forEach((btn) => {
    btn.classList.toggle("active", btn.dataset.accMode === mode);
  });
  syncAccForm();
  $("accName")?.focus();
}

function fillTafParentSelect() {
  const sel = $("accTafParent");
  if (!sel) return;
  const options = state.accounts.filter((a) => a.is_active && isNestedLedger(a)).sort(byCode);
  const ctxAcc = accountById(state.accContextId);
  const prev = sel.value || (isNestedLedger(ctxAcc) ? ctxAcc.id : "");
  sel.innerHTML = options.length
    ? `<option value="">انتخاب معین…</option>`
    : `<option value="">معین با تفصیلی زیرمجموعه تعریف نشده</option>`;
  for (const a of options) {
    const opt = document.createElement("option");
    opt.value = a.id;
    opt.textContent = `${codeText(fullAccountCode(a))} — ${a.name}`;
    sel.appendChild(opt);
  }
  let pick = options.some((o) => o.id === prev) ? prev : "";
  if (!pick && options.length === 1) pick = options[0].id;
  sel.value = pick;
}

function syncAccForm() {
  const mode = state.accMode || "group";
  const parentField = $("accParentField");
  const parentSel = $("accParent");
  const label = $("accParentLabel");
  const ctx = $("accContextBar");
  const codeEl = $("accCode");
  if (codeEl) {
    codeEl.placeholder = { group: "کد یکتا", ledger: "کد معین", detail: "کد تفصیلی", floating: "کد شناور" }[mode] || "کد";
  }
  const typeField = $("accTypeField");
  $("accTafModeField")?.classList.toggle("hidden", mode !== "ledger");
  $("accTafParentField")?.classList.toggle("hidden", mode !== "detail");

  if (mode === "group") {
    parentField?.classList.add("hidden");
    typeField?.classList.remove("hidden");
    fillAccTypeSelect(null);
    if (ctx) ctx.classList.add("hidden");
  } else if (isTafMode(mode)) {
    parentField?.classList.add("hidden");
    typeField?.classList.add("hidden");
    if (ctx) ctx.classList.add("hidden");
    if (mode === "detail") fillTafParentSelect();
  } else {
    parentField?.classList.remove("hidden");
    typeField?.classList.remove("hidden");
    if (label) label.textContent = "حساب کل";
    const options = state.accounts.filter((a) => a.is_active && a.level === "group");
    const prev = parentSel.value || state.accContextId;
    parentSel.innerHTML = `<option value="">انتخاب کل…</option>`;
    for (const a of options) {
      const opt = document.createElement("option");
      opt.value = a.id;
      opt.textContent = `${a.code} — ${a.name}`;
      parentSel.appendChild(opt);
    }
    let pick = "";
    if (prev && options.some((o) => o.id === prev)) pick = prev;
    else if (state.accContextId) {
      const ctxAcc = accountById(state.accContextId);
      if (ctxAcc) {
        if (ctxAcc.level === "group") pick = ctxAcc.id;
        else if (ctxAcc.level === "ledger" && ctxAcc.parent_id) pick = ctxAcc.parent_id;
      }
    }
    if (!pick && options.length === 1) pick = options[0].id;
    if (pick) parentSel.value = pick;
    applyParentInference();
  }

  if (codeEl && (!codeEl.value.trim() || codeEl.dataset.suggested === "1")) {
    const parentId = mode === "ledger" ? parentSel.value : "";
    if (mode === "group" || isTafMode(mode) || parentId) {
      codeEl.value = suggestNextCode(parentId || null, mode);
      codeEl.dataset.suggested = "1";
    } else {
      codeEl.value = "";
      codeEl.dataset.suggested = "1";
    }
  }
  updateAccCodeMsg();
  updateAccContextBar();
  renderAccountsTable();
}

function applyParentInference() {
  const mode = state.accMode;
  if (mode === "group" || isTafMode(mode)) return;
  const parent = accountById($("accParent").value);
  fillAccTypeSelect(parent);
  const codeEl = $("accCode");
  if (codeEl && (codeEl.dataset.suggested === "1" || !codeEl.value.trim())) {
    if (parent) {
      codeEl.value = suggestNextCode(parent.id, mode);
      codeEl.dataset.suggested = "1";
    }
  }
  updateAccCodeMsg();
  updateAccContextBar();
}

function updateAccContextBar() {
  const ctx = $("accContextBar");
  if (!ctx) return;
  if (state.accMode === "group" || state.accMode === "floating") {
    ctx.classList.add("hidden");
    return;
  }
  const parent = accountById(state.accMode === "detail" ? $("accTafParent")?.value : $("accParent")?.value);
  if (!parent) {
    ctx.classList.add("hidden");
    return;
  }
  let chain = `${parent.code} — ${parent.name}`;
  if (parent.parent_id) {
    const g = accountById(parent.parent_id);
    if (g) chain = `${g.code} — ${g.name} › ${chain}`;
  }
  ctx.textContent = `زیرمجموعه: ${chain} · نوع حساب: ${accountTypeName(parent)}`;
  ctx.classList.remove("hidden");
}

/* Options are a base nature ("asset") or "ct:<id>" for a custom type. Under a کل only types
   with the کل's nature are offered, and a new معین defaults to the کل's own type. */
function fillAccTypeSelect(parent) {
  const sel = $("accType");
  if (!sel) return;
  const prev = sel.value;
  const parentId = parent?.id || "";
  const parentChanged = sel.dataset.parentId !== parentId;
  sel.dataset.parentId = parentId;
  sel.innerHTML = "";
  const addGroup = (label, options) => {
    if (!options.length) return;
    const og = document.createElement("optgroup");
    og.label = label;
    options.forEach(([text, value]) => og.appendChild(new Option(text, value)));
    sel.appendChild(og);
  };
  const ctOption = (t) => [`${t.name} (ماهیت ${natureLabel[t.nature] || "—"})`, `ct:${t.id}`];
  const inherited = parent?.custom_type_id ? `ct:${parent.custom_type_id}` : "";

  if (parent?.account_type === "custom") {
    /* A معین stays in its کل's custom group. */
    const ct = customTypeById(parent.custom_type_id);
    addGroup("گروه کل", ct ? [ctOption(ct)] : []);
  } else {
    const bases = parent ? [parent.account_type] : Object.keys(typeLabel);
    addGroup("گروه‌های استاندارد", bases.map((b) => [typeLabel[b] || b, b]));
    if (!parent) addGroup("گروه‌های تعریف‌شده", state.customTypes.filter(isIndependentGroup).map(ctOption));
    addGroup("زیرنوع‌ها", state.customTypes
      .filter((t) => !isIndependentGroup(t) && bases.includes(t.base_type))
      .map((t) => [`${t.name} (${typeLabel[t.base_type]} · ماهیت ${natureLabel[t.nature] || "—"})`, `ct:${t.id}`]));
  }
  const values = [...sel.options].map((o) => o.value);
  if (!parentChanged && values.includes(prev)) sel.value = prev;
  else if (values.includes(inherited)) sel.value = inherited;
  else sel.value = values[0] || "";
}

function selectedAccType() {
  const v = $("accType")?.value || "";
  if (v.startsWith("ct:")) {
    const ct = customTypeById(v.slice(3));
    if (ct) return { account_type: ct.base_type, custom_type_id: ct.id };
  }
  return { account_type: v || "asset" };
}

function accFormParent() {
  return state.accMode === "ledger" ? accountById($("accParent")?.value) : null;
}

function resetAccForm(keepMode) {
  if (!keepMode) state.accMode = "group";
  $("accName").value = "";
  const codeEl = $("accCode");
  if (codeEl) {
    codeEl.value = "";
    codeEl.dataset.suggested = "1";
  }
  setAccMode(state.accMode);
  $("accCode")?.focus();
}

const byCode = (a, b) => String(a.code).localeCompare(String(b.code), "en", { numeric: true });

function ledgerSegment(ledger, group) {
  const code = String(ledger.code);
  const g = String(group?.code || "");
  return g && code.length > g.length && code.startsWith(g) ? code.slice(g.length) : code;
}

/* Separator between کل, معین and تفصیلی segments of a full code. */
const CODE_SEP = "-";

/* Full hierarchical code: کل + معین segment (+ تفصیلی), e.g. "100-01-001". */
function fullAccountCode(a) {
  if (!a) return "";
  const parent = a.level === "ledger" && a.parent_id ? accountById(a.parent_id) : null;
  return parent ? `${parent.code}${CODE_SEP}${ledgerSegment(a, parent)}` : String(a.code);
}

function fullTafziliCode(t, ledger) {
  if (!t) return "";
  return ledger ? `${fullAccountCode(ledger)}${CODE_SEP}${t.code}` : String(t.code);
}

/* Ways a user may type a full code: with dashes, with spaces, or run together. */
function codeVariants(full) {
  return [full, full.split(CODE_SEP).join(" "), full.split(CODE_SEP).join("")];
}

/* Multi-segment codes could be reordered by RTL bidi; isolate them as LTR. */
function codeHtml(code) {
  return `<bdi dir="ltr" class="code-full">${escapeHtml(code)}</bdi>`;
}

function codeText(code) {
  return `\u2066${code}\u2069`;
}

/* Chart of accounts in reading order: each کل, then its معین, then تفصیلی under that معین
   (nested ones defined under it, or floating ones already used with it). */
function buildCoaTree() {
  const groups = state.accounts.filter((a) => a.level === "group").sort(byCode);
  const groupIds = new Set(groups.map((g) => g.id));
  const ledgersByGroup = new Map();
  const orphanLedgers = [];
  for (const a of state.accounts) {
    if (a.level !== "ledger") continue;
    if (a.parent_id && groupIds.has(a.parent_id)) {
      if (!ledgersByGroup.has(a.parent_id)) ledgersByGroup.set(a.parent_id, []);
      ledgersByGroup.get(a.parent_id).push(a);
    } else {
      orphanLedgers.push(a);
    }
  }
  const tafByLedger = new Map();
  const addTaf = (ledgerId, t) => {
    if (!tafByLedger.has(ledgerId)) tafByLedger.set(ledgerId, []);
    tafByLedger.get(ledgerId).push(t);
  };
  for (const t of state.tafzili) {
    if (t.account_id) addTaf(t.account_id, t);
  }
  for (const link of state.tafziliLinks) {
    const t = tafziliById(link.tafzili_id);
    if (t && !t.account_id) addTaf(link.account_id, t);
  }

  const rows = [];
  const pushLedger = (ledger, group, groupRow) => {
    const path = group ? [group.code, ledgerSegment(ledger, group)] : [ledger.code];
    const ledgerRow = { kind: "account", acc: ledger, depth: 1, path, parents: groupRow ? [groupRow] : [] };
    rows.push(ledgerRow);
    for (const t of (tafByLedger.get(ledger.id) || []).sort(byCode)) {
      rows.push({
        kind: "tafzili", taf: t, ledger, depth: 2,
        path: [...path, t.code],
        parents: [...ledgerRow.parents, ledgerRow],
      });
    }
  };
  for (const g of groups) {
    const groupRow = { kind: "account", acc: g, depth: 0, path: [g.code], parents: [] };
    rows.push(groupRow);
    for (const l of (ledgersByGroup.get(g.id) || []).sort(byCode)) pushLedger(l, g, groupRow);
  }
  for (const l of orphanLedgers.sort(byCode)) pushLedger(l, null, null);
  return rows;
}

function coaRowText(row) {
  const item = row.kind === "tafzili" ? row.taf : row.acc;
  const level = row.kind === "tafzili" ? tafziliKindLabel(row.taf) : levelLabel[row.acc.level];
  const type = row.kind === "tafzili" ? "" : `${accountTypeName(row.acc)} ${typeLabel[row.acc.account_type] || ""}`;
  return normalizeSearch([...codeVariants(row.path.join(CODE_SEP)), item.code, item.name, type, level].join(" "));
}

/* Search keeps tree order and shows the parents of every match for context. */
function filteredCoaRows() {
  const rows = buildCoaTree();
  const q = normalizeSearch(state.accSearch);
  if (!q) return rows;
  const visible = new Set();
  for (const row of rows) {
    if (!coaRowText(row).includes(q)) continue;
    visible.add(row);
    row.parents.forEach((p) => visible.add(p));
  }
  return rows.filter((row) => visible.has(row));
}

function coaPathHtml(path) {
  const parents = path.slice(0, -1).map((s) => escapeHtml(s)).join(CODE_SEP);
  const own = escapeHtml(path[path.length - 1]);
  return `<bdi dir="ltr" class="coa-path">${parents ? `<span class="coa-seg-parent">${parents}${CODE_SEP}</span>` : ""}<strong>${own}</strong></bdi>`;
}

function tafziliScopeText(t) {
  if (!t.account_id) return "شناور";
  const ledger = accountById(t.account_id);
  return ledger ? `زیر ${codeText(fullAccountCode(ledger))} — ${ledger.name}` : "زیرمجموعه";
}

function tafziliScopeHtml(t) {
  return `<span class="muted">${escapeHtml(tafziliScopeText(t))}</span>`;
}

function tafziliOfMode(mode) {
  return state.tafzili.filter((t) => (mode === "detail" ? Boolean(t.account_id) : !t.account_id));
}

function filteredTafzili(mode) {
  const q = normalizeSearch(state.accSearch);
  const all = tafziliOfMode(mode).sort(byCode);
  if (!q) return all;
  return all.filter((t) => normalizeSearch(`${t.code} ${t.name} ${tafziliScopeText(t)}`).includes(q));
}

function tafziliKindLabel(t) {
  return t.account_id ? "تفصیلی" : "شناور";
}

function renderTafziliTable() {
  const tbody = $("accTableBody");
  const empty = $("accEmpty");
  const count = $("accCount");
  if (!tbody) return;
  tbody.innerHTML = "";
  const mode = state.accMode;
  const total = tafziliOfMode(mode).length;
  const rows = filteredTafzili(mode);
  if (count) {
    count.textContent = total ? `${formatNum(rows.length)} از ${formatNum(total)}` : "";
  }
  if (!total) {
    empty.textContent = mode === "detail"
      ? "تفصیلی ثبت نشده — اول یک معین با نوع «زیرمجموعه» بسازید، بعد زیر آن تفصیلی تعریف کنید"
      : "شناور ثبت نشده — کدهای شناور روی هر معین شناور قابل استفاده‌اند";
    empty.classList.remove("hidden");
    return;
  }
  if (!rows.length) {
    empty.textContent = "موردی یافت نشد";
    empty.classList.remove("hidden");
    return;
  }
  empty.classList.add("hidden");
  for (const t of rows) {
    const tr = document.createElement("tr");
    tr.className = `coa-row level-detail${t.is_active ? "" : " row-inactive"}`;
    tr.dataset.id = t.id;
    tr.innerHTML = `
      <td class="num coa-code"><strong>${escapeHtml(t.code)}</strong></td>
      <td class="coa-name">${escapeHtml(t.name)}</td>
      <td>${t.account_id ? tafziliScopeHtml(t) : "—"}</td>
      <td><span class="badge level-detail">${tafziliKindLabel(t)}</span></td>
      <td class="col-actions">
        <div class="actions">
          <button type="button" class="small secondary" data-taf-edit="${t.id}">ویرایش</button>
          ${t.is_active
            ? `<button type="button" class="small secondary" data-taf-deactivate="${t.id}">غیرفعال</button>`
            : `<button type="button" class="small" data-taf-activate="${t.id}">فعال</button>`}
          <button type="button" class="small danger" data-taf-delete="${t.id}">حذف</button>
        </div>
      </td>`;
    tbody.appendChild(tr);
  }
  tbody.querySelectorAll("[data-taf-edit]").forEach((btn) => {
    btn.addEventListener("click", (e) => {
      e.stopPropagation();
      openCodeEdit("taf", btn.getAttribute("data-taf-edit"));
    });
  });
  tbody.querySelectorAll("[data-taf-deactivate]").forEach((btn) => {
    btn.addEventListener("click", async (e) => {
      e.stopPropagation();
      try {
        await api(`/tafzili/${btn.getAttribute("data-taf-deactivate")}`, {
          method: "PATCH",
          body: JSON.stringify({ is_active: false }),
        });
        toast("کد غیرفعال شد", "ok");
        await loadTafzili();
      } catch (err) { toast(err.message, "err"); }
    });
  });
  tbody.querySelectorAll("[data-taf-activate]").forEach((btn) => {
    btn.addEventListener("click", async (e) => {
      e.stopPropagation();
      try {
        await api(`/tafzili/${btn.getAttribute("data-taf-activate")}`, {
          method: "PATCH",
          body: JSON.stringify({ is_active: true }),
        });
        toast("کد فعال شد", "ok");
        await loadTafzili();
      } catch (err) { toast(err.message, "err"); }
    });
  });
  tbody.querySelectorAll("[data-taf-delete]").forEach((btn) => {
    btn.addEventListener("click", (e) => {
      e.stopPropagation();
      const id = btn.getAttribute("data-taf-delete");
      const t = state.tafzili.find((x) => x.id === id);
      const kind = t ? tafziliKindLabel(t) : "تفصیلی";
      confirmAction({
        title: `حذف ${kind}`,
        message: `${kind} «${t?.code || ""} — ${t?.name || ""}» حذف شود؟\nاگر سند خورده باشد حذف ممکن نیست.`,
        okText: `حذف ${kind}`,
        onConfirm: async () => {
          try {
            await api(`/tafzili/${id}`, { method: "DELETE" });
            toast(`${kind} حذف شد`, "ok");
            await loadTafzili();
          } catch (err) { toast(err.message, "err"); }
        },
      });
    });
  });
}

function renderAccountsTable() {
  if (isTafMode(state.accMode)) {
    renderTafziliTable();
    return;
  }
  const tbody = $("accTableBody");
  const empty = $("accEmpty");
  const count = $("accCount");
  if (!tbody) return;
  tbody.innerHTML = "";
  const rows = filteredCoaRows();
  const accountRows = rows.filter((r) => r.kind === "account").length;
  if (count) {
    count.textContent = state.accounts.length
      ? `${formatNum(accountRows)} از ${formatNum(state.accounts.length)} حساب`
      : "";
  }
  if (!state.accounts.length) {
    empty.textContent = "حسابی ثبت نشده — با تعریف «کل» شروع کنید";
    empty.classList.remove("hidden");
    return;
  }
  if (!rows.length) {
    empty.textContent = "موردی یافت نشد";
    empty.classList.remove("hidden");
    return;
  }
  empty.classList.add("hidden");

  const hasChildren = new Set([
    ...state.accounts.filter((a) => a.parent_id).map((a) => a.parent_id),
    ...state.tafzili.filter((t) => t.account_id).map((t) => t.account_id),
  ]);

  for (const row of rows) {
    const tr = document.createElement("tr");
    if (row.kind === "tafzili") {
      const t = row.taf;
      tr.className = `coa-taf level-detail${t.is_active ? "" : " row-inactive"}`;
      tr.innerHTML = `
        <td class="num coa-code tree-pad-2">${coaPathHtml(row.path)}</td>
        <td class="coa-name">${escapeHtml(t.name)}</td>
        <td>—</td>
        <td><span class="badge level-detail">${tafziliKindLabel(t)}</span></td>
        <td class="col-actions"><div class="actions"><button type="button" class="small secondary" data-taf-edit="${t.id}">ویرایش</button></div></td>`;
      tbody.appendChild(tr);
      continue;
    }
    const a = row.acc;
    tr.className = `coa-row level-${a.level}${a.is_active ? "" : " row-inactive"}${state.accSelectedId === a.id ? " row-selected" : ""}`;
    tr.dataset.id = a.id;
    const isLedger = a.level === "ledger";
    const canChild = a.is_active && (a.level === "group" || isNestedLedger(a));
    const childLabel = isLedger ? "+ تفصیلی" : "+ زیرمجموعه";
    tr.innerHTML = `
      <td class="num coa-code tree-pad-${row.depth}">${coaPathHtml(row.path)}</td>
      <td class="coa-name">${escapeHtml(a.name)}</td>
      <td>${accountTypeBadge(a)}</td>
      <td>
        <span class="badge level-${escapeHtml(a.level)}">${levelLabel[a.level] || a.level}</span>
        ${isLedger ? `<span class="muted" title="نوع تفصیلی این معین">· تفصیلی ${tafModeLabel[a.tafzili_mode] || tafModeLabel.floating}</span>` : ""}
      </td>
      <td class="col-actions">
        <div class="actions">
          ${canChild ? `<button type="button" class="small" data-add-child="${a.id}" title="افزودن زیرمجموعه">${childLabel}</button>` : ""}
          <button type="button" class="small secondary" data-acc-edit="${a.id}">ویرایش</button>
          ${isLedger ? `<button type="button" class="small secondary" data-taf-mode="${a.id}" title="تغییر نوع تفصیلی">${isNestedLedger(a) ? "→ شناور" : "→ زیرمجموعه"}</button>` : ""}
          ${a.is_active
            ? `<button type="button" class="small secondary" data-deactivate="${a.id}">غیرفعال</button>`
            : `<button type="button" class="small" data-activate="${a.id}">فعال</button>`}
          <button type="button" class="small danger" data-delete="${a.id}" ${hasChildren.has(a.id) ? "disabled title=\"دارای زیرمجموعه\"" : ""}>حذف</button>
        </div>
      </td>`;
    tbody.appendChild(tr);
  }

  tbody.querySelectorAll("tr.coa-row").forEach((tr) => {
    tr.addEventListener("click", (e) => {
      if (e.target.closest("button")) return;
      state.accSelectedId = tr.dataset.id;
      state.accContextId = tr.dataset.id;
      renderAccountsTable();
    });
  });

  tbody.querySelectorAll("[data-acc-edit]").forEach((btn) => {
    btn.addEventListener("click", (e) => {
      e.stopPropagation();
      openCodeEdit("acc", btn.getAttribute("data-acc-edit"));
    });
  });
  tbody.querySelectorAll("[data-taf-edit]").forEach((btn) => {
    btn.addEventListener("click", (e) => {
      e.stopPropagation();
      openCodeEdit("taf", btn.getAttribute("data-taf-edit"));
    });
  });

  tbody.querySelectorAll("[data-add-child]").forEach((btn) => {
    btn.addEventListener("click", (e) => {
      e.stopPropagation();
      const acc = accountById(btn.getAttribute("data-add-child"));
      if (!acc) return;
      state.accContextId = acc.id;
      state.accSelectedId = acc.id;
      if (acc.level === "group") setAccMode("ledger");
      else if (isNestedLedger(acc)) {
        const sel = $("accTafParent");
        if (sel) sel.value = "";
        setAccMode("detail");
      }
      $("accName").value = "";
      const codeEl = $("accCode");
      if (codeEl) {
        codeEl.value = "";
        codeEl.dataset.suggested = "1";
      }
      syncAccForm();
      $("accName")?.focus();
    });
  });

  tbody.querySelectorAll("[data-taf-mode]").forEach((btn) => {
    btn.addEventListener("click", (e) => {
      e.stopPropagation();
      const acc = accountById(btn.getAttribute("data-taf-mode"));
      if (!acc) return;
      const next = isNestedLedger(acc) ? "floating" : "nested";
      confirmAction({
        title: "تغییر نوع تفصیلی",
        message: `تفصیلی معین «${acc.code} — ${acc.name}» ${tafModeLabel[next]} شود؟\n`
          + (next === "nested"
            ? "از این پس فقط تفصیلی‌هایی که زیر همین معین تعریف شوند روی آن سند می‌خورند."
            : "از این پس فقط تفصیلی‌های کاتالوگ مشترک روی این معین سند می‌خورند.")
          + "\nاگر معین تفصیلی زیرمجموعه دارد یا با تفصیلی سند خورده، تغییر ممکن نیست.",
        okText: "تغییر",
        onConfirm: async () => {
          try {
            await api(`/accounts/${acc.id}`, {
              method: "PATCH",
              body: JSON.stringify({ tafzili_mode: next }),
            });
            toast(`تفصیلی معین ${tafModeLabel[next]} شد`, "ok");
            await loadAccounts();
          } catch (err) { toast(err.message, "err"); }
        },
      });
    });
  });

  tbody.querySelectorAll("[data-deactivate]").forEach((btn) => {
    btn.addEventListener("click", async (e) => {
      e.stopPropagation();
      try {
        await api(`/accounts/${btn.getAttribute("data-deactivate")}`, {
          method: "PATCH",
          body: JSON.stringify({ is_active: false }),
        });
        toast("حساب غیرفعال شد", "ok");
        await loadAccounts();
      } catch (err) { toast(err.message, "err"); }
    });
  });
  tbody.querySelectorAll("[data-activate]").forEach((btn) => {
    btn.addEventListener("click", async (e) => {
      e.stopPropagation();
      try {
        await api(`/accounts/${btn.getAttribute("data-activate")}`, {
          method: "PATCH",
          body: JSON.stringify({ is_active: true }),
        });
        toast("حساب فعال شد", "ok");
        await loadAccounts();
      } catch (err) { toast(err.message, "err"); }
    });
  });
  tbody.querySelectorAll("[data-delete]").forEach((btn) => {
    btn.addEventListener("click", (e) => {
      e.stopPropagation();
      const id = btn.getAttribute("data-delete");
      const acc = accountById(id);
      if (!acc) return;
      confirmAction({
        title: "حذف حساب",
        message: `حساب «${acc.code} — ${acc.name}» حذف شود؟\nاگر سند خورده باشد حذف ممکن نیست.`,
        okText: "حذف حساب",
        onConfirm: async () => {
          try {
            await api(`/accounts/${id}`, { method: "DELETE" });
            toast("حساب حذف شد", "ok");
            if (state.accSelectedId === id) state.accSelectedId = "";
            if (state.accContextId === id) state.accContextId = "";
            await loadAccounts();
          } catch (err) { toast(err.message, "err"); }
        },
      });
    });
  });
}

async function loadTafzili() {
  if (!state.selectedOrgId) {
    state.tafzili = [];
    if (isTafMode(state.accMode)) renderAccountsTable();
    refreshJeAccountSelects();
    return;
  }
  const orgId = state.selectedOrgId;
  const [taf, links] = await Promise.all([
    api(`/organizations/${orgId}/tafzili`),
    api(`/organizations/${orgId}/tafzili/ledger-links`),
  ]);
  if (orgId !== state.selectedOrgId) return;
  state.tafzili = taf;
  state.tafziliLinks = links || [];
  renderAccountsTable();
  refreshJeAccountSelects();
  fillRepAccounts();
}

async function loadTafziliLinks() {
  if (!state.selectedOrgId) return;
  const orgId = state.selectedOrgId;
  const links = await api(`/organizations/${orgId}/tafzili/ledger-links`);
  if (orgId !== state.selectedOrgId) return;
  state.tafziliLinks = links || [];
  renderAccountsTable();
}

async function loadAccounts() {
  if (!state.selectedOrgId) {
    state.accounts = [];
    state.customTypes = [];
    state.tafzili = [];
    syncAccForm();
    updateDashboard();
    return;
  }
  const orgId = state.selectedOrgId;
  const [accounts, customTypes, taf, links] = await Promise.all([
    api(`/organizations/${orgId}/accounts`),
    api(`/organizations/${orgId}/account-types`),
    api(`/organizations/${orgId}/tafzili`),
    api(`/organizations/${orgId}/tafzili/ledger-links`),
  ]);
  if (orgId !== state.selectedOrgId) return;
  state.accounts = accounts;
  state.customTypes = customTypes || [];
  state.tafzili = taf;
  state.tafziliLinks = links || [];
  syncAccForm();
  refreshJeAccountSelects();
  fillRepAccounts();
  updateDashboard();
}

/* Edit dialog for the code and name of a کل/معین (kind "acc") or تفصیلی/شناور (kind "taf").
   Parent segments are shown as a fixed prefix; only this level's own segment is edited. */
let codeEditTarget = null;

function openCodeEdit(kind, id) {
  let title, prefix = "", code, name, hint, customTypeId = "";
  const typeField = $("codeEditTypeField");
  typeField?.classList.toggle("hidden", kind !== "acc");
  if (kind === "acc") {
    const a = accountById(id);
    if (!a) return;
    if (a.account_type === "custom") typeField?.classList.add("hidden");
    customTypeId = a.custom_type_id || "";
    const typeSel = $("codeEditType");
    if (typeSel) {
      typeSel.innerHTML = "";
      typeSel.appendChild(new Option(`${typeLabel[a.account_type] || a.account_type} (پایه)`, ""));
      state.customTypes
        .filter((t) => t.base_type === a.account_type)
        .forEach((t) => typeSel.appendChild(new Option(`${t.name} (ماهیت ${natureLabel[t.nature] || "—"})`, t.id)));
      typeSel.value = customTypeId;
    }
    const parent = a.level === "ledger" && a.parent_id ? accountById(a.parent_id) : null;
    title = `ویرایش ${levelLabel[a.level] || "حساب"}`;
    prefix = parent ? `${parent.code}${CODE_SEP}` : "";
    code = parent ? ledgerSegment(a, parent) : String(a.code);
    name = a.name;
    hint = a.level === "group"
      ? "با تغییر کد کل، کد کامل همه معین‌ها و تفصیلی‌های زیر آن هم عوض می‌شود. اسناد ثبت‌شده سر جایشان می‌مانند."
      : "اسناد ثبت‌شده به همین حساب وصل می‌مانند؛ فقط کد و نام نمایشی عوض می‌شود.";
  } else {
    const t = tafziliById(id);
    if (!t) return;
    const ledger = t.account_id ? accountById(t.account_id) : null;
    title = `ویرایش ${tafziliKindLabel(t)}`;
    prefix = ledger ? `${fullAccountCode(ledger)}${CODE_SEP}` : "";
    code = String(t.code);
    name = t.name;
    hint = ledger
      ? "کد تفصیلی زیر همین معین باید یکتا باشد. اسناد ثبت‌شده سر جایشان می‌مانند."
      : "کد شناور باید یکتا باشد. اسناد ثبت‌شده سر جایشان می‌مانند.";
  }
  codeEditTarget = { kind, id, code, name, customTypeId };
  $("codeEditTitle").textContent = title;
  $("codeEditHint").textContent = hint;
  $("codeEditPrefix").textContent = prefix;
  $("codeEditCode").value = code;
  $("codeEditName").value = name;
  $("codeEditMsg").classList.add("hidden");
  $("codeEditModal").classList.remove("hidden");
  $("codeEditCode").focus();
  $("codeEditCode").select();
}

function closeCodeEdit() {
  $("codeEditModal")?.classList.add("hidden");
  codeEditTarget = null;
}

async function saveCodeEdit() {
  const target = codeEditTarget;
  if (!target) return;
  const msg = $("codeEditMsg");
  const code = latinDigits($("codeEditCode").value).trim();
  const name = $("codeEditName").value.trim();
  const fail = (text) => {
    msg.textContent = text;
    msg.classList.remove("hidden");
  };
  if (!code) return fail("کد را وارد کنید");
  if (code.includes(CODE_SEP) && target.kind === "acc") return fail(`کد حساب نباید «${CODE_SEP}» داشته باشد`);
  if (!name) return fail("نام را وارد کنید");
  const body = {};
  if (code !== target.code) body.code = code;
  if (name !== target.name) body.name = name;
  if (target.kind === "acc") {
    const ct = $("codeEditType")?.value || "";
    if (ct !== target.customTypeId) body.custom_type_id = ct;
  }
  if (!Object.keys(body).length) {
    closeCodeEdit();
    return;
  }
  const btn = $("codeEditSave");
  btn.disabled = true;
  try {
    await api(target.kind === "acc" ? `/accounts/${target.id}` : `/tafzili/${target.id}`, {
      method: "PATCH",
      body: JSON.stringify(body),
    });
    closeCodeEdit();
    toast("ویرایش ذخیره شد", "ok");
    await loadAccounts();
    renderAccountsTable();
  } catch (e) {
    fail(e.message);
  } finally {
    btn.disabled = false;
  }
}

/* ——— Custom account types dialog ——— */
async function loadCustomTypes() {
  if (!state.selectedOrgId) return;
  const orgId = state.selectedOrgId;
  const list = await api(`/organizations/${orgId}/account-types`);
  if (orgId !== state.selectedOrgId) return;
  state.customTypes = list || [];
}

function openTypesModal() {
  if (!state.selectedOrgId) {
    toast("ابتدا شرکت را انتخاب کنید", "err");
    return;
  }
  resetTypesForm();
  renderTypesList();
  $("typesModal").classList.remove("hidden");
  $("typesName").focus();
}

function closeTypesModal() {
  $("typesModal")?.classList.add("hidden");
  resetTypesForm();
  $("accType")?.focus();
}

function resetTypesForm() {
  state.typesEditId = "";
  $("typesName").value = "";
  $("typesNature").value = "none";
  $("typesSave").textContent = "افزودن";
  $("typesCancelEdit").classList.add("hidden");
  $("typesMsg").classList.add("hidden");
}

function startTypeEdit(id) {
  const t = customTypeById(id);
  if (!t) return;
  state.typesEditId = t.id;
  $("typesName").value = t.name;
  $("typesNature").value = t.nature || baseNature[t.base_type] || "none";
  $("typesSave").textContent = "ذخیره";
  $("typesCancelEdit").classList.remove("hidden");
  $("typesMsg").classList.add("hidden");
  $("typesName").focus();
  $("typesName").select();
}

function renderTypesList() {
  const ul = $("typesList");
  if (!ul) return;
  if (!state.customTypes.length) {
    ul.innerHTML = `<li class="types-empty">هنوز گروه سفارشی تعریف نشده است</li>`;
    return;
  }
  ul.innerHTML = state.customTypes.map((t) => `
    <li class="types-item${state.typesEditId === t.id ? " is-editing" : ""}">
      <span class="types-name">${escapeHtml(t.name)}</span>
      <span class="badge type-${escapeHtml(t.base_type)}">${escapeHtml(customTypeGroupLabel(t))}</span>
      <span class="badge nature-${escapeHtml(t.nature)}" title="ماهیت">${natureLabel[t.nature] || t.nature}</span>
      <span class="muted types-usage">${t.usage_count ? `${formatNum(t.usage_count)} حساب` : "بدون حساب"}</span>
      <span class="actions">
        <button type="button" class="small secondary" data-type-edit="${t.id}">ویرایش</button>
        <button type="button" class="small danger" data-type-delete="${t.id}" ${t.usage_count ? "disabled title=\"روی حساب‌ها استفاده شده\"" : ""}>حذف</button>
      </span>
    </li>`).join("");
  ul.querySelectorAll("[data-type-edit]").forEach((btn) => {
    btn.addEventListener("click", () => {
      startTypeEdit(btn.dataset.typeEdit);
      renderTypesList();
    });
  });
  ul.querySelectorAll("[data-type-delete]").forEach((btn) => {
    btn.addEventListener("click", () => {
      const t = customTypeById(btn.dataset.typeDelete);
      if (!t) return;
      confirmAction({
        title: "حذف گروه حساب",
        message: `گروه «${t.name}» حذف شود؟`,
        okText: "حذف",
        onConfirm: async () => {
          try {
            await api(`/account-types/${t.id}`, { method: "DELETE" });
            toast("گروه حذف شد", "ok");
            if (state.typesEditId === t.id) resetTypesForm();
            await afterTypesChange();
          } catch (e) { toast(e.message, "err"); }
        },
      });
    });
  });
}

async function afterTypesChange(selectId = "") {
  await loadCustomTypes();
  renderTypesList();
  fillAccTypeSelect(accFormParent());
  const sel = $("accType");
  if (selectId && sel && [...sel.options].some((o) => o.value === `ct:${selectId}`)) sel.value = `ct:${selectId}`;
  renderAccountsTable();
}

async function saveCustomType() {
  const msg = $("typesMsg");
  const name = $("typesName").value.trim();
  const nature = $("typesNature").value;
  if (!name) {
    msg.textContent = "نام گروه را وارد کنید";
    msg.className = "field-msg";
    $("typesName").focus();
    return;
  }
  const editing = customTypeById(state.typesEditId);
  const btn = $("typesSave");
  btn.disabled = true;
  try {
    if (editing) {
      const body = {};
      if (name !== editing.name) body.name = name;
      if (nature !== editing.nature) body.nature = nature;
      if (Object.keys(body).length) {
        await api(`/account-types/${editing.id}`, { method: "PATCH", body: JSON.stringify(body) });
        toast("گروه ذخیره شد", "ok");
      }
      resetTypesForm();
      await afterTypesChange();
    } else {
      const created = await api(`/organizations/${state.selectedOrgId}/account-types`, {
        method: "POST",
        body: JSON.stringify({ name, base_type: "custom", nature }),
      });
      toast(`گروه «${created.name}» اضافه شد`, "ok");
      resetTypesForm();
      await afterTypesChange(created.id);
    }
    $("typesName").focus();
  } catch (e) {
    msg.textContent = e.message;
    msg.className = "field-msg";
  } finally {
    btn.disabled = false;
  }
}

let confirmResolver = null;
function confirmAction({ title, message, okText, onConfirm }) {
  const modal = $("confirmModal");
  $("confirmTitle").textContent = title || "تأیید";
  $("confirmMessage").textContent = message || "";
  $("confirmOkBtn").textContent = okText || "تأیید";
  modal.classList.remove("hidden");
  confirmResolver = onConfirm;
  $("confirmOkBtn").focus();
}
function closeConfirm() {
  $("confirmModal")?.classList.add("hidden");
  confirmResolver = null;
}

async function submitAccount() {
  if (!state.selectedOrgId) {
    toast("خطا در بارگذاری شرکت", "err");
    return;
  }
  const mode = state.accMode;
  const code = $("accCode").value.trim();
  const name = $("accName").value.trim();
  if (!code || !name) {
    toast("کد و نام الزامی است", "err");
    return;
  }
  if (isCodeTaken(code)) {
    toast(codeTakenMessage(), "err");
    $("accCode").focus();
    return;
  }
  if (isTafMode(mode)) {
    const tafBody = { code, name };
    const ledgerId = tafScopeLedgerId(mode);
    if (mode === "detail") {
      if (!ledgerId) {
        toast("معین را انتخاب کنید", "err");
        $("accTafParent")?.focus();
        return;
      }
      tafBody.account_id = ledgerId;
    }
    try {
      const created = await api(`/organizations/${state.selectedOrgId}/tafzili`, {
        method: "POST",
        body: JSON.stringify(tafBody),
      });
      toast(`${mode === "detail" ? "تفصیلی" : "شناور"} «${created.code}» ذخیره شد`, "ok");
      $("accName").value = "";
      const codeEl = $("accCode");
      if (codeEl) {
        codeEl.value = "";
        codeEl.dataset.suggested = "1";
      }
      await loadTafzili();
      syncAccForm();
      $("accName")?.focus();
    } catch (e) { toast(e.message, "err"); }
    return;
  }
  const body = {
    code,
    name,
    ...selectedAccType(),
    level: mode,
  };
  if (mode !== "group") {
    const parentId = $("accParent").value;
    if (!parentId) {
      toast("حساب کل را انتخاب کنید", "err");
      return;
    }
    body.parent_id = parentId;
    const parent = accountById(parentId);
    if (parent) body.account_type = parent.account_type;
    body.tafzili_mode = $("accTafMode")?.value || "floating";
  }
  try {
    const created = await api(`/organizations/${state.selectedOrgId}/accounts`, {
      method: "POST",
      body: JSON.stringify(body),
    });
    toast(`${levelLabel[mode]} «${created.code}» ذخیره شد`, "ok");
    state.accContextId = created.id;
    state.accSelectedId = created.id;
    $("accName").value = "";
    const codeEl = $("accCode");
    if (codeEl) {
      codeEl.value = "";
      codeEl.dataset.suggested = "1";
    }
    // Stay on same mode for rapid entry of siblings (esp. detail)
    await loadAccounts();
    $("accName")?.focus();
  } catch (e) { toast(e.message, "err"); }
}

function escapeHtml(s) {
  return String(s)
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;");
}

function activeTafzili() {
  return state.tafzili.filter((t) => t.is_active);
}

function postableAccounts() {
  return state.accounts.filter((a) => a.is_active && a.is_postable);
}

/* Journal-line pickers hold only the code; the full name is shown beneath the input
   so long names are never cut off. */
function setLineCaption(input, name) {
  const cap = input.closest(".acc-combo")?.querySelector(".acc-name");
  if (cap) cap.textContent = name || "";
}

function setLinePick(input, code, name) {
  input.value = code ? codeText(code) : "";
  input.title = code ? `${code} — ${name}` : "";
  setLineCaption(input, name);
}

function setLineAccount(input, a) {
  setLinePick(input, a ? fullAccountCode(a) : "", a?.name || "");
  input.dataset.accountId = a ? a.id : "";
}

function setLineTafzili(input, t, ledger) {
  setLinePick(input, t ? fullTafziliCode(t, ledger) : "", t?.name || "");
  input.dataset.tafziliId = t ? t.id : "";
}

function focusField(el) {
  if (!el) return;
  el.focus();
  if (el.value) el.select?.();
}

function lineLedger(input) {
  const accId = input.closest(".je-line")?.querySelector(".je-acc-input")?.dataset.accountId || "";
  return accId ? accountById(accId) : null;
}

function tafziliOptionsFor(ledger) {
  if (!ledger) return [];
  return activeTafzili().filter((t) => tafziliAllowedOn(t, ledger)).sort(byCode);
}

/* Keep a line's تفصیلی consistent with its معین after the معین changes. */
function syncLineTafzili(row) {
  const input = row.querySelector(".je-taf-input");
  if (!input) return;
  const ledger = lineLedger(input);
  input.placeholder = !ledger ? "تفصیلی / شناور (اختیاری)…"
    : !tafziliOptionsFor(ledger).length ? "بدون تفصیلی"
      : isNestedLedger(ledger) ? "تفصیلی (اختیاری)…" : "شناور (اختیاری)…";
  const t = tafziliById(input.dataset.tafziliId);
  if (t && ledger && !tafziliAllowedOn(t, ledger)) setLineTafzili(input, null);
  else if (t) setLineTafzili(input, t, ledger);
}

function tafziliCodeKeys(t, ledger) {
  return [String(t.code), ...codeVariants(fullTafziliCode(t, ledger))].map(normalizeSearch);
}

function findTafziliByQuery(q, list, ledger) {
  const nq = normalizeSearch(q);
  if (!nq) return null;
  const exact = list.find((t) => tafziliCodeKeys(t, ledger).includes(nq));
  if (exact) return exact;
  const starts = list.filter((t) => tafziliCodeKeys(t, ledger).some((k) => k.startsWith(nq)) || normalizeSearch(t.name).startsWith(nq));
  if (starts.length === 1) return starts[0];
  const contains = list.filter((t) => normalizeSearch(`${tafziliCodeKeys(t, ledger).join(" ")} ${t.name}`).includes(nq));
  return contains.length === 1 ? contains[0] : null;
}

/* Exact code first, then code prefix, then name prefix, then any match. */
function rankMatches(list, nq, codeKeys, text) {
  const scored = [];
  for (const item of list) {
    const keys = codeKeys(item);
    const name = normalizeSearch(text(item));
    let rank;
    if (keys.includes(nq)) rank = 0;
    else if (keys.some((k) => k.startsWith(nq))) rank = 1;
    else if (name.startsWith(nq)) rank = 2;
    else if (`${keys.join(" ")} ${name}`.includes(nq)) rank = 3;
    else continue;
    scored.push({ item, rank });
  }
  return scored.sort((a, b) => a.rank - b.rank).slice(0, 12).map((s) => s.item);
}

function filterTafziliQuery(q, list, ledger) {
  const nq = normalizeSearch(q);
  if (!nq) return list.slice(0, 12);
  return rankMatches(list, nq, (t) => tafziliCodeKeys(t, ledger), (t) => t.name);
}

/* Codes a user may type for an account: own code or any form of its full code. */
function accountCodeKeys(a) {
  return [String(a.code), ...codeVariants(fullAccountCode(a))].map(normalizeSearch);
}

function findAccountByQuery(q, list = postableAccounts()) {
  const nq = normalizeSearch(q);
  if (!nq) return null;
  const exact = list.find((a) => accountCodeKeys(a).includes(nq));
  if (exact) return exact;
  const starts = list.filter((a) => accountCodeKeys(a).some((k) => k.startsWith(nq)) || normalizeSearch(a.name).startsWith(nq));
  if (starts.length === 1) return starts[0];
  const contains = list.filter((a) => {
    const hay = normalizeSearch(`${accountCodeKeys(a).join(" ")} ${a.name}`);
    return hay.includes(nq);
  });
  return contains.length === 1 ? contains[0] : null;
}

function filterAccountsQuery(q, list = postableAccounts()) {
  const nq = normalizeSearch(q);
  if (!nq) return list.slice(0, 12);
  return rankMatches(list, nq, accountCodeKeys, (a) => `${a.name} ${accountTypeName(a)}`);
}

function closeAllAccSuggest() {
  document.querySelectorAll(".acc-suggest").forEach((el) => el.classList.add("hidden"));
}

/* Code/name picker on a journal line.
   Enter picks the highlighted suggestion (or the typed code) and moves to the next field;
   on an already-picked or empty optional field it just moves on. */
function bindLineCombo(input, cfg) {
  const list = input.closest(".acc-combo").querySelector(".acc-suggest");
  let activeIdx = -1;
  const isOpen = () => !list.classList.contains("hidden");
  const hide = () => list.classList.add("hidden");
  const items = () => [...list.querySelectorAll(".acc-suggest-item")];
  const selected = () => cfg.byId(input.dataset[cfg.idKey]);
  const validate = cfg.validate || validateJeForm;

  function highlight() {
    const els = items();
    els.forEach((el, i) => el.classList.toggle("active", i === activeIdx));
    els[activeIdx]?.scrollIntoView({ block: "nearest" });
  }

  function suggest() {
    const found = cfg.filter(input.value);
    list.innerHTML = found.length ? "" : `<div class="acc-suggest-empty">${cfg.emptyMsg()}</div>`;
    found.forEach((item) => {
      const div = document.createElement("div");
      div.className = "acc-suggest-item";
      div.dataset.id = item.id;
      div.innerHTML = cfg.itemHtml(item);
      div.addEventListener("mousedown", (e) => {
        e.preventDefault();
        pick(item, true);
      });
      list.appendChild(div);
    });
    list.classList.remove("hidden");
    activeIdx = found.length && input.value.trim() ? 0 : -1;
    highlight();
  }

  function pick(item, advance) {
    if (!item) return;
    cfg.set(input, item);
    input.classList.remove("input-error");
    hide();
    cfg.onPick?.(item);
    validate();
    if (advance) cfg.next?.();
  }

  input.addEventListener("focus", () => {
    if (selected()) input.select();
    else suggest();
  });
  input.addEventListener("input", () => {
    input.dataset[cfg.idKey] = "";
    setLineCaption(input, "");
    suggest();
    validate();
  });
  input.addEventListener("blur", () => {
    setTimeout(hide, 150);
    const cur = selected();
    if (cur) {
      cfg.set(input, cur);
      return;
    }
    if (!input.value.trim()) {
      input.classList.remove("input-error");
      validate();
      return;
    }
    const found = cfg.find(input.value);
    if (found) pick(found, false);
    else input.classList.add("input-error");
  });
  input.addEventListener("keydown", (e) => {
    if (e.key === "ArrowDown" || e.key === "ArrowUp") {
      e.preventDefault();
      if (!isOpen()) {
        suggest();
        return;
      }
      const n = items().length;
      if (!n) return;
      activeIdx = e.key === "ArrowDown" ? Math.min(activeIdx + 1, n - 1) : Math.max(activeIdx - 1, 0);
      highlight();
    } else if (e.key === "Enter" && !e.ctrlKey && !e.metaKey) {
      e.preventDefault();
      const active = isOpen() ? items()[activeIdx] : null;
      if (active) {
        pick(cfg.byId(active.dataset.id), true);
        return;
      }
      hide();
      if (selected() || (!input.value.trim() && cfg.optional)) {
        cfg.next?.();
        return;
      }
      const found = input.value.trim() ? cfg.find(input.value) : null;
      if (found) pick(found, true);
      else input.classList.add("input-error");
    } else if (e.key === "Escape" && isOpen()) {
      /* Only close the list; Escape on the document clears the whole entry. */
      e.stopPropagation();
      hide();
    } else if (e.key === "Tab" && isOpen() && items()[activeIdx]) {
      pick(cfg.byId(items()[activeIdx].dataset.id), false);
    }
  });
}

function accountItemHtml(a) {
  return `<strong>${codeHtml(fullAccountCode(a))}</strong> <span>${escapeHtml(a.name)}</span> <em>${escapeHtml(accountTypeName(a))}</em>`;
}

function tafziliEmptyMsg(ledger) {
  if (!ledger) return "ابتدا معین را انتخاب کنید";
  return isNestedLedger(ledger) ? "تفصیلی برای این معین یافت نشد" : "شناور یافت نشد";
}

function latinDigits(raw) {
  return String(raw || "")
    .replace(/[\u06F0-\u06F9]/g, (d) => String(d.charCodeAt(0) - 0x06F0))
    .replace(/[\u0660-\u0669]/g, (d) => String(d.charCodeAt(0) - 0x0660));
}

function parseAmount(raw) {
  const s = latinDigits(raw).replace(/[^\d]/g, "");
  if (!s) return 0;
  return Number(s);
}

function formatAmountInput(n) {
  if (!n) return "";
  return formatNum(n);
}

/* Regroup an amount field in threes while typing, keeping the caret after the same digit. */
function regroupAmountInput(el) {
  const caret = el.selectionStart ?? el.value.length;
  const digitsBefore = latinDigits(el.value.slice(0, caret)).replace(/[^\d]/g, "").length;
  const n = parseAmount(el.value);
  const next = formatAmountInput(n);
  if (next === el.value) return;
  el.value = next;
  let pos = 0;
  for (let seen = 0; pos < next.length && seen < digitsBefore; pos++) {
    if (/[\d\u06F0-\u06F9]/.test(next[pos])) seen++;
  }
  el.setSelectionRange(pos, pos);
}

function updateJeTotals() {
  let debit = 0;
  let credit = 0;
  document.querySelectorAll(".je-line").forEach((row) => {
    debit += parseAmount(row.querySelector(".je-debit")?.value);
    credit += parseAmount(row.querySelector(".je-credit")?.value);
  });
  const dEl = $("jeTotalDebit");
  const cEl = $("jeTotalCredit");
  if (dEl) dEl.textContent = formatNum(debit);
  if (cEl) cEl.textContent = formatNum(credit);
  const wrap = $("jeTotals");
  const diffEl = $("jeDiff");
  const balanced = debit === credit && debit > 0;
  if (wrap) wrap.classList.toggle("unbalanced", !balanced && (debit > 0 || credit > 0));
  if (diffEl) {
    if (debit === 0 && credit === 0) diffEl.textContent = "";
    else if (balanced) diffEl.textContent = "متوازن ✓";
    else diffEl.textContent = `اختلاف ${formatNum(Math.abs(debit - credit))}`;
    diffEl.classList.toggle("ok", balanced);
  }
  validateJeForm();
}

/* Ctrl+Space: copy the nearest non-empty line description above into this line
   (the entry description for the first line). */
function copyDescriptionFromAbove(row) {
  const input = row.querySelector(".je-desc-input");
  if (!input) return;
  let text = "";
  for (let prev = row.previousElementSibling; prev && !text; prev = prev.previousElementSibling) {
    text = prev.querySelector(".je-desc-input")?.value.trim() || "";
  }
  if (!text) text = $("jeDesc")?.value.trim() || "";
  if (!text) {
    toast("شرحی در سطرهای بالا نیست", "err");
    return;
  }
  input.value = text;
  input.focus();
  input.setSelectionRange(text.length, text.length);
}

/* Ctrl+X: put the amount that balances the entry on one line, on the side that is short.
   row is the focused line; without one, the last empty line is used or a new line is added. */
function balanceJeLine(row) {
  const lineAmount = (r) => parseAmount(r.querySelector(".je-debit")?.value) || parseAmount(r.querySelector(".je-credit")?.value);
  let target = row;
  if (!target) {
    const last = $("jeLines")?.lastElementChild;
    target = last && !lineAmount(last) ? last : addJeLine();
  }
  let debit = 0;
  let credit = 0;
  document.querySelectorAll(".je-line").forEach((r) => {
    if (r === target) return;
    debit += parseAmount(r.querySelector(".je-debit")?.value);
    credit += parseAmount(r.querySelector(".je-credit")?.value);
  });
  const debitEl = target.querySelector(".je-debit");
  const creditEl = target.querySelector(".je-credit");
  const diff = debit - credit;
  if (diff === 0) {
    if (!debit) {
      toast("اول مبلغ سطرهای دیگر را وارد کنید", "err");
      return;
    }
    debitEl.value = "";
    creditEl.value = "";
    updateJeTotals();
    toast("سند تراز است", "ok");
    return;
  }
  const filled = diff > 0 ? creditEl : debitEl;
  (diff > 0 ? debitEl : creditEl).value = "";
  filled.value = formatAmountInput(Math.abs(diff));
  updateJeTotals();
  const accInput = target.querySelector(".je-acc-input");
  if (!accInput?.dataset.accountId) target.querySelector(".je-grp-input")?.focus();
  else filled.focus();
}

function validateJeForm() {
  const msg = $("jeValidateMsg");
  if (!msg) return true;
  const lines = [...document.querySelectorAll(".je-line")];
  const errors = [];
  if (!activeFy()) errors.push("سال مالی فعال را از نوار بالا انتخاب کنید");
  else if (!isFyWritable()) errors.push("سال مالی فعال باز نیست");
  if (!Jalali.jalaliInputToISO($("jeDate")?.value || "")) errors.push("تاریخ سند نامعتبر است");
  if (lines.filter((row) => !isBlankJeLine(row)).length < 2) errors.push("حداقل دو سطر لازم است");

  let debit = 0;
  let credit = 0;
  const seen = new Set();
  lines.forEach((row, i) => {
    if (isBlankJeLine(row)) return;
    const accInput = row.querySelector(".je-acc-input");
    const aid = accInput?.dataset.accountId || "";
    const d = parseAmount(row.querySelector(".je-debit")?.value);
    const c = parseAmount(row.querySelector(".je-credit")?.value);
    debit += d;
    credit += c;
    const grpInput = row.querySelector(".je-grp-input");
    const gid = grpInput?.dataset.accountId || "";
    if (grpInput?.value.trim() && !gid) errors.push(`سطر ${i + 1}: کل را از لیست انتخاب کنید`);
    if (!aid) errors.push(`سطر ${i + 1}: معین را از لیست انتخاب کنید`);
    else {
      const a = accountById(aid);
      if (!a || !a.is_active || !a.is_postable) errors.push(`سطر ${i + 1}: حساب معین سندپذیر نیست`);
      else if (gid && a.parent_id !== gid) errors.push(`سطر ${i + 1}: این معین زیر کل انتخاب‌شده نیست`);
    }
    const tafInput = row.querySelector(".je-taf-input");
    const tid = tafInput?.dataset.tafziliId || "";
    if (tafInput?.value.trim() && !tid) errors.push(`سطر ${i + 1}: تفصیلی را از لیست انتخاب کنید`);
    else if (tid) {
      const t = tafziliById(tid);
      if (!t || !t.is_active) errors.push(`سطر ${i + 1}: تفصیلی فعال نیست`);
      else if (aid && !tafziliAllowedOn(t, accountById(aid))) errors.push(`سطر ${i + 1}: این تفصیلی برای این معین مجاز نیست`);
    }
    if (seen.has(aid)) { /* allow same account twice */ }
    seen.add(aid);
    if ((d > 0 && c > 0) || (d === 0 && c === 0)) errors.push(`سطر ${i + 1}: فقط بدهکار یا بستانکار`);
  });
  if (debit !== credit) errors.push("جمع بدهکار و بستانکار برابر نیست");
  if (debit === 0) errors.push("مبلغ سند باید بزرگ‌تر از صفر باشد");

  const uniq = [...new Set(errors)];
  if (uniq.length) {
    msg.textContent = uniq[0];
    msg.className = "je-validate err";
    return false;
  }
  msg.textContent = state.jeEditId ? "آماده ذخیره" : "آماده ثبت";
  msg.className = "je-validate ok";
  return true;
}

/* کل choices on a journal line: active کل accounts that have at least one postable معین. */
function lineGroups() {
  const withLedgers = new Set(postableAccounts().map((a) => a.parent_id).filter(Boolean));
  return state.accounts.filter((a) => a.level === "group" && a.is_active && withLedgers.has(a.id)).sort(byCode);
}

function lineLedgers(row) {
  const gid = row.querySelector(".je-grp-input")?.dataset.accountId || "";
  const all = postableAccounts();
  return gid ? all.filter((a) => a.parent_id === gid) : all;
}

function setLineGroup(row, group) {
  const input = row.querySelector(".je-grp-input");
  if (!input) return;
  setLineAccount(input, group);
  input.classList.remove("input-error");
}

function clearLineLedger(row) {
  const accInput = row.querySelector(".je-acc-input");
  const tafInput = row.querySelector(".je-taf-input");
  if (accInput) setLineAccount(accInput, null);
  if (tafInput) setLineTafzili(tafInput, null);
  syncLineTafzili(row);
}

function isBlankJeLine(row) {
  return !row.querySelector(".je-grp-input")?.value.trim()
    && !row.querySelector(".je-acc-input")?.value.trim()
    && !row.querySelector(".je-taf-input")?.value.trim()
    && !row.querySelector(".je-desc-input")?.value.trim()
    && !parseAmount(row.querySelector(".je-debit")?.value)
    && !parseAmount(row.querySelector(".je-credit")?.value);
}

function isJeBalanced() {
  let debit = 0;
  let credit = 0;
  document.querySelectorAll(".je-line").forEach((r) => {
    debit += parseAmount(r.querySelector(".je-debit")?.value);
    credit += parseAmount(r.querySelector(".je-credit")?.value);
  });
  return debit > 0 && debit === credit;
}

/* After the last amount of a line: next line, or the submit button once the entry balances. */
function focusAfterLine(row) {
  const next = row.nextElementSibling;
  if (next) {
    focusField(next.querySelector(".je-grp-input"));
    return;
  }
  if (isJeBalanced()) {
    $("createJeBtn")?.focus();
    return;
  }
  focusField(addJeLine()?.querySelector(".je-grp-input"));
}

function addJeLine(accountId = "", debit = "", credit = "", tafziliId = "", description = "") {
  const wrap = $("jeLines");
  if (!wrap) return;
  const row = document.createElement("div");
  row.className = "je-line";
  const acc = accountId ? accountById(accountId) : null;
  const grp = acc?.parent_id ? accountById(acc.parent_id) : null;
  const taf = tafziliId ? tafziliById(tafziliId) : null;
  row.innerHTML = `
    <span class="je-line-no" aria-hidden="true"></span>
    <div class="acc-combo">
      <input class="je-grp-input je-code-input" type="text" autocomplete="off" placeholder="کد یا نام کل…" />
      <div class="acc-name"></div>
      <div class="acc-suggest hidden"></div>
    </div>
    <div class="acc-combo">
      <input class="je-acc-input je-code-input" type="text" autocomplete="off" placeholder="کد یا نام معین…" />
      <div class="acc-name"></div>
      <div class="acc-suggest hidden"></div>
    </div>
    <div class="acc-combo">
      <input class="je-taf-input je-code-input" type="text" autocomplete="off" placeholder="تفصیلی (اختیاری)…" />
      <div class="acc-name"></div>
      <div class="acc-suggest hidden"></div>
    </div>
    <input class="je-desc-input" type="text" autocomplete="off" placeholder="شرح سطر…" title="Ctrl+Space: کپی شرح سطر بالا"
      value="${escapeHtml(description)}" />
    <input class="je-debit je-amount" type="text" inputmode="numeric" dir="ltr" placeholder="۰" value="${formatAmountInput(debit)}" />
    <input class="je-credit je-amount" type="text" inputmode="numeric" dir="ltr" placeholder="۰" value="${formatAmountInput(credit)}" />
    <button type="button" class="je-remove" title="حذف سطر" aria-label="حذف سطر" tabindex="-1">×</button>
  `;
  wrap.appendChild(row);
  const grpInput = row.querySelector(".je-grp-input");
  const accInput = row.querySelector(".je-acc-input");
  const tafInput = row.querySelector(".je-taf-input");
  const descInput = row.querySelector(".je-desc-input");
  const debitEl = row.querySelector(".je-debit");
  const creditEl = row.querySelector(".je-credit");
  setLineAccount(grpInput, grp);
  setLineAccount(accInput, acc);
  setLineTafzili(tafInput, taf, acc);

  bindLineCombo(grpInput, {
    idKey: "accountId",
    optional: true,
    byId: accountById,
    filter: (q) => filterAccountsQuery(q, lineGroups()),
    find: (q) => findAccountByQuery(q, lineGroups()),
    itemHtml: accountItemHtml,
    emptyMsg: () => "حسابی یافت نشد",
    set: setLineAccount,
    onPick: (g) => {
      const current = accountById(accInput.dataset.accountId);
      if (current && current.parent_id !== g.id) clearLineLedger(row);
    },
    next: () => focusField(accInput),
  });
  bindLineCombo(accInput, {
    idKey: "accountId",
    byId: accountById,
    filter: (q) => filterAccountsQuery(q, lineLedgers(row)),
    find: (q) => findAccountByQuery(q, lineLedgers(row)),
    itemHtml: accountItemHtml,
    emptyMsg: () => "حسابی یافت نشد",
    set: setLineAccount,
    onPick: (a) => {
      if (a.parent_id) setLineGroup(row, accountById(a.parent_id));
      syncLineTafzili(row);
    },
    next: () => focusField(tafziliOptionsFor(lineLedger(tafInput)).length ? tafInput : descInput),
  });
  bindLineCombo(tafInput, {
    idKey: "tafziliId",
    optional: true,
    byId: tafziliById,
    filter: (q) => filterTafziliQuery(q, tafziliOptionsFor(lineLedger(tafInput)), lineLedger(tafInput)),
    find: (q) => findTafziliByQuery(q, tafziliOptionsFor(lineLedger(tafInput)), lineLedger(tafInput)),
    itemHtml: (t) => `<strong>${codeHtml(fullTafziliCode(t, lineLedger(tafInput)))}</strong> <span>${escapeHtml(t.name)}</span>`,
    emptyMsg: () => tafziliEmptyMsg(lineLedger(tafInput)),
    set: (input, t) => setLineTafzili(input, t, lineLedger(input)),
    next: () => focusField(descInput),
  });
  syncLineTafzili(row);
  row.querySelector(".je-remove").addEventListener("click", () => {
    if (wrap.children.length <= 2) {
      toast("حداقل دو سطر لازم است", "err");
      return;
    }
    row.remove();
    updateJeTotals();
  });
  descInput.addEventListener("keydown", (e) => {
    if (e.key === "Enter" && !e.ctrlKey && !e.metaKey) {
      e.preventDefault();
      focusField(debitEl);
    }
  });
  debitEl.addEventListener("input", () => {
    regroupAmountInput(debitEl);
    if (parseAmount(debitEl.value) > 0) creditEl.value = "";
    updateJeTotals();
  });
  creditEl.addEventListener("input", () => {
    regroupAmountInput(creditEl);
    if (parseAmount(creditEl.value) > 0) debitEl.value = "";
    updateJeTotals();
  });
  debitEl.addEventListener("keydown", (e) => {
    if (e.key === "Enter" && !e.ctrlKey && !e.metaKey) {
      e.preventDefault();
      if (parseAmount(debitEl.value) > 0) focusAfterLine(row);
      else focusField(creditEl);
    }
  });
  creditEl.addEventListener("keydown", (e) => {
    if (e.key === "Enter" && !e.ctrlKey && !e.metaKey) {
      e.preventDefault();
      focusAfterLine(row);
    }
  });
  updateJeTotals();
  return row;
}

function resetJeForm() {
  state.jeEditId = "";
  state.jeEditNo = null;
  state.jeReturnTo = null;
  $("jeDesc").value = "";
  $("jeLines").innerHTML = "";
  addJeLine();
  addJeLine();
  const msg = $("jeValidateMsg");
  if (msg) {
    msg.textContent = "";
    msg.className = "je-validate";
  }
  updateJeTotals();
  syncJeEditUI();
}

function canEditJournal(je) {
  return je && je.status === "posted" && !je.source
    && je.fiscal_year_id === state.selectedFyId && isFyWritable();
}

function sourceLabel(src) {
  return src ? `${invKindLabel[src.kind] || "فاکتور"} #${formatNum(src.no)}` : "";
}

function syncJeEditUI() {
  const editing = Boolean(state.jeEditId);
  const bar = $("jeEditBar");
  const noEl = $("jeEditNo");
  const btn = $("createJeBtn");
  if (bar) bar.classList.toggle("hidden", !editing);
  $("jeBackToReport")?.classList.toggle("hidden", !(editing && state.jeReturnTo));
  if (noEl) noEl.textContent = state.jeEditNo != null ? formatNum(state.jeEditNo) : "";
  if (btn) btn.textContent = editing ? "ذخیره تغییرات (Ctrl+Enter)" : "ثبت سند (Ctrl+Enter)";
  $("jeForm")?.classList.toggle("is-editing", editing);
  renderJournalTable();
}

function startEditJournal(id) {
  const je = state.journalEntries.find((x) => x.id === id);
  if (!canEditJournal(je)) {
    toast("این سند قابل ویرایش نیست", "err");
    return;
  }
  state.jeEditId = je.id;
  state.jeEditNo = je.entry_no;
  $("jeDesc").value = je.description || "";
  if (je.entry_date) Jalali.setInputFromISO($("jeDate"), je.entry_date);
  $("jeLines").innerHTML = "";
  const lines = je.lines || [];
  for (const l of lines) {
    addJeLine(l.account_id, l.debit || "", l.credit || "", l.tafzili_id || "", l.description || "");
  }
  while ($("jeLines").children.length < 2) addJeLine();
  syncJeEditUI();
  $("jeDesc")?.focus();
  $("jeForm")?.scrollIntoView({ behavior: "smooth", block: "start" });
}

function refreshJeAccountSelects() {
  document.querySelectorAll(".je-grp-input").forEach((input) => {
    const id = input.dataset.accountId;
    if (!id) return;
    const g = accountById(id);
    setLineAccount(input, g && g.is_active && g.level === "group" ? g : null);
  });
  document.querySelectorAll(".je-acc-input").forEach((input) => {
    const id = input.dataset.accountId;
    if (!id) return;
    const a = accountById(id);
    setLineAccount(input, a && a.is_postable && a.is_active ? a : null);
  });
  document.querySelectorAll(".je-taf-input").forEach((input) => {
    const id = input.dataset.tafziliId;
    if (!id) return;
    const t = tafziliById(id);
    setLineTafzili(input, t && t.is_active ? t : null, lineLedger(input));
  });
  validateJeForm();
}

function collectJeLines() {
  const lines = [];
  document.querySelectorAll(".je-line").forEach((row) => {
    if (isBlankJeLine(row)) return;
    const debit = parseAmount(row.querySelector(".je-debit").value);
    const credit = parseAmount(row.querySelector(".je-credit").value);
    const line = {
      account_id: row.querySelector(".je-acc-input").dataset.accountId || "",
      debit,
      credit,
      description: row.querySelector(".je-desc-input")?.value.trim() || "",
    };
    const tid = row.querySelector(".je-taf-input")?.dataset.tafziliId || "";
    if (tid) line.tafzili_id = tid;
    lines.push(line);
  });
  return lines;
}

function getFilteredSortedJournal() {
  const q = normalizeSearch(state.jeSearch);
  const status = state.jeStatusFilter;
  let rows = state.journalEntries.filter((je) => je.status !== "draft");
  if (status) rows = rows.filter((je) => je.status === status);
  if (q) {
    rows = rows.filter((je) => {
      const hay = normalizeSearch([
        je.entry_no,
        je.description,
        formatDate(je.entry_date),
        je.entry_date,
        statusFa[je.status],
        je.total_debit,
        je.total_credit,
      ].join(" "));
      return hay.includes(q);
    });
  }
  const { key, dir } = state.jeSort;
  const mul = dir === "asc" ? 1 : -1;
  rows.sort((a, b) => {
    let av = a[key];
    let bv = b[key];
    if (key === "entry_no" || key === "total_debit" || key === "total_credit") {
      av = Number(av) || 0;
      bv = Number(bv) || 0;
      return (av - bv) * mul;
    }
    av = String(av || "");
    bv = String(bv || "");
    return av.localeCompare(bv, "fa") * mul;
  });
  return rows;
}

function updateJeSortIndicators() {
  document.querySelectorAll("[data-je-sort]").forEach((btn) => {
    const ind = btn.querySelector(".sort-ind");
    if (!ind) return;
    if (btn.getAttribute("data-je-sort") === state.jeSort.key) {
      ind.textContent = state.jeSort.dir === "asc" ? "↑" : "↓";
      btn.classList.add("active");
    } else {
      ind.textContent = "";
      btn.classList.remove("active");
    }
  });
}

function renderJournalTable() {
  const tbody = $("jeTableBody");
  const empty = $("jeEmpty");
  const count = $("jeCount");
  if (!tbody) return;
  tbody.innerHTML = "";
  updateJeSortIndicators();
  if (!state.selectedOrgId || !state.selectedFyId) {
    empty.textContent = state.selectedOrgId ? "برای این شرکت سال مالی انتخاب نشده است" : "ابتدا شرکت را انتخاب کنید";
    empty.classList.remove("hidden");
    if (count) count.textContent = "";
    return;
  }
  const rows = getFilteredSortedJournal();
  const total = state.journalEntries.filter((j) => j.status !== "draft").length;
  if (count) count.textContent = total ? `${formatNum(rows.length)} از ${formatNum(total)}` : "";
  if (!total) {
    empty.textContent = `در سال مالی «${activeFy()?.name || ""}» سندی ثبت نشده است`;
    empty.classList.remove("hidden");
    return;
  }
  if (!rows.length) {
    empty.textContent = "موردی یافت نشد";
    empty.classList.remove("hidden");
    return;
  }
  empty.classList.add("hidden");
  for (const je of rows) {
    const tr = document.createElement("tr");
    tr.className = `status-row-${je.status}${state.jeEditId === je.id ? " row-editing" : ""}`;
    tr.innerHTML = `
      <td class="num"><strong>#${formatNum(je.entry_no)}</strong></td>
      <td class="num">${formatDate(je.entry_date)}</td>
      <td>${je.source ? `<span class="badge badge-source">${escapeHtml(sourceLabel(je.source))}</span> ` : ""}${escapeHtml(je.description || "—")}</td>
      <td class="num">${formatNum(je.total_debit)}</td>
      <td class="num">${formatNum(je.total_credit)}</td>
      <td>${badgeStatus(je.status)}</td>
      <td class="col-actions">
        <div class="actions">
          ${canEditJournal(je) ? `<button type="button" class="small" data-je-edit="${je.id}">باز کردن</button>` : ""}
          ${je.source ? `<button type="button" class="small" data-je-source="${je.id}" title="این سند از فاکتور یا سند تبدیل صادر شده و فقط از همان سند تغییر می‌کند">مشاهده سند</button>` : ""}
          <button type="button" class="small secondary" data-je-print="${je.id}">چاپ</button>
          <button type="button" class="small secondary" data-je-excel="${je.id}">اکسل</button>
          ${canEditJournal(je) ? `<button type="button" class="small danger" data-je-delete="${je.id}">حذف</button>` : ""}
        </div>
      </td>`;
    tbody.appendChild(tr);
  }
  tbody.querySelectorAll("[data-je-delete]").forEach((btn) => {
    btn.addEventListener("click", () => {
      const id = btn.getAttribute("data-je-delete");
      const je = state.journalEntries.find((x) => x.id === id);
      confirmAction({
        title: "حذف سند",
        message: `سند #${je?.entry_no || ""} برای همیشه حذف شود؟ این کار برگشت‌پذیر نیست.`,
        okText: "حذف سند",
        onConfirm: async () => {
          try {
            await api(`/journal-entries/${id}`, { method: "DELETE" });
            toast("سند حذف شد", "ok");
            if (state.jeEditId === id) resetJeForm();
            await loadJournal();
          } catch (e) { toast(e.message, "err"); }
        },
      });
    });
  });
  tbody.querySelectorAll("[data-je-edit]").forEach((btn) => {
    btn.addEventListener("click", () => startEditJournal(btn.getAttribute("data-je-edit")));
  });
  tbody.querySelectorAll("[data-je-source]").forEach((btn) => {
    btn.addEventListener("click", () => {
      const je = state.journalEntries.find((x) => x.id === btn.getAttribute("data-je-source"));
      if (je) openJeView(je);
    });
  });
  tbody.querySelectorAll("[data-je-print]").forEach((btn) => {
    btn.addEventListener("click", () => printJournalEntry(btn.getAttribute("data-je-print")));
  });
  tbody.querySelectorAll("[data-je-excel]").forEach((btn) => {
    btn.addEventListener("click", () => exportJournalEntryExcel(btn.getAttribute("data-je-excel")));
  });
}

async function loadJournal() {
  renderScopeBars();
  refreshJeAccountSelects();
  if (!state.selectedOrgId || !state.selectedFyId) {
    state.journalEntries = [];
    renderJournalTable();
    updateDashboard();
    return;
  }
  const key = scopeKey();
  const entries = await api(
    `/organizations/${state.selectedOrgId}/journal-entries?fiscal_year_id=${state.selectedFyId}`
  );
  if (key !== scopeKey()) return;
  state.journalEntries = entries;
  renderJournalTable();
  updateDashboard();
}

/* ——— Export helpers (print / Excel CSV) ——— */
function downloadCSV(filename, rows) {
  const bom = "\uFEFF";
  const csv = rows.map((r) => r.map((c) => {
    /* Excel would turn codes like "100-01" into dates and drop leading zeros of "001". */
    if (typeof c === "string" && /^\d[\d-]*$/.test(c) && (c.includes("-") || /^0\d/.test(c))) {
      return `"=""${c}"""`;
    }
    const s = String(c ?? "");
    if (/[",\n\r]/.test(s)) return `"${s.replace(/"/g, '""')}"`;
    return s;
  }).join(",")).join("\n");
  const blob = new Blob([bom + csv], { type: "text/csv;charset=utf-8" });
  const a = document.createElement("a");
  a.href = URL.createObjectURL(blob);
  a.download = filename;
  a.click();
  URL.revokeObjectURL(a.href);
}

function coaExportRow(row) {
  const item = row.kind === "tafzili" ? row.taf : row.acc;
  return {
    code: row.path.join(CODE_SEP),
    name: item.name,
    type: row.kind === "tafzili" ? "" : accountTypeName(row.acc),
    level: row.kind === "tafzili" ? tafziliKindLabel(row.taf) : (levelLabel[row.acc.level] || row.acc.level),
    status: item.is_active ? "فعال" : "غیرفعال",
    depth: row.depth,
  };
}

function exportAccountsExcel() {
  const rows = [["کد", "نام", "نوع حساب", "سطح", "وضعیت"]];
  for (const r of buildCoaTree().map(coaExportRow)) {
    rows.push([r.code, r.name, r.type, r.level, r.status]);
  }
  rows.push([]);
  rows.push(["کدینگ شناور"]);
  for (const t of state.tafzili.filter((x) => !x.account_id).sort(byCode)) {
    rows.push([t.code, t.name, "", "شناور", t.is_active ? "فعال" : "غیرفعال"]);
  }
  downloadCSV(`accounts-${Date.now()}.csv`, rows);
  toast("فایل اکسل کدینگ آماده شد", "ok");
}

function printAccounts() {
  const accRows = buildCoaTree().map(coaExportRow).map((r) => `
    <tr>
      <td dir="ltr" style="text-align:right;padding-right:${8 + r.depth * 16}px">${escapeHtml(r.code)}</td>
      <td style="padding-right:${8 + r.depth * 16}px">${escapeHtml(r.name)}</td>
      <td>${escapeHtml(r.type || "—")}</td>
      <td>${r.level}</td>
      <td>${r.status}</td>
    </tr>`).join("");
  const tafRows = state.tafzili.filter((x) => !x.account_id).sort(byCode).map((t) => `
    <tr>
      <td>${escapeHtml(t.code)}</td>
      <td>${escapeHtml(t.name)}</td>
      <td>شناور</td>
      <td>${t.is_active ? "فعال" : "غیرفعال"}</td>
    </tr>`).join("");
  openPrintWindow("کدینگ حساب‌ها", `
    <h1>کدینگ حساب‌ها</h1>
    <p>شرکت ${escapeHtml(activeOrg()?.name || "—")}</p>
    <table>
      <thead><tr><th>کد</th><th>نام</th><th>نوع حساب</th><th>سطح</th><th>وضعیت</th></tr></thead>
      <tbody>${accRows}</tbody>
    </table>
    <h1 style="margin-top:24px">کدینگ شناور</h1>
    <table>
      <thead><tr><th>کد</th><th>نام</th><th>سطح</th><th>وضعیت</th></tr></thead>
      <tbody>${tafRows || "<tr><td colspan=\"4\">شناور ثبت نشده</td></tr>"}</tbody>
    </table>`);
}

function scopeLabel() {
  return `شرکت ${activeOrg()?.name || "—"} · سال مالی ${activeFy()?.name || "—"}`;
}

/* One journal entry as its own sheet: header info, then its lines with full codes. */
function journalEntryCsvRows(je) {
  const rows = [
    [scopeLabel()],
    ["سند حسابداری", je.entry_no],
    ["تاریخ", formatDate(je.entry_date)],
    ["وضعیت", statusFa[je.status] || je.status],
    ["شرح", je.description || ""],
    [],
    ["ردیف", "کد کامل", "کل", "معین", "تفصیلی / شناور", "شرح سطر", "بدهکار", "بستانکار"],
  ];
  (je.lines || []).forEach((l, i) => {
    const a = accountById(l.account_id);
    const g = a?.parent_id ? accountById(a.parent_id) : null;
    const t = l.tafzili_id ? tafziliById(l.tafzili_id) : null;
    rows.push([
      i + 1,
      t ? fullTafziliCode(t, a) : fullAccountCode(a),
      g?.name || "",
      a?.name || l.account_id,
      t?.name || "",
      l.description || "",
      l.debit,
      l.credit,
    ]);
  });
  rows.push(["", "", "", "", "", "جمع", je.total_debit, je.total_credit]);
  return rows;
}

function exportJournalEntryExcel(id) {
  const je = state.journalEntries.find((x) => x.id === id);
  if (!je) return;
  downloadCSV(`sanad-${je.entry_no}.csv`, journalEntryCsvRows(je));
}

/* Each listed entry is downloaded as its own file; browsers may ask once to allow multiple downloads. */
function exportJournalExcel() {
  const entries = getFilteredSortedJournal();
  if (!entries.length) {
    toast("سندی برای خروجی نیست", "err");
    return;
  }
  const run = async () => {
    for (const je of entries) {
      downloadCSV(`sanad-${je.entry_no}.csv`, journalEntryCsvRows(je));
      await new Promise((r) => setTimeout(r, 350));
    }
    toast(`${formatNum(entries.length)} فایل اکسل سند دانلود شد`, "ok");
  };
  if (entries.length === 1) {
    run();
    return;
  }
  confirmAction({
    title: "خروجی اکسل اسناد",
    message: `${formatNum(entries.length)} سند، هر کدام در یک فایل اکسل جدا دانلود می‌شود. اگر مرورگر پرسید، دانلود چند فایل را مجاز کنید.`,
    okText: "دانلود",
    onConfirm: run,
  });
}

function printJournalList() {
  const rows = getFilteredSortedJournal().map((je) => `
    <tr>
      <td>#${je.entry_no}</td>
      <td>${formatDate(je.entry_date)}</td>
      <td>${escapeHtml(je.description || "")}</td>
      <td>${formatNum(je.total_debit)}</td>
      <td>${formatNum(je.total_credit)}</td>
      <td>${statusFa[je.status] || je.status}</td>
    </tr>`).join("");
  openPrintWindow("اسناد حسابداری", `
    <h1>اسناد حسابداری</h1>
    <p>${escapeHtml(scopeLabel())}</p>
    <table>
      <thead><tr><th>شماره</th><th>تاریخ</th><th>شرح</th><th>بدهکار</th><th>بستانکار</th><th>وضعیت</th></tr></thead>
      <tbody>${rows}</tbody>
    </table>`);
}

function printJournalEntry(id) {
  const je = state.journalEntries.find((x) => x.id === id);
  if (!je) return;
  const accMap = Object.fromEntries(state.accounts.map((a) => [a.id, a]));
  const tafMap = Object.fromEntries(state.tafzili.map((t) => [t.id, t]));
  const lines = (je.lines || []).map((l) => {
    const a = accMap[l.account_id];
    const t = l.tafzili_id ? tafMap[l.tafzili_id] : null;
    const code = t ? fullTafziliCode(t, a) : fullAccountCode(a);
    return `<tr>
      <td>${code ? codeHtml(code) : "—"}</td>
      <td>${a ? escapeHtml(a.name) : escapeHtml(l.account_id)}</td>
      <td>${t ? escapeHtml(t.name) : "—"}</td>
      <td>${escapeHtml(l.description || "")}</td>
      <td>${formatNum(l.debit)}</td>
      <td>${formatNum(l.credit)}</td>
    </tr>`;
  }).join("");
  openPrintWindow(`سند #${je.entry_no}`, `
    <h1>سند حسابداری #${je.entry_no}</h1>
    <p>${escapeHtml(scopeLabel())}</p>
    <p>تاریخ: ${formatDate(je.entry_date)} · وضعیت: ${statusFa[je.status] || je.status}</p>
    <p>شرح: ${escapeHtml(je.description || "—")}</p>
    <table>
      <thead><tr><th>کد کامل</th><th>معین</th><th>تفصیلی</th><th>شرح</th><th>بدهکار</th><th>بستانکار</th></tr></thead>
      <tbody>${lines}</tbody>
      <tfoot><tr><td colspan="4">جمع</td><td>${formatNum(je.total_debit)}</td><td>${formatNum(je.total_credit)}</td></tr></tfoot>
    </table>`);
}

/* "noopener" would make window.open return null, so the opener link is cut by hand instead. */
function blankPrintWindow() {
  const w = window.open("", "_blank", "width=900,height=700");
  if (!w) {
    toast("پنجره چاپ مسدود شد", "err");
    return null;
  }
  w.opener = null;
  return w;
}

/* target: a window already opened by blankPrintWindow() during the click, for content built asynchronously. */
function openPrintWindow(title, bodyHtml, target) {
  const w = target || blankPrintWindow();
  if (!w) return;
  w.document.open();
  w.document.write(`<!DOCTYPE html><html lang="fa" dir="rtl"><head><meta charset="UTF-8" />
    <title>${escapeHtml(title)}</title>
    <style>
      body{font-family:Tahoma,Vazirmatn,sans-serif;padding:24px;color:#152033}
      h1{font-size:18px;margin:0 0 12px}
      p{margin:0 0 8px;font-size:13px}
      table{width:100%;border-collapse:collapse;font-size:12px;margin-top:12px}
      th,td{border:1px solid #cfd8e3;padding:8px;text-align:right}
      th{background:#f3f6fa}
      tfoot td{font-weight:700;background:#f7f9fc}
      .num{direction:ltr;text-align:right;white-space:nowrap;font-variant-numeric:tabular-nums}
      .code-full{unicode-bidi:isolate;white-space:nowrap}
      tr.sum-row td{background:#eaf2f7;font-weight:700;border-top:2px solid #9fb3c8}
      tr.doc-row td{font-size:11px}
      tr.doc-row td.indent{padding-right:22px;color:#5b6b7f}
      tr.opening-row td{font-size:11px;color:#5b6b7f;font-style:italic}
      @media print{body{padding:0} tr{page-break-inside:avoid}}
    </style></head><body>${bodyHtml}
    <script>window.onload=()=>{window.print();}</script>
    </body></html>`);
  w.document.close();
}

async function submitJournal() {
  if (!state.selectedOrgId || !state.selectedFyId) {
    toast("سال مالی فعال را از نوار بالا انتخاب کنید", "err");
    return;
  }
  if (!isFyWritable()) {
    toast("سال مالی فعال باز نیست؛ ثبت سند ممکن نیست", "err");
    return;
  }
  if (!validateJeForm()) {
    toast($("jeValidateMsg")?.textContent || "سند نامعتبر است", "err");
    return;
  }
  let entryDate;
  try {
    entryDate = Jalali.readInputISO($("jeDate"), "سند");
  } catch (e) {
    toast(e.message, "err");
    return;
  }
  try {
    const payload = {
      fiscal_year_id: state.selectedFyId,
      entry_date: entryDate,
      description: $("jeDesc").value,
      lines: collectJeLines(),
    };
    let out;
    if (state.jeEditId) {
      out = await api(`/journal-entries/${state.jeEditId}`, {
        method: "PUT",
        body: JSON.stringify(payload),
      });
      toast(`سند #${out.entry_no} به‌روزرسانی شد`, "ok");
    } else {
      out = await api(`/organizations/${state.selectedOrgId}/journal-entries`, {
        method: "POST",
        body: JSON.stringify(payload),
      });
      toast(`سند #${out.entry_no} ثبت قطعی شد`, "ok");
    }
    const postedIds = payload.lines.map((l) => l.account_id);
    const returnTo = state.jeEditId ? state.jeReturnTo : null;
    resetJeForm();
    await loadJournal();
    await loadTafziliLinks();
    await warnAgainstNature(postedIds, payload.fiscal_year_id);
    if (returnTo) await returnToTbReport(true, returnTo);
  } catch (e) { toast(e.message, "err"); }
}

/* Non-blocking: after posting, flag accounts of the entry whose balance now sits against their nature. */
async function warnAgainstNature(accountIds, fyId) {
  const ids = new Set(accountIds);
  let rows;
  try {
    rows = await api(`/organizations/${state.selectedOrgId}/ledger/summary?fiscal_year_id=${fyId}`);
  } catch {
    return;
  }
  const bad = (rows || []).filter((r) => ids.has(r.account_id)
    && isAgainstNature(accountNature(accountById(r.account_id)), r.balance_side));
  if (!bad.length) return;
  const list = bad.slice(0, 3).map((r) => {
    const a = accountById(r.account_id);
    return `«${a ? a.name : r.name}» (ماهیت ${natureLabel[accountNature(a)]}، مانده ${sideLabel(r.balance_side)} ${formatNum(r.balance)})`;
  }).join("، ");
  toast(`⚠ مانده خلاف ماهیت: ${list}${bad.length > 3 ? ` و ${formatNum(bad.length - 3)} حساب دیگر` : ""}`, "warn");
}

async function afterLogin() {
  await refreshMe();
  const hasOrg = await ensureCompany();
  if (!hasOrg) {
    showPanel("companies");
    toast("اولین شرکت را بسازید", "ok");
    return;
  }
  await loadFiscalYears();
  await loadAccounts();
  await loadJournal();
  salesScopeChanged();
  showPanel("dashboard");
}

$("loginBtn").addEventListener("click", async () => {
  try {
    const out = await api("/auth/login", {
      method: "POST",
      body: JSON.stringify({ phone: $("phone").value, password: $("password").value }),
    });
    state.token = out.token;
    localStorage.setItem("avent_token", state.token);
    toast("وارد شدید", "ok");
    await afterLogin();
  } catch (e) { toast(e.message, "err"); }
});

$("registerBtn").addEventListener("click", async () => {
  try {
    const out = await api("/auth/register", {
      method: "POST",
      body: JSON.stringify({
        phone: $("phone").value,
        password: $("password").value,
        full_name: $("fullName").value,
      }),
    });
    state.token = out.token;
    localStorage.setItem("avent_token", state.token);
    toast("ثبت‌نام شد", "ok");
    await afterLogin();
  } catch (e) { toast(e.message, "err"); }
});

$("logoutBtn").addEventListener("click", () => {
  state.token = "";
  state.user = null;
  state.orgs = [];
  state.selectedFyId = "";
  state.fiscalYears = [];
  state.accounts = [];
  state.tafzili = [];
  state.tafziliLinks = [];
  state.journalEntries = [];
  state.repSeq++;
  clearRepView();
  resetJeForm();
  salesScopeChanged();
  localStorage.removeItem("avent_token");
  $("userLabel").textContent = "";
  setLoggedIn(false);
  toast("خارج شدید", "ok");
});

$("createFyBtn").addEventListener("click", async () => {
  if (!state.selectedOrgId) {
    toast("خطا در بارگذاری شرکت", "err");
    return;
  }
  const editId = $("fyEditId").value;
  const datesLocked = $("fyStart").disabled;
  let startISO = "";
  let endISO = "";
  if (!editId || !datesLocked) {
    try {
      startISO = Jalali.readInputISO($("fyStart"), "شروع");
      endISO = Jalali.readInputISO($("fyEnd"), "پایان");
    } catch (e) {
      toast(e.message, "err");
      return;
    }
  }
  const body = { name: $("fyName").value };
  if (!editId || !datesLocked) {
    body.start_date = startISO;
    body.end_date = endISO;
  }
  try {
    if (editId) {
      await api(`/fiscal-years/${editId}`, {
        method: "PATCH",
        body: JSON.stringify(body),
      });
      toast("سال مالی به‌روزرسانی شد", "ok");
    } else {
      await api(`/organizations/${state.selectedOrgId}/fiscal-years`, {
        method: "POST",
        body: JSON.stringify(body),
      });
      toast("سال مالی ساخته شد", "ok");
    }
    resetFyForm();
    await loadFiscalYears();
    await loadJournal();
  } catch (e) { toast(e.message, "err"); }
});

$("cancelFyEditBtn").addEventListener("click", () => {
  resetFyForm();
});

$("createOrgBtn")?.addEventListener("click", () => saveOrganization());
$("cancelOrgEditBtn")?.addEventListener("click", () => resetOrgForm());
$("orgSearch")?.addEventListener("input", (e) => {
  state.orgSearch = e.target.value;
  renderCompaniesTable();
});
$("orgName")?.addEventListener("keydown", (e) => {
  if (e.key === "Enter") {
    e.preventDefault();
    saveOrganization();
  }
});
$("companySelect")?.addEventListener("change", (e) => {
  const id = e.target.value;
  if (id) switchCompany(id);
  else fillCompanySelect();
});
$("companyNameSide")?.addEventListener("click", () => showPanel("companies"));
$("companyNameSide")?.classList.add("clickable");

$("fySearch")?.addEventListener("input", (e) => {
  state.fySearch = e.target.value;
  renderFiscalYearsTable();
});
$("fyStatusFilter")?.addEventListener("change", (e) => {
  state.fyStatusFilter = e.target.value;
  renderFiscalYearsTable();
});
document.querySelectorAll("[data-fy-sort]").forEach((btn) => {
  btn.addEventListener("click", () => {
    const key = btn.getAttribute("data-fy-sort");
    if (state.fySort.key === key) {
      state.fySort.dir = state.fySort.dir === "asc" ? "desc" : "asc";
    } else {
      state.fySort = { key, dir: key === "name" || key === "status" ? "asc" : "desc" };
    }
    renderFiscalYearsTable();
  });
});

$("createAccBtn")?.addEventListener("click", () => submitAccount());
$("accResetBtn")?.addEventListener("click", () => resetAccForm(true));
document.querySelectorAll("[data-acc-mode]").forEach((btn) => {
  btn.addEventListener("click", () => {
    $("accName").value = "";
    const codeEl = $("accCode");
    if (codeEl) {
      codeEl.value = "";
      codeEl.dataset.suggested = "1";
    }
    setAccMode(btn.dataset.accMode);
  });
});
$("accParent")?.addEventListener("change", () => {
  const codeEl = $("accCode");
  if (codeEl) codeEl.dataset.suggested = "1";
  applyParentInference();
});
$("accTafParent")?.addEventListener("change", () => {
  const codeEl = $("accCode");
  if (codeEl && (codeEl.dataset.suggested === "1" || !codeEl.value.trim())) {
    codeEl.value = suggestNextCode(null, "detail");
    codeEl.dataset.suggested = "1";
  }
  updateAccCodeMsg();
  updateAccContextBar();
});
$("accCode")?.addEventListener("input", () => {
  $("accCode").dataset.suggested = "0";
  updateAccCodeMsg();
});
$("accSearch")?.addEventListener("input", (e) => {
  state.accSearch = e.target.value;
  renderAccountsTable();
});
$("accName")?.addEventListener("keydown", (e) => {
  if (e.key === "Enter") {
    e.preventDefault();
    submitAccount();
  }
});
$("accCode")?.addEventListener("keydown", (e) => {
  if (e.key === "Enter") {
    e.preventDefault();
    $("accName")?.focus();
  }
});

$("confirmOkBtn")?.addEventListener("click", async () => {
  const fn = confirmResolver;
  closeConfirm();
  if (fn) await fn();
});
document.querySelectorAll("[data-confirm-cancel]").forEach((el) => {
  el.addEventListener("click", () => closeConfirm());
});
$("codeEditForm")?.addEventListener("submit", (e) => {
  e.preventDefault();
  saveCodeEdit();
});
$("accTypesBtn")?.addEventListener("click", () => openTypesModal());
$("typesForm")?.addEventListener("submit", (e) => {
  e.preventDefault();
  saveCustomType();
});
$("typesCancelEdit")?.addEventListener("click", () => {
  resetTypesForm();
  renderTypesList();
  $("typesName").focus();
});
document.querySelectorAll("[data-types-close]").forEach((el) => {
  el.addEventListener("click", () => closeTypesModal());
});
document.querySelectorAll("[data-code-edit-cancel]").forEach((el) => {
  el.addEventListener("click", () => closeCodeEdit());
});

document.addEventListener("keydown", (e) => {
  const tag = (e.target && e.target.tagName) || "";
  const typing = tag === "INPUT" || tag === "TEXTAREA" || tag === "SELECT" || e.target?.isContentEditable;
  const modalOpen = !$("confirmModal")?.classList.contains("hidden");
  if (!$("codeEditModal")?.classList.contains("hidden")) {
    if (e.key === "Escape") closeCodeEdit();
    return;
  }
  if (!modalOpen && !$("typesModal")?.classList.contains("hidden")) {
    if (e.key === "Escape") closeTypesModal();
    return;
  }
  if (!$("tbModal")?.classList.contains("hidden")) {
    if (e.key === "Escape") closeTbModal();
    return;
  }
  if (!$("jeViewModal")?.classList.contains("hidden")) {
    if (e.key === "Escape") closeJeView();
    return;
  }
  if (e.key === "Backspace" && !typing && !modalOpen && state.panel === "reports"
    && state.report?.kind === "tb" && state.tb?.path.length) {
    e.preventDefault();
    tbBack();
    return;
  }

  if (e.key === "Escape") {
    if (modalOpen) {
      closeConfirm();
      return;
    }
    if (state.panel === "accounts") resetAccForm(true);
    if (state.panel === "journal") {
      closeAllAccSuggest();
      resetJeForm();
    }
    return;
  }

  if (modalOpen) return;

  if ((e.ctrlKey || e.metaKey) && e.key === "Enter") {
    if (state.panel === "accounts") {
      e.preventDefault();
      submitAccount();
      return;
    }
    if (state.panel === "journal") {
      e.preventDefault();
      submitJournal();
      return;
    }
  }

  if (e.ctrlKey && !e.shiftKey && !e.altKey && e.code === "Space" && state.panel === "journal") {
    const row = e.target?.closest?.(".je-line");
    if (row) {
      e.preventDefault();
      copyDescriptionFromAbove(row);
      return;
    }
  }

  if ((e.ctrlKey || e.metaKey) && !e.shiftKey && !e.altKey && e.code === "KeyX" && state.panel === "journal") {
    const row = e.target?.closest?.(".je-line") || null;
    if (row || !typing) {
      e.preventDefault();
      balanceJeLine(row);
      return;
    }
  }

  if ((e.ctrlKey || e.metaKey) && (e.key === "l" || e.key === "L" || e.code === "KeyL") && state.panel === "journal") {
    e.preventDefault();
    addJeLine();
    $("jeLines")?.lastElementChild?.querySelector(".je-grp-input")?.focus();
    return;
  }

  if (typing && e.key !== "/") return;

  if (state.panel === "journal" && e.key === "/" && !e.ctrlKey) {
    e.preventDefault();
    $("jeSearch")?.focus();
    $("jeSearch")?.select();
    return;
  }

  if (state.panel === "accounts") {
    if (e.key === "1" && !e.ctrlKey && !e.metaKey && !e.altKey) {
      e.preventDefault();
      $("accName").value = "";
      const codeEl = $("accCode");
      if (codeEl) { codeEl.value = ""; codeEl.dataset.suggested = "1"; }
      setAccMode("group");
      $("accCode")?.focus();
    } else if (e.key === "2" && !e.ctrlKey && !e.metaKey && !e.altKey) {
      e.preventDefault();
      $("accName").value = "";
      const codeEl = $("accCode");
      if (codeEl) { codeEl.value = ""; codeEl.dataset.suggested = "1"; }
      setAccMode("ledger");
    } else if (e.key === "3" && !e.ctrlKey && !e.metaKey && !e.altKey) {
      e.preventDefault();
      $("accName").value = "";
      const codeEl = $("accCode");
      if (codeEl) { codeEl.value = ""; codeEl.dataset.suggested = "1"; }
      setAccMode("detail");
    } else if (e.key === "4" && !e.ctrlKey && !e.metaKey && !e.altKey) {
      e.preventDefault();
      $("accName").value = "";
      const codeEl = $("accCode");
      if (codeEl) { codeEl.value = ""; codeEl.dataset.suggested = "1"; }
      setAccMode("floating");
    } else if (e.key === "/" && !e.ctrlKey) {
      e.preventDefault();
      $("accSearch")?.focus();
      $("accSearch")?.select();
    } else if (e.key === "Delete" && state.accSelectedId && !typing) {
      e.preventDefault();
      const acc = accountById(state.accSelectedId);
      if (!acc) return;
      const btn = document.querySelector(`[data-delete="${acc.id}"]`);
      if (btn && !btn.disabled) btn.click();
    }
  }
});

$("fySelect")?.addEventListener("change", (e) => switchFiscalYear(e.target.value));

$("addJeLineBtn")?.addEventListener("click", () => {
  addJeLine();
  $("jeLines")?.lastElementChild?.querySelector(".je-grp-input")?.focus();
});
$("createJeBtn")?.addEventListener("click", () => submitJournal());
$("jeResetBtn")?.addEventListener("click", () => resetJeForm());
$("jeSearch")?.addEventListener("input", (e) => {
  state.jeSearch = e.target.value;
  renderJournalTable();
});
$("jeStatusFilter")?.addEventListener("change", (e) => {
  state.jeStatusFilter = e.target.value;
  renderJournalTable();
});
document.querySelectorAll("[data-je-sort]").forEach((btn) => {
  btn.addEventListener("click", () => {
    const key = btn.getAttribute("data-je-sort");
    if (state.jeSort.key === key) {
      state.jeSort.dir = state.jeSort.dir === "asc" ? "desc" : "asc";
    } else {
      state.jeSort = { key, dir: key === "description" || key === "status" ? "asc" : "desc" };
    }
    renderJournalTable();
  });
});
$("jePrintBtn")?.addEventListener("click", () => printJournalList());
$("jeExcelBtn")?.addEventListener("click", () => exportJournalExcel());
$("accPrintBtn")?.addEventListener("click", () => printAccounts());
$("accExcelBtn")?.addEventListener("click", () => exportAccountsExcel());
$("jeDate")?.addEventListener("change", () => validateJeForm());
$("jeDate")?.addEventListener("keydown", (e) => {
  if (e.key === "Enter" && !e.ctrlKey && !e.metaKey) {
    e.preventDefault();
    validateJeForm();
    focusField($("jeDesc"));
  }
});
$("jeDesc")?.addEventListener("keydown", (e) => {
  if (e.key === "Enter" && !e.ctrlKey && !e.metaKey) {
    e.preventDefault();
    focusField(document.querySelector(".je-grp-input"));
  }
});

function sideLabel(side) {
  if (side === "debit") return "بدهکار";
  if (side === "credit") return "بستانکار";
  return "صفر";
}

/* Report account picker values are "acc:<id>" for معین and "taf:<id>" for تفصیلی/شناور. */
function fillRepAccounts() {
  const sel = $("repAccount");
  if (!sel) return;
  const current = sel.value;
  sel.innerHTML = `<option value="">حساب معین / تفصیلی / شناور…</option>`;
  const addGroup = (label, items) => {
    if (!items.length) return;
    const og = document.createElement("optgroup");
    og.label = label;
    for (const [value, code, name] of items) {
      const opt = document.createElement("option");
      opt.value = value;
      opt.textContent = `${codeText(code)} — ${name}`;
      og.appendChild(opt);
    }
    sel.appendChild(og);
  };
  const byFull = (a, b) => a[1].localeCompare(b[1], "en", { numeric: true });
  addGroup("معین", state.accounts.filter((a) => a.is_postable)
    .map((a) => [`acc:${a.id}`, fullAccountCode(a), a.name]).sort(byFull));
  addGroup("تفصیلی", state.tafzili.filter((t) => t.account_id)
    .map((t) => [`taf:${t.id}`, fullTafziliCode(t, accountById(t.account_id)), t.name]).sort(byFull));
  addGroup("شناور", state.tafzili.filter((t) => !t.account_id)
    .map((t) => [`taf:${t.id}`, String(t.code), t.name]).sort(byFull));
  if ([...sel.options].some((o) => o.value === current)) sel.value = current;
}

function fyNameById(id) {
  return state.fiscalYears.find((f) => f.id === id)?.name || id || "—";
}

function setReportView(report) {
  state.report = report;
  const empty = $("repEmpty");
  const thead = $("repThead");
  const tbody = $("repTbody");
  const tfoot = $("repTfoot");
  const title = $("repTitle");
  const meta = $("repMeta");
  const summary = $("repSummary");
  const printBtn = $("repPrintBtn");
  const excelBtn = $("repExcelBtn");

  document.querySelectorAll(".rep-tab").forEach((btn) => {
    btn.classList.toggle("active", report && btn.dataset.rep === report.kind);
  });
  renderRepCrumbs(report);

  if (!report) {
    if (title) title.textContent = "گزارشی انتخاب نشده";
    if (meta) meta.textContent = "سال مالی را انتخاب و یکی از گزارش‌ها را بزنید";
    if (summary) summary.textContent = "";
    if (thead) thead.innerHTML = "";
    if (tbody) tbody.innerHTML = "";
    if (tfoot) tfoot.innerHTML = "";
    if (empty) {
      empty.textContent = "برای مشاهده گزارش، یکی از انواع بالا را انتخاب کنید";
      empty.classList.remove("hidden");
    }
    if (printBtn) printBtn.disabled = true;
    if (excelBtn) excelBtn.disabled = true;
    return;
  }

  if (title) title.textContent = report.title;
  if (meta) meta.textContent = report.meta || "";
  if (summary) {
    summary.textContent = report.summary || "";
    summary.className = `rep-summary${report.ok === false ? " bad" : report.ok ? " ok" : ""}`;
  }
  if (printBtn) printBtn.disabled = false;
  if (excelBtn) excelBtn.disabled = false;

  const numHeads = report.numHeads || report.rows?.find((r) => r.numCols && !r._class)?.numCols || new Set();
  thead.innerHTML = `<tr>${report.columns.map((c, i) =>
    `<th${numHeads.has(i) ? ' class="num"' : ""}>${escapeHtml(c)}</th>`).join("")}</tr>`;
  if (!(report.rows || []).length) {
    tbody.innerHTML = "";
    tfoot.innerHTML = "";
    empty.textContent = report.emptyText || "داده‌ای برای این گزارش نیست";
    empty.classList.remove("hidden");
    return;
  }
  empty.classList.add("hidden");
  tbody.innerHTML = report.rows.map((row) => {
    const clickable = row._key ? (report.onRowOpen ? "rep-drill" : "rep-clickable") : "";
    const classes = [row._class, clickable].filter(Boolean).join(" ");
    const cls = classes ? ` class="${classes}"` : "";
    const key = row._key
      ? ` data-key="${escapeHtml(row._key)}" title="${escapeHtml(row._title || "برای دیدن اسناد کلیک کنید")}"${report.onRowOpen ? ' tabindex="0"' : ""}`
      : "";
    const cells = row.cells.map((cell, i) => {
      const isNum = row.numCols && row.numCols.has(i);
      return `<td class="${isNum ? "num" : ""}">${cell}</td>`;
    }).join("");
    return `<tr${cls}${key}>${cells}</tr>`;
  }).join("");
  if (report.onRowOpen) {
    tbody.querySelectorAll("tr[data-key]").forEach((tr) => {
      tr.addEventListener("click", () => report.onRowOpen(tr.dataset.key));
      tr.addEventListener("keydown", (e) => {
        if (e.key === "Enter") {
          e.preventDefault();
          report.onRowOpen(tr.dataset.key);
        } else if (e.key === "ArrowDown" || e.key === "ArrowUp") {
          e.preventDefault();
          const sib = e.key === "ArrowDown" ? tr.nextElementSibling : tr.previousElementSibling;
          if (sib?.dataset.key) sib.focus();
        }
      });
    });
  } else if (report.onRowClick) {
    tbody.querySelectorAll("tr[data-key]").forEach((tr) => {
      tr.addEventListener("click", () => toggleReportDetail(report, tr));
    });
  }
  if (report.onRowDownload) {
    tbody.querySelectorAll("[data-rep-download]").forEach((btn) => {
      btn.addEventListener("click", (e) => {
        e.stopPropagation();
        report.onRowDownload(report, btn.dataset.repDownload);
      });
    });
  }
  tfoot.innerHTML = (report.foot || []).map((row) => {
    const cells = row.cells.map((cell, i) => {
      const isNum = row.numCols && row.numCols.has(i);
      return `<td class="${isNum ? "num" : ""}">${cell}</td>`;
    }).join("");
    return `<tr>${cells}</tr>`;
  }).join("");
}

/* Breadcrumb trail of a drill-down report: report.crumbs = [{ label, go? }] (last = current view),
   report.crumbActions = [{ label, run }] buttons at the end. */
function renderRepCrumbs(report) {
  const nav = $("repCrumbs");
  if (!nav) return;
  const crumbs = report?.crumbs || [];
  const actions = report?.crumbActions || [];
  if (!crumbs.length && !actions.length) {
    nav.innerHTML = "";
    nav.classList.add("hidden");
    return;
  }
  nav.classList.remove("hidden");
  const trail = crumbs.map((c, i) => (i < crumbs.length - 1 && c.go
    ? `<button type="button" class="rep-crumb" data-crumb="${i}">${c.label}</button>`
    : `<span class="rep-crumb current">${c.label}</span>`)).join('<span class="rep-crumb-sep">‹</span>');
  const buttons = actions.map((a, i) =>
    `<button type="button" class="btn btn-ghost btn-sm" data-crumb-action="${i}">${escapeHtml(a.label)}</button>`).join("");
  nav.innerHTML = `<div class="rep-crumb-trail">${trail}</div><div class="rep-crumb-actions">${buttons}</div>`;
  nav.querySelectorAll("[data-crumb]").forEach((btn) => {
    btn.addEventListener("click", () => crumbs[+btn.dataset.crumb].go());
  });
  nav.querySelectorAll("[data-crumb-action]").forEach((btn) => {
    btn.addEventListener("click", () => actions[+btn.dataset.crumbAction].run());
  });
}

/* Expand/collapse the detail row under a clickable report row; detail HTML comes from report.onRowClick. */
async function toggleReportDetail(report, tr) {
  const next = tr.nextElementSibling;
  if (next?.classList.contains("rep-detail")) {
    next.remove();
    tr.classList.remove("rep-open");
    return;
  }
  const detail = document.createElement("tr");
  detail.className = "rep-detail";
  detail.innerHTML = `<td colspan="${report.columns.length}"><div class="muted">در حال بارگذاری اسناد…</div></td>`;
  tr.after(detail);
  tr.classList.add("rep-open");
  try {
    const html = await report.onRowClick(tr.dataset.key);
    if (state.report === report && detail.isConnected) detail.firstElementChild.innerHTML = html;
  } catch (e) {
    if (detail.isConnected) detail.firstElementChild.innerHTML = `<div class="muted">${escapeHtml(e.message)}</div>`;
  }
}

function clearRepView() {
  setReportView(null);
}

function requireRepFy() {
  if (!state.selectedOrgId) {
    toast("خطا در بارگذاری شرکت", "err");
    return null;
  }
  const fyID = state.selectedFyId;
  if (!fyID) {
    toast("سال مالی فعال را از نوار بالا انتخاب کنید", "err");
    return null;
  }
  return fyID;
}

function numCols(...idxs) {
  return new Set(idxs);
}

/* Account ledger rows: one per معین + تفصیلی/شناور pair (as in the trial balance), keyed
   "<accountId>:<tafziliId|none>". selected ("acc:<id>" / "taf:<id>") keeps only that account's pairs. */
function accountLedgerRows(lines, selected) {
  const [selKind, selID] = selected ? selected.split(":") : ["", ""];
  return lines
    .filter((l) => !selKind
      || (selKind === "acc" && l.account_id === selID)
      || (selKind === "taf" && l.tafzili_id === selID))
    .map((l) => ({
      key: `${l.account_id}:${l.tafzili_id || "none"}`,
      code: l.full_code,
      names: [l.group_name, l.ledger_name, l.tafzili_name].filter(Boolean),
      tafKind: l.tafzili_id ? (l.tafzili_kind === "nested" ? "تفصیلی" : "شناور") : "",
      debit: l.debit || 0,
      credit: l.credit || 0,
      balanceDebit: l.balance_debit || 0,
      balanceCredit: l.balance_credit || 0,
    }));
}

function nameChainHtml(names, tafKind) {
  const parts = names.map((n, i) => (i === names.length - 1
    ? `<strong>${escapeHtml(n)}</strong>`
    : `<span class="name-parent">${escapeHtml(n)}</span>`));
  const badge = tafKind ? ` <span class="badge badge-taf">${tafKind}</span>` : "";
  return `${parts.join(' <span class="name-sep">›</span> ')}${badge}`;
}

function fetchPairStatement(key, fyID) {
  const [accountID, tafziliID] = key.split(":");
  return api(
    `/organizations/${state.selectedOrgId}/ledger/accounts/${accountID}?fiscal_year_id=${fyID}&tafzili_id=${tafziliID}`
  );
}

async function mapLimit(items, limit, fn) {
  const out = new Array(items.length);
  let next = 0;
  const worker = async () => {
    while (next < items.length) {
      const i = next++;
      out[i] = await fn(items[i], i);
    }
  };
  await Promise.all(Array.from({ length: Math.min(limit, items.length) }, worker));
  return out;
}

const ACCOUNT_FILE_COLUMNS = ["کد کامل", "نام", "شماره سند", "تاریخ", "شرح", "بدهکار", "بستانکار", "مانده بدهکار", "مانده بستانکار"];

const bySide = (amount, side) => [side === "debit" ? amount : 0, side === "credit" ? amount : 0];

/* One account ledger row as its own file: every document line repeats the full code and name, then «جمع». */
function accountPairCsvRows(r, led) {
  const name = r.names.join(" › ");
  const rows = [ACCOUNT_FILE_COLUMNS];
  if (led.opening_debit || led.opening_credit) {
    rows.push([r.code, name, "", "", "افتتاحیه (سال‌های قبل)", led.opening_debit, led.opening_credit,
      ...bySide(led.opening_balance, led.opening_side)]);
  }
  for (const m of led.movements || []) {
    rows.push([r.code, name, m.entry_no, formatDate(m.entry_date), m.line_description || m.entry_description || "",
      m.debit, m.credit, ...bySide(m.running_balance, m.running_side)]);
  }
  rows.push(["جمع", "", "", "", "", led.closing_debit, led.closing_credit,
    ...bySide(led.closing_balance, led.closing_side)]);
  return rows;
}

async function downloadAccountPair(report, key) {
  const { list, fyID } = report.ledgerData;
  const r = list.find((x) => x.key === key);
  if (!r) return;
  try {
    const led = await fetchPairStatement(key, fyID);
    downloadCSV(`account-${r.code}.csv`, accountPairCsvRows(r, led));
  } catch (e) {
    toast(e.message, "err");
  }
}

/* Toolbar Excel of the account ledger: one file per row, never one file for all. */
function downloadAccountLedgerFiles(report) {
  const { list } = report.ledgerData;
  if (!list.length) {
    toast("ردیفی برای خروجی نیست", "err");
    return;
  }
  const run = async () => {
    for (const r of list) {
      await downloadAccountPair(report, r.key);
      await new Promise((res) => setTimeout(res, 350));
    }
    toast(`${formatNum(list.length)} فایل اکسل دانلود شد`, "ok");
  };
  if (list.length === 1) {
    run();
    return;
  }
  confirmAction({
    title: "خروجی اکسل دفتر حساب",
    message: `${formatNum(list.length)} ردیف، هر کدام در یک فایل اکسل جدا دانلود می‌شود. اگر مرورگر پرسید، دانلود چند فایل را مجاز کنید.`,
    okText: "دانلود",
    onConfirm: run,
  });
}

/* Printable account ledger with every row's documents under it. */
async function buildAccountLedgerPrint(report) {
  const { list, total, fyID } = report.ledgerData;
  const statements = await mapLimit(list, 6, (r) => fetchPairStatement(r.key, fyID));
  const columns = ACCOUNT_FILE_COLUMNS;
  const lines = [];
  list.forEach((r, i) => {
    lines.push({
      cls: "sum-row",
      cells: [r.code, r.names.join(" › "), "", "", "", r.debit, r.credit, r.balanceDebit, r.balanceCredit],
    });
    const led = statements[i];
    if (led.opening_debit || led.opening_credit) {
      lines.push({
        cls: "opening-row",
        cells: ["", "", "", "", "افتتاحیه (سال‌های قبل)", led.opening_debit, led.opening_credit,
          ...bySide(led.opening_balance, led.opening_side)],
      });
    }
    for (const m of led.movements || []) {
      lines.push({
        cls: "doc-row",
        cells: ["", "", m.entry_no, formatDate(m.entry_date), m.line_description || m.entry_description || "",
          m.debit, m.credit, ...bySide(m.running_balance, m.running_side)],
      });
    }
  });
  const totalCells = ["جمع", "", "", "", "", total.debit, total.credit, total.balanceDebit, total.balanceCredit];

  const amountIdx = new Set([5, 6, 7, 8]);
  const cellHtml = (line, v, i) => {
    if (amountIdx.has(i)) return `<td class="num">${v === "" ? "" : formatNum(v)}</td>`;
    if (i === 0 && line.cls === "sum-row") return `<td>${codeHtml(v)}</td>`;
    if (i === 2 && line.cls === "doc-row") return `<td class="indent">#${formatNum(v)}</td>`;
    return `<td>${escapeHtml(v)}</td>`;
  };
  const printHtml = `
    <h1>${escapeHtml(report.title)}</h1>
    <p>${escapeHtml(report.meta?.split(" · برای")[0] || "")}</p>
    <table>
      <thead><tr>${columns.map((c, i) => `<th${amountIdx.has(i) ? ' class="num"' : ""}>${c}</th>`).join("")}</tr></thead>
      <tbody>${lines.map((l) => `<tr class="${l.cls}">${l.cells.map((v, i) => cellHtml(l, v, i)).join("")}</tr>`).join("")
        || `<tr><td colspan="${columns.length}">بدون داده</td></tr>`}</tbody>
      <tfoot><tr>${totalCells.map((v, i) => (amountIdx.has(i)
        ? `<td class="num">${v === "" ? "" : formatNum(v)}</td>`
        : `<td>${escapeHtml(v)}</td>`)).join("")}</tr></tfoot>
    </table>`;
  return printHtml;
}

/* Documents of one معین + تفصیلی/شناور pair, as a nested table under its account ledger row. */
async function accountStatementHtml(key, fyID) {
  const led = await fetchPairStatement(key, fyID);
  const moves = led.movements || [];
  const head = ["شماره سند", "تاریخ", "شرح", "بدهکار", "بستانکار", "مانده", "ماهیت"];
  const numIdx = new Set([3, 4, 5]);
  const row = (cells, cls = "") => `<tr${cls ? ` class="${cls}"` : ""}>${cells
    .map((c, i) => `<td${numIdx.has(i) ? ' class="num"' : ""}>${c}</td>`).join("")}</tr>`;
  const body = [];
  if (led.opening_debit || led.opening_credit) {
    body.push(row([
      "", "", "افتتاحیه (سال‌های قبل)",
      formatNum(led.opening_debit), formatNum(led.opening_credit),
      formatNum(led.opening_balance), sideLabel(led.opening_side),
    ], "rep-sub-opening"));
  }
  for (const m of moves) {
    body.push(row([
      `#${formatNum(m.entry_no)}`,
      formatDate(m.entry_date),
      escapeHtml(m.line_description || m.entry_description || "—"),
      formatNum(m.debit), formatNum(m.credit),
      formatNum(m.running_balance), sideLabel(m.running_side),
    ]));
  }
  if (!body.length) return `<div class="muted">در این سال مالی سندی برای این حساب ثبت نشده است</div>`;
  const foot = row([
    "", "", "جمع سال / مانده",
    formatNum(led.period_debit), formatNum(led.period_credit),
    formatNum(led.closing_balance), sideLabel(led.closing_side),
  ]);
  return `<table class="rep-sub-table">
    <thead><tr>${head.map((h, i) => `<th${numIdx.has(i) ? ' class="num"' : ""}>${h}</th>`).join("")}</tr></thead>
    <tbody>${body.join("")}</tbody>
    <tfoot>${foot}</tfoot>
  </table>`;
}

/* ——— Trial balance: range + level popup, then drill down level by level to the account ledger ——— */
const TB_LEVELS = ["type", "kol", "moin", "taf"];
const tbLevelLabel = { type: "گروه حساب", kol: "کل", moin: "معین", taf: "تفصیلی" };
const TYPE_ORDER = ["asset", "liability", "equity", "revenue", "expense", "memorandum"];

/* Independent custom groups are their own group; subtypes stay under their standard group. */
function tbTypeKey(l) {
  const a = accountById(l.account_id);
  if (a?.account_type === "custom" && a.custom_type_id) return `ct:${a.custom_type_id}`;
  return a?.account_type || l.account_type;
}

/* The row a trial balance line belongs to at a level: key, code, name chain and normal side. */
function tbNode(level, l) {
  const acc = accountById(l.account_id);
  const moinCode = [l.group_code, l.ledger_code].filter(Boolean).join(CODE_SEP);
  switch (level) {
    case "type": {
      const key = tbTypeKey(l);
      const ct = key.startsWith("ct:") ? customTypeById(key.slice(3)) : null;
      const idx = TYPE_ORDER.indexOf(key);
      return {
        key,
        code: "",
        names: [ct ? ct.name : (typeLabel[key] || key)],
        nature: ct ? ct.nature : (baseNature[key] || "none"),
        order: ct ? TYPE_ORDER.length : (idx < 0 ? TYPE_ORDER.length + 1 : idx),
      };
    }
    case "kol":
      if (!l.group_id) return { key: l.account_id, code: l.ledger_code, names: [l.ledger_name], nature: accountNature(acc) };
      return { key: l.group_id, code: l.group_code, names: [l.group_name], nature: accountNature(accountById(l.group_id)) };
    case "moin":
      return { key: l.account_id, code: moinCode, names: [l.group_name, l.ledger_name].filter(Boolean), nature: accountNature(acc) };
    default:
      return {
        key: `${l.account_id}:${l.tafzili_id || "none"}`,
        code: l.full_code || moinCode,
        names: [l.group_name, l.ledger_name, l.tafzili_id ? l.tafzili_name : "بدون تفصیلی"].filter(Boolean),
        tafKind: l.tafzili_id ? (l.tafzili_kind === "nested" ? "تفصیلی" : "شناور") : "",
        nature: accountNature(acc),
      };
  }
}

/* Sums lines into one row per node; balances are netted on the aggregated row, as a trial balance reads. */
function tbAggregate(lines, level) {
  const map = new Map();
  for (const l of lines) {
    const n = tbNode(level, l);
    let row = map.get(n.key);
    if (!row) {
      row = { ...n, od: 0, oc: 0, pd: 0, pc: 0, lines: [] };
      map.set(n.key, row);
    }
    row.od += l.opening_debit || 0;
    row.oc += l.opening_credit || 0;
    row.pd += l.period_debit ?? l.debit ?? 0;
    row.pc += l.period_credit ?? l.credit ?? 0;
    row.lines.push(l);
  }
  const rows = [...map.values()];
  for (const r of rows) {
    const open = r.od - r.oc;
    const close = open + r.pd - r.pc;
    r.openD = Math.max(open, 0);
    r.openC = Math.max(-open, 0);
    r.balD = Math.max(close, 0);
    r.balC = Math.max(-close, 0);
    r.side = close > 0 ? "debit" : close < 0 ? "credit" : "zero";
  }
  if (level === "type") rows.sort((a, b) => a.order - b.order || a.names[0].localeCompare(b.names[0], "fa"));
  return rows;
}

/* Next level when a row is opened, or null when the row is a leaf (its ledger is shown instead). */
function tbNextLevel(level, row) {
  if (level === "taf") return null;
  if (level === "moin") return row.lines.some((l) => l.tafzili_id) ? "taf" : null;
  return TB_LEVELS[TB_LEVELS.indexOf(level) + 1];
}

/* "at": only the chosen level; "upto": a tree from گروه حساب down to the chosen level. */
function tbRootLevel() {
  return state.tb.mode === "upto" ? TB_LEVELS[0] : state.tb.level;
}

function tbCurrentLevel() {
  const step = state.tb.path.at(-1);
  return step ? step.next : tbRootLevel();
}

/* Levels shown together in the current view, from the current level down. */
function tbViewLevels(level) {
  const from = TB_LEVELS.indexOf(level);
  const to = TB_LEVELS.indexOf(state.tb.level);
  return state.tb.mode === "upto" && from < to ? TB_LEVELS.slice(from, to + 1) : [level];
}

function tbFilteredLines() {
  const { data, path } = state.tb;
  return (data?.lines || []).filter((l) => path.every((p) => tbNode(p.level, l).key === p.key));
}

function tbCrumbLabel(node) {
  const name = escapeHtml(node.names.at(-1) || "");
  return node.code ? `${codeHtml(node.code)} ${name}` : name;
}

/* Names shown in a row (ordered کل › معین › تفصیلی): drop ancestors already on the breadcrumb trail. */
function tbRowNames(node, level) {
  const above = new Set(state.tb.path.map((p) => p.level));
  if (level === "taf") return node.names.slice(above.has("moin") ? -1 : -2);
  if (level === "moin" && above.has("kol")) return node.names.slice(-1);
  return node.names;
}

const tbRowKey = (level, key) => `${level}|${key}`;

/* Rows of the current view with their depth; tree children follow their parent. */
function tbViewRows(level) {
  const levels = tbViewLevels(level);
  const out = [];
  const walk = (rows, depth, chain) => {
    const lvl = levels[depth];
    for (const row of rows) {
      const myChain = [...chain, { level: lvl, row }];
      const next = tbNextLevel(lvl, row);
      const childLevel = levels[depth + 1];
      const expanded = Boolean(childLevel) && next === childLevel;
      out.push({ row, level: lvl, depth, chain: myChain, next, expanded });
      if (expanded) walk(tbAggregate(row.lines, childLevel), depth + 1, myChain);
    }
  };
  walk(tbAggregate(tbFilteredLines(), level), 0, []);
  return out;
}

/* Opening a row drills into it; in tree view its ancestors join the breadcrumb trail too. */
function tbOpen(rowKey) {
  const tb = state.tb;
  const item = tb.viewIndex?.get(rowKey);
  if (!item) return;
  item.chain.forEach(({ level, row }, i) => {
    const next = i < item.chain.length - 1 ? item.chain[i + 1].level : tbNextLevel(level, row);
    tb.path.push({
      level,
      key: row.key,
      rowKey: tbRowKey(level, row.key),
      next: next || "ledger",
      ledgerKey: level === "moin" ? `${row.key}:none` : row.key,
      label: next ? tbCrumbLabel(row) : `دفتر حساب ${tbCrumbLabel(row)}`,
      names: row.names,
    });
  });
  renderTbView();
}

function tbGoTo(depth) {
  const tb = state.tb;
  const back = tb.path[depth]?.rowKey;
  tb.path = tb.path.slice(0, depth);
  renderTbView(back);
}

function tbBack() {
  if (state.tb?.path.length) tbGoTo(state.tb.path.length - 1);
}

function tbCrumbs() {
  const tb = state.tb;
  const root = tb.mode === "upto" ? `تراز تا سطح ${tbLevelLabel[tb.level]}` : `تراز در سطح ${tbLevelLabel[tb.level]}`;
  return [
    { label: escapeHtml(root), go: () => tbGoTo(0) },
    ...tb.path.map((p, i) => ({ label: p.label, go: () => tbGoTo(i + 1) })),
  ];
}

function tbCrumbActions() {
  const actions = [];
  if (state.tb.path.length) actions.push({ label: "بازگشت (Backspace)", run: tbBack });
  actions.push({ label: "تغییر بازه و سطح", run: openTbModal });
  return actions;
}

function tbMeta() {
  const tb = state.tb;
  return `${tb.scope} · از ${formatDate(tb.from)} تا ${formatDate(tb.to)}`;
}

function focusTbRow(key) {
  const rows = [...document.querySelectorAll("#repTbody tr[data-key]")];
  const tr = (key && rows.find((r) => r.dataset.key === key)) || rows[0];
  tr?.focus({ preventScroll: false });
}

function renderTbView(focusKey) {
  const tb = state.tb;
  state.repSeq++;
  if (tb.path.at(-1)?.next === "ledger") {
    renderTbLedger(focusKey);
    return;
  }
  const level = tbCurrentLevel();
  const levels = tbViewLevels(level);
  const items = tbViewRows(level);
  const top = items.filter((it) => it.depth === 0).map((it) => it.row);
  tb.viewIndex = new Map(items.map((it) => [tbRowKey(it.level, it.row.key), it]));

  const tree = levels.length > 1;
  const showOpening = top.some((r) => r.od || r.oc);
  const amountHeads = showOpening
    ? ["اول دوره بدهکار", "اول دوره بستانکار", "گردش بدهکار", "گردش بستانکار", "مانده بدهکار", "مانده بستانکار"]
    : ["گردش بدهکار", "گردش بستانکار", "مانده بدهکار", "مانده بستانکار"];
  const nameHead = tree ? levels.map((l) => tbLevelLabel[l]).join(" / ") : tbLevelLabel[level];
  const columns = ["کد", nameHead, ...amountHeads];
  const amounts = new Set(amountHeads.map((_, i) => i + 2));
  const amountsOf = (r) => (showOpening
    ? [r.openD, r.openC, r.pd, r.pc, r.balD, r.balC]
    : [r.pd, r.pc, r.balD, r.balC]);
  const total = top.reduce((t, r) => amountsOf(r).map((v, i) => t[i] + v), amountHeads.map(() => 0));
  const deepest = items.filter((it) => !it.expanded);
  const against = deepest.filter((it) => isAgainstNature(it.row.nature, it.row.side));

  const atRoot = !tb.path.length;
  const balD = total.at(-2);
  const balC = total.at(-1);
  const summary = (atRoot
    ? (tb.data.is_balanced
      ? `متوازن · مانده بدهکار ${formatNum(balD)} = مانده بستانکار ${formatNum(balC)}`
      : `نامتوازن · مانده بدهکار ${formatNum(balD)} / مانده بستانکار ${formatNum(balC)}`)
    : `${formatNum(top.length)} ردیف · مانده بدهکار ${formatNum(balD)} · مانده بستانکار ${formatNum(balC)}`)
    + (against.length ? ` · ⚠ ${formatNum(against.length)} ردیف خلاف ماهیت` : "");

  const nameCell = (it) => {
    const names = it.depth ? it.row.names.slice(-1) : tbRowNames(it.row, it.level);
    const html = nameChainHtml(names, it.row.tafKind);
    return it.depth ? `<span class="tb-indent" style="padding-inline-start:${it.depth * 1.4}rem">${html}</span>` : html;
  };

  setReportView({
    kind: "tb",
    title: tree
      ? `تراز آزمایشی · تا سطح ${tbLevelLabel[tb.level]}`
      : `تراز آزمایشی · سطح ${tbLevelLabel[level]}`,
    meta: `${tbMeta()} · روی هر ردیف کلیک کنید (یا Enter) تا ریز آن باز شود`,
    summary,
    ok: atRoot ? !!tb.data.is_balanced : undefined,
    columns,
    numHeads: amounts,
    crumbs: tbCrumbs(),
    crumbActions: tbCrumbActions(),
    onRowOpen: tbOpen,
    rows: items.map((it) => ({
      _key: tbRowKey(it.level, it.row.key),
      _title: it.next ? `نمایش ${tbLevelLabel[it.next]}‌های این ردیف` : "نمایش دفتر حساب این ردیف",
      _class: [
        it.next ? "" : "tb-leaf",
        tree ? `tb-depth-${it.depth}` : "",
        it.expanded ? "tb-parent" : "",
        isAgainstNature(it.row.nature, it.row.side) ? "rep-against-nature" : "",
      ].filter(Boolean).join(" "),
      cells: [
        it.row.code ? codeHtml(it.row.code) : "—",
        nameCell(it),
        ...amountsOf(it.row).map(formatNum),
      ],
      numCols: amounts,
    })),
    foot: items.length ? [{ cells: ["جمع", "", ...total.map(formatNum)], numCols: amounts }] : [],
    csvRows: [
      tree ? ["سطح", ...columns] : columns,
      ...items.map((it) => {
        const r = it.row;
        const name = (tree ? r.names.slice(-1) : r.names).join(" › ") + (r.tafKind ? ` (${r.tafKind})` : "");
        const cells = [r.code, `${"    ".repeat(it.depth)}${name}`, ...amountsOf(r)];
        return tree ? [tbLevelLabel[it.level], ...cells] : cells;
      }),
      [...(tree ? [""] : []), "جمع", "", ...total],
    ],
  });
  focusTbRow(focusKey);
}

/* Leaf of the drill-down: the account ledger of one معین (+ تفصیلی) inside the chosen range.
   Each document row opens that entry in the journal editor. */
async function renderTbLedger(focusKey) {
  const tb = state.tb;
  const step = tb.path.at(-1);
  const seq = state.repSeq;
  const key = scopeKey();
  const [accountID, tafziliID] = step.ledgerKey.split(":");
  const base = {
    kind: "tb",
    title: `دفتر حساب ${step.names.join(" › ")}`,
    meta: `${tbMeta()} · برای ویرایش هر سند روی آن کلیک کنید (یا Enter)`,
    crumbs: tbCrumbs(),
    crumbActions: tbCrumbActions(),
  };
  setReportView({ ...base, summary: "", columns: [], rows: [], emptyText: "در حال بارگذاری دفتر حساب…" });
  let led;
  try {
    led = await api(`/organizations/${state.selectedOrgId}/ledger/accounts/${accountID}`
      + `?fiscal_year_id=${tb.fyID}&tafzili_id=${tafziliID}&from_date=${tb.from}&to_date=${tb.to}`);
  } catch (e) {
    if (seq === state.repSeq) setReportView({ ...base, summary: "", columns: [], rows: [], emptyText: e.message });
    return;
  }
  if (seq !== state.repSeq || key !== scopeKey()) return;

  const columns = ["شماره سند", "تاریخ", "شرح", "بدهکار", "بستانکار", "مانده", "تشخیص"];
  const amounts = numCols(3, 4, 5);
  const nature = accountNature(accountById(accountID));
  const rows = [];
  const csv = [columns];
  if (led.opening_debit || led.opening_credit) {
    rows.push({
      _class: "rep-opening",
      cells: ["", formatDate(tb.from), "مانده اول دوره", formatNum(led.opening_debit), formatNum(led.opening_credit),
        formatNum(led.opening_balance), sideLabel(led.opening_side)],
      numCols: amounts,
    });
    csv.push(["", formatDate(tb.from), "مانده اول دوره", led.opening_debit, led.opening_credit,
      led.opening_balance, sideLabel(led.opening_side)]);
  }
  for (const m of led.movements || []) {
    const desc = m.line_description || m.entry_description || "";
    rows.push({
      _key: m.entry_id,
      _title: `باز کردن سند #${m.entry_no} برای ویرایش`,
      _class: ["tb-doc", isAgainstNature(nature, m.running_side) ? "rep-against-nature" : ""].filter(Boolean).join(" "),
      cells: [`#${formatNum(m.entry_no)}`, formatDate(m.entry_date), escapeHtml(desc || "—"),
        formatNum(m.debit), formatNum(m.credit), formatNum(m.running_balance), sideLabel(m.running_side)],
      numCols: amounts,
    });
    csv.push([m.entry_no, formatDate(m.entry_date), desc, m.debit, m.credit, m.running_balance, sideLabel(m.running_side)]);
  }
  const footCells = ["", "", "جمع دوره / مانده پایان", led.period_debit, led.period_credit, led.closing_balance, sideLabel(led.closing_side)];
  csv.push(footCells);
  const against = isAgainstNature(nature, led.closing_side);
  setReportView({
    ...base,
    summary: `${formatNum((led.movements || []).length)} گردش · مانده پایان ${formatNum(led.closing_balance)} ${sideLabel(led.closing_side)}`
      + (against ? " · ⚠ خلاف ماهیت" : ""),
    ok: against ? false : undefined,
    columns,
    numHeads: amounts,
    emptyText: "در این بازه گردشی برای این حساب نیست",
    onRowOpen: openEntryFromReport,
    rows,
    foot: rows.length ? [{
      cells: footCells.map((c, i) => (amounts.has(i) ? formatNum(c) : c)),
      numCols: amounts,
    }] : [],
    csvRows: csv,
  });
  focusTbRow(focusKey);
}

/* Opens a posted entry from the report in the journal editor; saving returns to the same report view. */
async function openEntryFromReport(entryId) {
  let je = state.journalEntries.find((x) => x.id === entryId);
  if (!je) {
    try {
      await loadJournal();
    } catch (e) {
      toast(e.message, "err");
      return;
    }
    je = state.journalEntries.find((x) => x.id === entryId);
  }
  if (!je) {
    toast("سند یافت نشد", "err");
    return;
  }
  if (je.source) {
    openJeView(je, { entryId });
    return;
  }
  if (!canEditJournal(je)) {
    toast(isFyWritable() ? "این سند قابل ویرایش نیست" : "سال مالی باز نیست؛ اسناد این سال قابل ویرایش نیستند", "err");
    return;
  }
  showPanel("journal");
  startEditJournal(entryId);
  state.jeReturnTo = { entryId };
  syncJeEditUI();
}

/* Read-only view of an entry. One issued by an invoice changes only through that invoice;
   back is where saving the invoice (or the entry) returns to. */
let jeView = null;

function openJeView(je, back = null) {
  jeView = { id: je.id, back };
  const src = je.source;
  $("jeViewTitle").textContent = `سند حسابداری #${formatNum(je.entry_no)}`;
  $("jeViewMeta").innerHTML = [
    `تاریخ: ${formatDate(je.entry_date)}`,
    src ? `<span class="badge badge-source">${escapeHtml(sourceLabel(src))}</span>` : "",
    escapeHtml(je.description || ""),
  ].filter(Boolean).join(" · ");
  let debit = 0;
  let credit = 0;
  $("jeViewBody").innerHTML = (je.lines || []).map((l, i) => {
    const a = accountById(l.account_id);
    const t = l.tafzili_id ? tafziliById(l.tafzili_id) : null;
    debit += l.debit || 0;
    credit += l.credit || 0;
    return `<tr>
      <td class="num">${formatNum(i + 1)}</td>
      <td>${a ? `${codeHtml(fullAccountCode(a))} ${escapeHtml(a.name)}` : "—"}</td>
      <td>${t ? `${codeHtml(isNestedLedger(a) ? fullTafziliCode(t, a) : t.code)} ${escapeHtml(t.name)}` : "—"}</td>
      <td>${escapeHtml(l.description || "")}</td>
      <td class="num">${l.debit ? formatNum(l.debit) : "—"}</td>
      <td class="num">${l.credit ? formatNum(l.credit) : "—"}</td>
    </tr>`;
  }).join("");
  $("jeViewFoot").innerHTML = `<tr><td colspan="4">جمع</td><td class="num">${formatNum(debit)}</td><td class="num">${formatNum(credit)}</td></tr>`;
  const lock = $("jeViewLock");
  const srcDoc = src?.kind === "conversion" ? "سند تبدیل" : "فاکتور";
  lock.textContent = src ? `این سند از ${sourceLabel(src)} صادر شده و مستقیم قابل تغییر نیست؛ برای اصلاح وارد ${srcDoc} شوید تا سند هم با آن به‌روز شود.` : "";
  lock.classList.toggle("hidden", !src);
  $("jeViewInvoiceBtn").classList.toggle("hidden", !src);
  $("jeViewInvoiceBtn").textContent = src ? `ورود به ${sourceLabel(src)}` : "";
  $("jeViewEditBtn").classList.toggle("hidden", Boolean(src) || !canEditJournal(je));
  $("jeViewModal").classList.remove("hidden");
  (src ? $("jeViewInvoiceBtn") : $("jeViewModal").querySelector("[data-je-view-close].btn"))?.focus();
}

function closeJeView() {
  $("jeViewModal")?.classList.add("hidden");
  jeView = null;
}

function jeViewOpenInvoice() {
  const view = jeView;
  const je = view && state.journalEntries.find((x) => x.id === view.id);
  closeJeView();
  if (!je?.source) return;
  if (je.source.kind === "conversion") openConversion(je.source.id, view.back);
  else openInvoice(je.source.kind, je.source.id, view.back);
}

function jeViewEdit() {
  const view = jeView;
  closeJeView();
  if (!view) return;
  showPanel("journal");
  startEditJournal(view.id);
  state.jeReturnTo = view.back;
  syncJeEditUI();
}

/* Back to the trial balance after editing; refresh refetches it and reopens the same drill-down. */
async function returnToTbReport(refresh, back) {
  state.jeReturnTo = null;
  showPanel("reports");
  const tb = state.tb;
  if (!tb?.data || state.report?.kind !== "tb") return;
  if (!refresh) {
    focusTbRow(back?.entryId);
    return;
  }
  try {
    const data = await api(`/organizations/${state.selectedOrgId}/reports/trial-balance`
      + `?fiscal_year_id=${tb.fyID}&from_date=${tb.from}&to_date=${tb.to}`);
    if (state.tb !== tb) return;
    tb.data = data;
    renderTbView(back?.entryId);
  } catch (e) {
    toast(e.message, "err");
  }
}

function tbModalFy() {
  if (!requireRepFy()) return null;
  return activeFy();
}

function isoDate(d) {
  return `${d.getUTCFullYear()}-${String(d.getUTCMonth() + 1).padStart(2, "0")}-${String(d.getUTCDate()).padStart(2, "0")}`;
}

function clampIso(iso, min, max) {
  return iso < min ? min : iso > max ? max : iso;
}

function tbApplyPreset(kind) {
  const fy = tbModalFy();
  if (!fy) return;
  const start = String(fy.start_date).slice(0, 10);
  const end = String(fy.end_date).slice(0, 10);
  const now = new Date();
  const today = clampIso(isoDate(new Date(Date.UTC(now.getFullYear(), now.getMonth(), now.getDate()))), start, end);
  let from = start;
  let to = end;
  if (kind === "today") {
    to = today;
  } else if (kind === "month") {
    const [y, m, d] = today.split("-").map(Number);
    const j = Jalali.toJalaali(y, m, d);
    const first = Jalali.toGregorian(j.jy, j.jm, 1);
    const nextFirst = j.jm === 12 ? Jalali.toGregorian(j.jy + 1, 1, 1) : Jalali.toGregorian(j.jy, j.jm + 1, 1);
    from = clampIso(isoDate(new Date(Date.UTC(first.gy, first.gm - 1, first.gd))), start, end);
    to = clampIso(isoDate(new Date(Date.UTC(nextFirst.gy, nextFirst.gm - 1, nextFirst.gd - 1))), start, end);
  }
  Jalali.setInputFromISO($("tbFrom"), from);
  Jalali.setInputFromISO($("tbTo"), to);
  $("tbMsg").classList.add("hidden");
}

function openTbModal() {
  const fy = tbModalFy();
  if (!fy) return;
  const prev = state.tb?.fyID === fy.id ? state.tb : null;
  Jalali.setInputFromISO($("tbFrom"), prev?.from || String(fy.start_date).slice(0, 10));
  Jalali.setInputFromISO($("tbTo"), prev?.to || String(fy.end_date).slice(0, 10));
  const level = state.tb?.level || "kol";
  const mode = state.tb?.mode || "at";
  document.querySelectorAll('input[name="tbLevel"]').forEach((r) => { r.checked = r.value === level; });
  document.querySelectorAll('input[name="tbMode"]').forEach((r) => { r.checked = r.value === mode; });
  syncTbModeHint();
  $("tbMsg").classList.add("hidden");
  $("tbModal").classList.remove("hidden");
  $("tbFrom").focus();
  $("tbFrom").select();
}

function closeTbModal() {
  $("tbModal")?.classList.add("hidden");
}

function syncTbModeHint() {
  const mode = document.querySelector('input[name="tbMode"]:checked')?.value || "at";
  const level = document.querySelector('input[name="tbLevel"]:checked')?.value || "kol";
  const upto = TB_LEVELS.slice(0, TB_LEVELS.indexOf(level) + 1).map((l) => tbLevelLabel[l]).join(" ‹ ");
  $("tbModeHint").textContent = mode === "upto"
    ? `به‌صورت درختی: ${upto}`
    : `فقط ردیف‌های سطح ${tbLevelLabel[level]}، بدون سطح‌های بالاتر`;
}

function tbModalError(msg, input) {
  const el = $("tbMsg");
  el.textContent = msg;
  el.classList.remove("hidden");
  input?.focus();
}

async function submitTbModal() {
  const fy = tbModalFy();
  if (!fy) return;
  const from = Jalali.jalaliInputToISO($("tbFrom").value);
  if (!from) return tbModalError("«از تاریخ» نامعتبر است", $("tbFrom"));
  const to = Jalali.jalaliInputToISO($("tbTo").value);
  if (!to) return tbModalError("«تا تاریخ» نامعتبر است", $("tbTo"));
  if (from > to) return tbModalError("«از تاریخ» نباید بعد از «تا تاریخ» باشد", $("tbFrom"));
  const start = String(fy.start_date).slice(0, 10);
  const end = String(fy.end_date).slice(0, 10);
  if (from < start || to > end) {
    return tbModalError(`بازه باید داخل سال مالی ${fy.name} (${formatDate(start)} تا ${formatDate(end)}) باشد`, $("tbFrom"));
  }
  const level = document.querySelector('input[name="tbLevel"]:checked')?.value || "kol";
  const mode = document.querySelector('input[name="tbMode"]:checked')?.value || "at";
  state.tb = { fyID: fy.id, from, to, level, mode, path: [] };
  closeTbModal();
  await runReport("tb");
}

async function runReport(kind) {
  const fyID = requireRepFy();
  if (!fyID) return;
  const fyName = fyNameById(fyID);
  const scope = `شرکت ${activeOrg()?.name || "—"} · سال مالی ${fyName}`;
  const seq = ++state.repSeq;
  const key = scopeKey();
  const show = (report) => {
    if (seq === state.repSeq && key === scopeKey()) setReportView(report);
  };

  try {
    if (kind === "journal") {
      const book = await api(`/organizations/${state.selectedOrgId}/reports/journal-book?fiscal_year_id=${fyID}`);
      const rows = [];
      const csvBody = [];
      for (const e of book.entries || []) {
        for (const line of e.lines || []) {
          const acc = accountById(line.account_id);
          const accCode = acc ? fullAccountCode(acc) : line.account_code;
          const code = line.tafzili_code ? `${accCode}${CODE_SEP}${line.tafzili_code}` : accCode;
          rows.push({
            cells: [
              `#${formatNum(e.entry_no)}`,
              formatDate(e.entry_date),
              codeHtml(code),
              escapeHtml(line.account_name),
              line.tafzili_name ? escapeHtml(line.tafzili_name) : "—",
              escapeHtml(line.line_description || e.entry_description || "—"),
              formatNum(line.debit),
              formatNum(line.credit),
            ],
            numCols: numCols(6, 7),
          });
          csvBody.push([
            e.entry_no,
            formatDate(e.entry_date),
            code,
            line.account_name,
            line.tafzili_name || "",
            line.line_description || e.entry_description || "",
            line.debit,
            line.credit,
          ]);
        }
      }
      show({
        kind,
        title: "دفتر روزنامه",
        meta: `${scope}`,
        summary: `جمع بدهکار ${formatNum(book.total_debit)} · جمع بستانکار ${formatNum(book.total_credit)}`,
        columns: ["شماره", "تاریخ", "کد کامل", "معین", "تفصیلی", "شرح", "بدهکار", "بستانکار"],
        rows,
        foot: rows.length ? [{
          cells: ["جمع", "", "", "", "", "", formatNum(book.total_debit), formatNum(book.total_credit)],
          numCols: numCols(6, 7),
        }] : [],
        csvRows: [
          ["شماره", "تاریخ", "کد کامل", "معین", "تفصیلی", "شرح", "بدهکار", "بستانکار"],
          ...csvBody,
          ["جمع", "", "", "", "", "", book.total_debit, book.total_credit],
        ],
      });
      toast("دفتر روزنامه آماده شد", "ok");
      return;
    }

    if (kind === "gl") {
      let rowsRaw = [];
      try {
        rowsRaw = await api(`/organizations/${state.selectedOrgId}/ledger/summary?fiscal_year_id=${fyID}`);
      } catch {
        const gl = await api(`/organizations/${state.selectedOrgId}/reports/general-ledger?fiscal_year_id=${fyID}`);
        rowsRaw = gl.accounts || [];
      }
      const glNature = (row) => accountNature(accountById(row.account_id) || { account_type: row.account_type });
      const glAgainst = (row) => isAgainstNature(glNature(row), row.balance_side || row.closing_side);
      const amounts = numCols(4, 5, 6, 7);
      const rows = rowsRaw.map((row) => ({
        _class: glAgainst(row) ? "rep-against-nature" : "",
        cells: [
          escapeHtml(row.code),
          escapeHtml(row.name),
          escapeHtml(reportTypeName(row) || "—"),
          natureLabel[glNature(row)],
          formatNum(row.opening_balance ?? row.opening_debit ?? 0),
          formatNum(row.period_debit || 0),
          formatNum(row.period_credit || 0),
          formatNum(row.balance ?? row.closing_debit ?? 0),
          glAgainst(row)
            ? `<span class="against-nature" title="مانده خلاف ماهیت حساب است">⚠ ${sideLabel(row.balance_side || row.closing_side)}</span>`
            : sideLabel(row.balance_side || row.closing_side),
        ],
        numCols: amounts,
      }));
      const againstCount = rowsRaw.filter(glAgainst).length;
      const glColumns = ["کد", "نام حساب", "نوع حساب", "ماهیت", "افتتاحیه", "بدهکار دوره", "بستانکار دوره", "مانده", "سمت مانده"];
      show({
        kind,
        title: "دفتر کل",
        meta: `${scope} · خلاصه گردش حساب‌های معین`,
        summary: `${formatNum(rows.length)} حساب${againstCount ? ` · ⚠ ${formatNum(againstCount)} حساب با مانده خلاف ماهیت` : ""}`,
        columns: glColumns,
        numHeads: amounts,
        rows,
        foot: [],
        csvRows: [
          [...glColumns, "خلاف ماهیت"],
          ...rowsRaw.map((row) => [
            row.code, row.name, reportTypeName(row), natureLabel[glNature(row)],
            row.opening_balance ?? row.opening_debit ?? 0,
            row.period_debit || 0, row.period_credit || 0,
            row.balance ?? row.closing_debit ?? 0,
            sideLabel(row.balance_side || row.closing_side),
            glAgainst(row) ? "بله" : "",
          ]),
        ],
      });
      toast("دفتر کل آماده شد", "ok");
      return;
    }

    if (kind === "account") {
      const selected = $("repAccount").value || "";
      const tb = await api(`/organizations/${state.selectedOrgId}/reports/trial-balance?fiscal_year_id=${fyID}`);
      const list = accountLedgerRows(tb.lines || [], selected);
      const columns = ["کد کامل", "نام", "بدهکار", "بستانکار", "مانده بدهکار", "مانده بستانکار", ""];
      const amounts = numCols(2, 3, 4, 5);
      const total = list.reduce((t, r) => ({
        debit: t.debit + r.debit,
        credit: t.credit + r.credit,
        balanceDebit: t.balanceDebit + r.balanceDebit,
        balanceCredit: t.balanceCredit + r.balanceCredit,
      }), { debit: 0, credit: 0, balanceDebit: 0, balanceCredit: 0 });
      const pickedName = selected ? $("repAccount").selectedOptions[0]?.textContent || "" : "";
      show({
        kind,
        title: pickedName ? `دفتر حساب ${pickedName}` : "دفتر حساب",
        meta: `${scope} · برای دیدن اسناد هر ردیف روی آن کلیک کنید`,
        summary: `${formatNum(list.length)} ردیف دارای گردش`,
        columns,
        numHeads: amounts,
        rows: list.map((r) => ({
          _key: r.key,
          cells: [
            codeHtml(r.code),
            nameChainHtml(r.names, r.tafKind),
            formatNum(r.debit),
            formatNum(r.credit),
            formatNum(r.balanceDebit),
            formatNum(r.balanceCredit),
            `<button type="button" class="small secondary" data-rep-download="${escapeHtml(r.key)}">اکسل</button>`,
          ],
          numCols: amounts,
        })),
        foot: list.length ? [{
          cells: [
            "جمع", "",
            formatNum(total.debit), formatNum(total.credit),
            formatNum(total.balanceDebit), formatNum(total.balanceCredit), "",
          ],
          numCols: amounts,
        }] : [],
        onRowClick: (key) => accountStatementHtml(key, fyID),
        onRowDownload: downloadAccountPair,
        ledgerData: { list, total, fyID },
        buildPrint: buildAccountLedgerPrint,
        exportExcel: downloadAccountLedgerFiles,
        csvRows: [columns],
      });
      toast("دفتر حساب آماده شد", "ok");
      return;
    }

    if (kind === "tb") {
      const fy = activeFy();
      if (!state.tb || state.tb.fyID !== fyID) {
        state.tb = {
          fyID,
          from: String(fy?.start_date || "").slice(0, 10),
          to: String(fy?.end_date || "").slice(0, 10),
          level: state.tb?.level || "kol",
          mode: state.tb?.mode || "at",
          path: [],
        };
      }
      const tbq = state.tb;
      const range = `&from_date=${tbq.from}&to_date=${tbq.to}`;
      const data = await api(`/organizations/${state.selectedOrgId}/reports/trial-balance?fiscal_year_id=${fyID}${range}`);
      if (seq !== state.repSeq || key !== scopeKey() || state.tb !== tbq) return;
      tbq.data = data;
      tbq.scope = scope;
      tbq.path = [];
      renderTbView();
      toast(data.is_balanced ? "تراز آزمایشی متوازن است" : "تراز آزمایشی نامتوازن است", data.is_balanced ? "ok" : "err");
      return;
    }

    if (kind === "is") {
      const is = await api(`/organizations/${state.selectedOrgId}/reports/income-statement?fiscal_year_id=${fyID}`);
      const rows = [];
      for (const row of is.revenues || []) {
        rows.push({
          _class: "rep-section-revenue",
          cells: ["درآمد", escapeHtml(row.code), escapeHtml(row.name), formatNum(row.amount)],
          numCols: numCols(3),
        });
      }
      rows.push({
        _class: "rep-subtotal",
        cells: ["جمع درآمد", "", "", formatNum(is.total_revenue)],
        numCols: numCols(3),
      });
      for (const row of is.expenses || []) {
        rows.push({
          _class: "rep-section-expense",
          cells: ["هزینه", escapeHtml(row.code), escapeHtml(row.name), formatNum(row.amount)],
          numCols: numCols(3),
        });
      }
      rows.push({
        _class: "rep-subtotal",
        cells: ["جمع هزینه", "", "", formatNum(is.total_expense)],
        numCols: numCols(3),
      });
      show({
        kind,
        title: "سود و زیان",
        meta: `${scope}`,
        summary: `سود (زیان) خالص: ${formatNum(is.net_income)}`,
        ok: true,
        columns: ["گروه", "کد", "شرح", "مبلغ"],
        rows,
        foot: [{
          cells: ["سود / زیان خالص", "", "", formatNum(is.net_income)],
          numCols: numCols(3),
        }],
        csvRows: [
          ["گروه", "کد", "شرح", "مبلغ"],
          ...(is.revenues || []).map((r) => ["درآمد", r.code, r.name, r.amount]),
          ["جمع درآمد", "", "", is.total_revenue],
          ...(is.expenses || []).map((r) => ["هزینه", r.code, r.name, r.amount]),
          ["جمع هزینه", "", "", is.total_expense],
          ["سود / زیان خالص", "", "", is.net_income],
        ],
      });
      toast("سود و زیان آماده شد", "ok");
      return;
    }

    if (kind === "bs") {
      const bs = await api(`/organizations/${state.selectedOrgId}/reports/balance-sheet?fiscal_year_id=${fyID}`);
      const rows = [];
      const pushSection = (label, items, cls) => {
        for (const row of items || []) {
          rows.push({
            _class: cls,
            cells: [label, escapeHtml(row.code), escapeHtml(row.name), formatNum(row.amount)],
            numCols: numCols(3),
          });
        }
      };
      pushSection("دارایی", bs.assets, "rep-section-asset");
      rows.push({
        _class: "rep-subtotal",
        cells: ["جمع دارایی", "", "", formatNum(bs.total_assets)],
        numCols: numCols(3),
      });
      pushSection("بدهی", bs.liabilities, "rep-section-liability");
      rows.push({
        _class: "rep-subtotal",
        cells: ["جمع بدهی", "", "", formatNum(bs.total_liabilities)],
        numCols: numCols(3),
      });
      pushSection("سرمایه", bs.equity, "rep-section-equity");
      rows.push({
        _class: "rep-subtotal",
        cells: ["جمع سرمایه", "", "", formatNum(bs.total_equity)],
        numCols: numCols(3),
      });
      rows.push({
        cells: ["سود / زیان دوره", "", "", formatNum(bs.net_income)],
        numCols: numCols(3),
      });
      /* Organization-defined groups sit outside the standard equation; their net balance closes it. */
      const others = bs.other_groups || [];
      const otherNet = bs.other_net_debit || 0;
      const sideText = (net) => (net > 0 ? `بدهکار ${formatNum(net)}` : net < 0 ? `بستانکار ${formatNum(-net)}` : "۰");
      for (const g of others) {
        pushSection(escapeHtml(g.name), g.lines, "rep-section-other");
        rows.push({
          _class: "rep-subtotal",
          cells: [`جمع ${escapeHtml(g.name)} (ماهیت ${natureLabel[g.nature] || "—"})`, "", "", formatNum(g.total)],
          numCols: numCols(3),
        });
      }
      if (others.length) {
        rows.push({
          _class: "rep-subtotal",
          cells: ["خالص سایر گروه‌ها", "", "", sideText(otherNet)],
          numCols: numCols(3),
        });
      }
      const otherPart = others.length ? ` + سایر گروه‌ها (${sideText(otherNet)})` : "";
      show({
        kind,
        title: "ترازنامه",
        meta: `${scope}`,
        summary: bs.is_balanced
          ? `متوازن · دارایی ${formatNum(bs.total_assets)}${otherPart} = بدهی+سرمایه+سود ${formatNum(bs.total_liabilities_and_equity)}`
          : `نامتوازن · دارایی ${formatNum(bs.total_assets)}${otherPart} / طرف مقابل ${formatNum(bs.total_liabilities_and_equity)}`,
        ok: !!bs.is_balanced,
        columns: ["گروه", "کد", "شرح", "مبلغ"],
        rows,
        foot: [{
          cells: ["جمع بدهی و سرمایه (با سود)", "", "", formatNum(bs.total_liabilities_and_equity)],
          numCols: numCols(3),
        }],
        csvRows: [
          ["گروه", "کد", "شرح", "مبلغ"],
          ...(bs.assets || []).map((r) => ["دارایی", r.code, r.name, r.amount]),
          ["جمع دارایی", "", "", bs.total_assets],
          ...(bs.liabilities || []).map((r) => ["بدهی", r.code, r.name, r.amount]),
          ["جمع بدهی", "", "", bs.total_liabilities],
          ...(bs.equity || []).map((r) => ["سرمایه", r.code, r.name, r.amount]),
          ["جمع سرمایه", "", "", bs.total_equity],
          ["سود / زیان دوره", "", "", bs.net_income],
          ...others.flatMap((g) => [
            ...(g.lines || []).map((r) => [g.name, r.code, r.name, r.amount]),
            [`جمع ${g.name} (ماهیت ${natureLabel[g.nature] || "—"})`, "", "", g.total],
          ]),
          ...(others.length ? [["خالص سایر گروه‌ها (بدهکار مثبت)", "", "", otherNet]] : []),
          ["جمع بدهی و سرمایه (با سود)", "", "", bs.total_liabilities_and_equity],
        ],
      });
      toast(bs.is_balanced ? "ترازنامه متوازن است" : "ترازنامه نامتوازن است", bs.is_balanced ? "ok" : "err");
    }
  } catch (e) {
    toast(e.message, "err");
  }
}

async function printCurrentReport() {
  const rep = state.report;
  if (!rep) {
    toast("ابتدا گزارش را بارگذاری کنید", "err");
    return;
  }
  if (rep.buildPrint) {
    const w = blankPrintWindow();
    if (!w) return;
    w.document.write(`<p dir="rtl" style="font-family:Tahoma,sans-serif;padding:24px">در حال آماده‌سازی چاپ…</p>`);
    try {
      openPrintWindow(rep.title, await rep.buildPrint(rep), w);
    } catch (e) {
      w.close();
      toast(e.message, "err");
    }
    return;
  }
  const head = rep.columns.map((c) => `<th>${escapeHtml(c)}</th>`).join("");
  const body = (rep.rows || []).map((row) =>
    `<tr>${row.cells.map((c) => `<td>${c}</td>`).join("")}</tr>`
  ).join("");
  const foot = (rep.foot || []).map((row) =>
    `<tr>${row.cells.map((c) => `<td><strong>${c}</strong></td>`).join("")}</tr>`
  ).join("");
  openPrintWindow(rep.title, `
    <h1>${escapeHtml(rep.title)}</h1>
    <p>${escapeHtml(rep.meta || "")}</p>
    <p>${escapeHtml(rep.summary || "")}</p>
    <table>
      <thead><tr>${head}</tr></thead>
      <tbody>${body || `<tr><td colspan="${rep.columns.length}">بدون داده</td></tr>`}</tbody>
      <tfoot>${foot}</tfoot>
    </table>`);
}

async function exportCurrentReportExcel() {
  const rep = state.report;
  if (!rep || !(rep.csvRows || []).length) {
    toast("ابتدا گزارش را بارگذاری کنید", "err");
    return;
  }
  if (rep.exportExcel) {
    rep.exportExcel(rep);
    return;
  }
  downloadCSV(`${rep.kind || "report"}-${Date.now()}.csv`, rep.csvRows);
  toast("فایل اکسل گزارش آماده شد", "ok");
}

document.querySelectorAll("[data-rep]").forEach((btn) => {
  btn.addEventListener("click", () => (btn.dataset.rep === "tb" ? openTbModal() : runReport(btn.dataset.rep)));
});
$("tbForm")?.addEventListener("submit", (e) => {
  e.preventDefault();
  submitTbModal();
});
$("tbFrom")?.addEventListener("keydown", (e) => {
  if (e.key === "Enter") {
    e.preventDefault();
    $("tbTo").focus();
    $("tbTo").select();
  }
});
document.querySelectorAll("[data-tb-preset]").forEach((btn) => {
  btn.addEventListener("click", () => tbApplyPreset(btn.dataset.tbPreset));
});
document.querySelectorAll("[data-tb-close]").forEach((el) => {
  el.addEventListener("click", () => closeTbModal());
});
document.querySelectorAll('input[name="tbMode"]').forEach((r) => {
  r.addEventListener("change", syncTbModeHint);
});
document.querySelectorAll('input[name="tbLevel"]').forEach((r) => {
  r.addEventListener("change", syncTbModeHint);
});
document.querySelectorAll("[data-je-view-close]").forEach((el) => {
  el.addEventListener("click", () => closeJeView());
});
$("jeViewInvoiceBtn")?.addEventListener("click", () => jeViewOpenInvoice());
$("jeViewEditBtn")?.addEventListener("click", () => jeViewEdit());
$("jeBackToReport")?.addEventListener("click", () => {
  const back = state.jeReturnTo;
  resetJeForm();
  returnToTbReport(false, back);
});
$("repAccount")?.addEventListener("change", () => {
  if (state.report?.kind === "account") runReport("account");
});
$("repPrintBtn")?.addEventListener("click", () => printCurrentReport());
$("repExcelBtn")?.addEventListener("click", () => exportCurrentReportExcel());
/* ——— UI chrome ——— */
document.querySelectorAll(".nav-item").forEach((btn) => {
  btn.addEventListener("click", () => showPanel(btn.dataset.panel));
});
document.querySelectorAll("[data-goto]").forEach((btn) => {
  btn.addEventListener("click", () => showPanel(btn.dataset.goto));
});
document.querySelectorAll(".auth-tab").forEach((tab) => {
  tab.addEventListener("click", () => setAuthMode(tab.dataset.authTab));
});
$("menuBtn")?.addEventListener("click", openSidebar);
$("sidebarClose")?.addEventListener("click", closeSidebar);
$("sidebarBackdrop")?.addEventListener("click", closeSidebar);
$("authForm")?.addEventListener("submit", (e) => {
  e.preventDefault();
  if (state.authMode === "register") $("registerBtn").click();
  else $("loginBtn").click();
});

(async function boot() {
  localStorage.removeItem("avent_fy");
  setAuthMode("login");
  if (window.Jalali) {
    Jalali.bindAll();
    const today = new Date();
    const iso = `${today.getFullYear()}-${String(today.getMonth() + 1).padStart(2, "0")}-${String(today.getDate()).padStart(2, "0")}`;
    Jalali.setInputFromISO($("jeDate"), iso);
  }
  initSales();
  addJeLine();
  addJeLine();
  if (!state.token) {
    setLoggedIn(false);
    return;
  }
  try {
    await refreshMe();
    const hasOrg = await ensureCompany();
    if (!hasOrg) {
      showPanel("companies");
      return;
    }
    await loadFiscalYears();
    await loadAccounts();
    await loadJournal();
    salesScopeChanged();
  } catch {
    localStorage.removeItem("avent_token");
    state.token = "";
    setLoggedIn(false);
  }
})();
