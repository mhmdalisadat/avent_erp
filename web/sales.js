/* Sales & invoices (فاکتور فروش / خرید), their settings, the product catalog and the warehouse
   (موجودی و کاردکس). Loaded before app.js and only defines functions; app.js calls initSales()
   while booting, so everything here may use app.js globals (state, api, $, …) at call time. */

const invKindLabel = { sale: "فاکتور فروش", purchase: "فاکتور خرید", conversion: "سند تبدیل کالا" };
const invPartyLabel = { sale: "مشتری", purchase: "تأمین‌کننده" };
const salesSoonTitle = { quick: "فروش سریع", proforma: "پیش فاکتور" };
const costMethodLabel = {
  average: "میانگین موزون متحرک",
  fifo: "اولین صادره از اولین وارده (FIFO)",
  lifo: "اولین صادره از آخرین وارده (LIFO)",
};

const sales = {
  tab: "sale",
  settings: null,
  settingsOrg: "",
  products: [],
  productsOrg: "",
  units: [],
  lists: { sale: [], purchase: [] },
  formKind: "",
  editId: "",
  editNo: null,
  /* Report view to return to after saving an invoice opened from a report. */
  returnTo: null,
  taxTouched: false,
  saving: false,
  search: "",
  stockAll: {},
  stock: { tab: "stock", rows: [], kardex: null, productId: "", search: "", hideEmpty: false, seq: 0, range: { from: "", to: "" } },
  prod: { editId: "", search: "", saving: false },
  conv: { list: [], editId: "", editNo: null, returnTo: null, saving: false, search: "" },
};

function invKind() {
  return sales.tab === "purchase" ? "purchase" : "sale";
}

function isDocTab(tab = sales.tab) {
  return tab === "sale" || tab === "purchase";
}

function todayIso() {
  const now = new Date();
  return isoDate(new Date(Date.UTC(now.getFullYear(), now.getMonth(), now.getDate())));
}

/* ——— Numbers ——— */

/* Decimal input in Persian or Latin digits ("۲٫۵", "12.5%"); 0 when empty, NaN when invalid. */
function parseDecimal(raw) {
  const s = latinDigits(raw).replace(/[\u066B/]/g, ".").replace(/[,\u066C\s%٪]/g, "");
  if (!s) return 0;
  const n = Number(s);
  return Number.isFinite(n) && n >= 0 ? n : NaN;
}

/* round(a*b/c) for non-negative integers, half up — the server's rounding. */
function mulDivRound(a, b, c) {
  return Number((BigInt(a) * BigInt(b) + BigInt(c) / 2n) / BigInt(c));
}

function invLineAmount(qty, price) {
  const qm = Math.round(qty * 1000);
  if (!qm || !price) return 0;
  return mulDivRound(qm, price, 1000);
}

/* A percent (value in percent) or an amount (value in rials) off base. */
function discountOf(base, kind, value) {
  if (Number.isNaN(value)) return { amount: 0, error: "تخفیف نامعتبر است" };
  if (!value) return { amount: 0, error: "" };
  if (kind === "percent") {
    if (value > 100) return { amount: 0, error: "درصد تخفیف بیشتر از ۱۰۰ است" };
    return { amount: mulDivRound(base, Math.round(value * 100), 10000), error: "" };
  }
  if (value > base) return { amount: 0, error: "تخفیف بیشتر از مبلغ است" };
  return { amount: value, error: "" };
}

function qtyText(n, unit) {
  return `${formatNum(n || 0)}${unit ? ` ${unit}` : ""}`;
}

function round3(n) {
  return Math.round((n || 0) * 1000) / 1000;
}

/* ——— Units ——— */

/* Two units per product (e.g. counted and weighed) when the settings say so. */
function dualUnits() {
  return sales.settings?.units_count === 2;
}

function unitById(id) {
  return sales.units.find((u) => u.id === id) || null;
}

function hasUnit2(p) {
  return Boolean(p && p.unit2_id);
}

/* Second-unit columns show in two-unit mode, or while some product still has a second unit. */
function showUnit2() {
  return dualUnits() || sales.products.some(hasUnit2);
}

function syncUnit2Columns() {
  const on = showUnit2();
  document.querySelectorAll(".inv-block, .conv-block").forEach((el) => el.classList.toggle("dual", on));
}

/* "3 عدد" or, with a second unit, "3 عدد (15 گرم)". */
function qty2Text(qty, unit, qty2, unit2) {
  const main = qtyText(qty, unit);
  return unit2 ? `${main} (${qtyText(qty2, unit2)})` : main;
}

function stockOf(id) {
  return sales.stockAll[id] || { qty: 0, qty2: 0 };
}

function stockText(p) {
  if (!p) return "";
  const s = stockOf(p.id);
  return qty2Text(s.qty, p.unit, s.qty2, hasUnit2(p) ? p.unit2 : "");
}

/* Default second-unit amount for qty of p, or null when it must be entered. */
function defaultQty2(p, qty) {
  if (!hasUnit2(p) || !p.unit2_ratio || !(qty > 0)) return null;
  return round3(qty * p.unit2_ratio);
}

/* ——— Code sources from the settings ——— */

function sourceOptions(ledgerId, prefix) {
  const ledger = ledgerId ? accountById(ledgerId) : null;
  if (!ledger) return [];
  const p = String(prefix || "").trim();
  return activeTafzili().filter((t) => tafziliAllowedOn(t, ledger) && String(t.code).startsWith(p)).sort(byCode);
}

function partyLedger(kind = invKind()) {
  const s = sales.settings || {};
  return accountById(kind === "purchase" ? s.supplier_account_id : s.customer_account_id) || null;
}

function partyOptions(kind = invKind()) {
  const s = sales.settings || {};
  return kind === "purchase"
    ? sourceOptions(s.supplier_account_id, s.supplier_code_prefix)
    : sourceOptions(s.customer_account_id, s.customer_code_prefix);
}

/* Nested تفصیلی are unique only under their معین, so they show the full code; floating codes are global. */
function tafCode(t, ledger) {
  if (!t) return "";
  return isNestedLedger(ledger) ? fullTafziliCode(t, ledger) : String(t.code);
}

function taxAccount(kind) {
  const s = sales.settings || {};
  const a = accountById(kind === "purchase" ? s.purchase_tax_account_id : s.sales_tax_account_id);
  return a && a.is_active && a.is_postable ? a : null;
}

function missingSettings(kind) {
  const s = sales.settings || {};
  const miss = [];
  const need = (id, name) => {
    const a = id ? accountById(id) : null;
    if (!a || !a.is_active || !a.is_postable) miss.push(name);
  };
  if (kind === "sale") {
    need(s.customer_account_id, "معین مشتریان");
    need(s.sales_account_id, "معین فروش");
    if (s.cogs_enabled) need(s.cogs_account_id, "معین بهای تمام‌شده");
  } else {
    need(s.supplier_account_id, "معین تأمین‌کنندگان");
  }
  return miss;
}

/* ——— Products ——— */

function productById(id) {
  return sales.products.find((p) => p.id === id) || null;
}

function productOptions() {
  return sales.products.filter((p) => p.is_active).sort(byCode);
}

function productLedgerOf(p) {
  if (!p) return null;
  return accountById(p.account_id || sales.settings?.product_account_id) || null;
}

function filterProducts(q, list = productOptions()) {
  const nq = normalizeSearch(q);
  if (!nq) return list.slice(0, 12);
  return rankMatches(list, nq, (p) => [normalizeSearch(p.code)], (p) => `${p.name} ${p.group || ""} ${p.unit}`);
}

function productItemHtml(p) {
  return `<strong>${codeHtml(p.code)}</strong> <span>${escapeHtml(p.name)}</span><em>موجودی ${escapeHtml(stockText(p))}</em>`;
}

function findProduct(q, list = productOptions()) {
  const nq = normalizeSearch(q);
  if (!nq) return null;
  const exact = list.find((p) => normalizeSearch(p.code) === nq);
  if (exact) return exact;
  const starts = list.filter((p) => normalizeSearch(p.code).startsWith(nq) || normalizeSearch(p.name).startsWith(nq));
  if (starts.length === 1) return starts[0];
  const contains = list.filter((p) => normalizeSearch(`${p.code} ${p.name}`).includes(nq));
  return contains.length === 1 ? contains[0] : null;
}

/* ——— Loading ——— */

async function loadSalesSettings(force = false) {
  const orgId = state.selectedOrgId;
  if (!orgId) {
    sales.settings = null;
    sales.settingsOrg = "";
    return;
  }
  if (!force && sales.settingsOrg === orgId && sales.settings) return;
  const s = await api(`/organizations/${orgId}/invoice-settings`);
  if (orgId !== state.selectedOrgId) return;
  sales.settings = s || {};
  sales.settingsOrg = orgId;
  applyDefaultTax();
}

async function loadProducts(force = false) {
  const orgId = state.selectedOrgId;
  if (!orgId) {
    sales.products = [];
    sales.units = [];
    sales.productsOrg = "";
    return;
  }
  if (!force && sales.productsOrg === orgId) return;
  const [rows, units] = await Promise.all([
    api(`/organizations/${orgId}/products`),
    api(`/organizations/${orgId}/units`),
  ]);
  if (orgId !== state.selectedOrgId) return;
  sales.products = rows || [];
  sales.units = units || [];
  sales.productsOrg = orgId;
  fillUnitSelects();
  fillGroupList();
}

async function loadUnits() {
  const orgId = state.selectedOrgId;
  if (!orgId) return;
  const units = await api(`/organizations/${orgId}/units`);
  if (orgId !== state.selectedOrgId) return;
  sales.units = units || [];
  fillUnitSelects();
}

async function loadInvoices(kind = invKind()) {
  if (!state.selectedOrgId || !state.selectedFyId) {
    sales.lists[kind] = [];
    if (kind === invKind()) renderInvTable();
    return;
  }
  const key = scopeKey();
  const rows = await api(`/organizations/${state.selectedOrgId}/invoices?fiscal_year_id=${state.selectedFyId}&kind=${kind}`);
  if (key !== scopeKey()) return;
  sales.lists[kind] = rows || [];
  if (kind === invKind()) renderInvTable();
}

/* All-time balance per product, shown next to products on invoices and in the product list. */
async function loadSalesStock() {
  const orgId = state.selectedOrgId;
  if (!orgId) {
    sales.stockAll = {};
    return;
  }
  const rows = await api(`/organizations/${orgId}/inventory/stock`);
  if (orgId !== state.selectedOrgId) return;
  sales.stockAll = Object.fromEntries((rows || []).map((r) => [r.product_id, { qty: r.balance_qty, qty2: r.balance_qty2 }]));
}

async function refreshSalesPanel() {
  renderSalesScope();
  try {
    await Promise.all([loadSalesSettings(), loadProducts()]);
    syncSalesTab();
    await Promise.all([isDocTab() ? loadInvoices() : null, loadSalesStock()]);
    refreshInvLineCaptions();
  } catch (e) {
    toast(e.message, "err");
  }
}

/* Called by app.js after the active company or fiscal year changes. */
function salesScopeChanged() {
  if (sales.settingsOrg !== state.selectedOrgId) {
    sales.settings = null;
    sales.settingsOrg = "";
  }
  if (sales.productsOrg !== state.selectedOrgId) {
    sales.products = [];
    sales.units = [];
    sales.productsOrg = "";
  }
  sales.lists = { sale: [], purchase: [] };
  sales.conv.list = [];
  sales.stockAll = {};
  sales.stock.rows = [];
  sales.stock.kardex = null;
  sales.stock.productId = "";
  resetInvForm();
  resetProdForm();
  resetConvForm();
  stockApplyPreset("year", false);
  if (state.panel === "sales") refreshSalesPanel();
  if (state.panel === "inventory") refreshStockPanel();
}

function renderSalesScope() {
  const summary = scopeSummaryHtml();
  const fy = activeFy();
  const bar = $("invScopeBar");
  if (bar) {
    let note = "";
    if (!state.selectedOrgId) note = "ابتدا شرکت را انتخاب کنید";
    else if (!fy) note = "برای این شرکت سال مالی تعریف نشده است";
    else if (!isFyWritable()) note = "سال مالی باز نیست — فاکتورهای این سال فقط قابل مشاهده‌اند";
    bar.innerHTML = `${summary}${note ? `<span class="scope-note">${note}</span>` : ""}`;
    bar.classList.toggle("readonly", !isFyWritable());
  }
  const sb = $("stockScopeBar");
  if (sb) sb.innerHTML = `${summary}<span class="scope-note">موجودی انبار بین سال‌های مالی پیوسته است</span>`;
}

/* ——— Tabs ——— */

function setSalesTab(tab) {
  sales.tab = tab;
  document.querySelectorAll("[data-sales-tab]").forEach((b) => b.classList.toggle("active", b.dataset.salesTab === tab));
  syncSalesTab();
  if (isDocTab(tab)) loadInvoices().catch((e) => toast(e.message, "err"));
}

function syncSalesTab() {
  const tab = sales.tab;
  document.querySelectorAll("[data-sales-tab]").forEach((b) => b.classList.toggle("active", b.dataset.salesTab === tab));
  $("invDocView").classList.toggle("hidden", !isDocTab(tab));
  $("invSettingsView").classList.toggle("hidden", tab !== "settings");
  $("invSoonView").classList.toggle("hidden", !salesSoonTitle[tab]);
  if (salesSoonTitle[tab]) $("invSoonTitle").textContent = salesSoonTitle[tab];
  if (tab === "settings") {
    fillSettingsForm();
    loadShopKeys().catch((e) => toast(e.message, "err"));
  }
  if (isDocTab(tab)) {
    if (sales.formKind !== invKind()) resetInvForm();
    syncInvFormChrome();
    renderInvTable();
  }
}

function gotoProducts() {
  showPanel("inventory");
  setStockTab("products");
}

/* ——— Invoice form ——— */

function syncInvFormChrome() {
  const kind = invKind();
  const editing = Boolean(sales.editId);
  $("invPartyLabel").textContent = invPartyLabel[kind];
  $("invPartyCol").textContent = invPartyLabel[kind];
  $("invParty").placeholder = `کد یا نام ${invPartyLabel[kind]}…`;
  $("invSaveBtn").textContent = editing ? "ذخیره تغییرات (Ctrl+Enter)" : `ثبت ${invKindLabel[kind]} (Ctrl+Enter)`;
  $("invEditBar").classList.toggle("hidden", !editing);
  $("invEditLabel").textContent = editing ? `${invKindLabel[kind]} #${formatNum(sales.editNo)}` : "";
  $("invBackToReport").classList.toggle("hidden", !(editing && sales.returnTo));
  $("invForm").classList.toggle("is-editing", editing);
  $("invForm").classList.toggle("is-readonly", !isFyWritable());
  syncUnit2Columns();

  const note = $("invSetupNote");
  const miss = sales.settings ? missingSettings(kind) : [];
  const noProducts = sales.productsOrg && !productOptions().length;
  let html = "";
  if (miss.length) {
    html = `برای ثبت ${invKindLabel[kind]} ابتدا در زبانه «تنظیمات» این موارد را مشخص کنید: <strong>${miss.map(escapeHtml).join("، ")}</strong> <button type="button" class="link-btn" data-goto-settings>رفتن به تنظیمات</button>`;
  } else if (noProducts) {
    html = `هنوز کالای فعالی تعریف نشده است. <button type="button" class="link-btn" data-goto-products>تعریف کالا در انبار</button>`;
  }
  note.classList.toggle("hidden", !html);
  note.innerHTML = html;
  note.querySelector("[data-goto-settings]")?.addEventListener("click", () => setSalesTab("settings"));
  note.querySelector("[data-goto-products]")?.addEventListener("click", () => gotoProducts());
}

function defaultDocDate() {
  const fy = activeFy();
  const today = todayIso();
  return fy ? clampIso(today, String(fy.start_date).slice(0, 10), String(fy.end_date).slice(0, 10)) : today;
}

function setDiscKind(btn, kind) {
  btn.dataset.kind = kind === "amount" ? "amount" : "percent";
  btn.textContent = btn.dataset.kind === "percent" ? "٪" : "ریال";
}

function toggleDiscKind(btn, input) {
  const next = btn.dataset.kind === "percent" ? "amount" : "percent";
  setDiscKind(btn, next);
  if (next === "amount" && input.value.trim()) input.value = formatAmountInput(parseAmount(input.value));
}

function discInputValue(kind, value) {
  if (!value) return "";
  return kind === "percent" ? formatNum(value) : formatAmountInput(value);
}

/* New invoices start with the settings' tax rate until the user changes it. */
function applyDefaultTax() {
  if (sales.editId || sales.taxTouched || !$("invTaxRate")) return;
  const rate = sales.settings?.tax_rate || 0;
  $("invTaxRate").value = rate ? formatNum(rate) : "";
  updateInvTotals();
}

function resetInvForm() {
  sales.editId = "";
  sales.editNo = null;
  sales.returnTo = null;
  sales.taxTouched = false;
  sales.formKind = invKind();
  if (!$("invForm")) return;
  $("invDesc").value = "";
  setInvParty(null);
  $("invLines").innerHTML = "";
  addInvLine();
  setDiscKind($("invDiscKind"), "percent");
  $("invDiscValue").value = "";
  const rate = sales.settings?.tax_rate || 0;
  $("invTaxRate").value = rate ? formatNum(rate) : "";
  const date = Jalali.jalaliInputToISO($("invDate").value);
  const fy = activeFy();
  if (!date || (fy && (date < String(fy.start_date).slice(0, 10) || date > String(fy.end_date).slice(0, 10)))) {
    Jalali.setInputFromISO($("invDate"), defaultDocDate());
  }
  const msg = $("invValidateMsg");
  msg.textContent = "";
  msg.className = "je-validate";
  updateInvTotals();
  syncInvFormChrome();
  renderInvTable();
}

function setInvParty(t) {
  const input = $("invParty");
  if (!input) return;
  setLinePick(input, t ? tafCode(t, partyLedger()) : "", t?.name || "");
  input.dataset.tafziliId = t ? t.id : "";
}

function productCaption(p) {
  if (!p) return "";
  return `${p.name} · موجودی: ${stockText(p)}`;
}

/* Picks p on a line row (invoice or conversion) and adapts its quantity inputs to p's units. */
function setLineProduct(input, p) {
  setLinePick(input, p ? p.code : "", p?.name || "");
  if (p) setLineCaption(input, productCaption(p));
  input.dataset.productId = p ? p.id : "";
  const row = input.closest(".inv-line, .conv-line");
  const qty = row?.querySelector(".inv-qty");
  if (qty) {
    qty.placeholder = p ? p.unit : "۰";
    qty.title = p ? `تعداد به ${p.unit}` : "";
  }
  const q2 = row?.querySelector(".inv-qty2");
  if (q2) {
    const two = hasUnit2(p);
    q2.disabled = !two;
    q2.placeholder = two ? p.unit2 : "—";
    q2.title = two
      ? (p.unit2_ratio ? `مقدار به ${p.unit2} (پیش‌فرض: هر ${p.unit} = ${formatNum(p.unit2_ratio)} ${p.unit2})` : `مقدار به ${p.unit2} (الزامی)`)
      : "این کالا واحد دوم ندارد";
    if (!two) {
      q2.value = "";
      q2.dataset.auto = "1";
    }
    syncAutoQty2(row);
  }
}

/* While the user has not typed a second-unit amount, it follows quantity × the product ratio. */
function syncAutoQty2(row) {
  const q2 = row.querySelector(".inv-qty2");
  if (!q2 || q2.dataset.auto === "0") return;
  const p = productById(row.querySelector(".inv-product-input")?.dataset.productId);
  const v = defaultQty2(p, parseDecimal(row.querySelector(".inv-qty").value));
  q2.value = v == null ? "" : formatNum(v);
}

function bindQty2(row, onChange) {
  const q2 = row.querySelector(".inv-qty2");
  q2.dataset.auto = "1";
  q2.addEventListener("input", () => {
    q2.dataset.auto = q2.value.trim() ? "0" : "1";
    if (q2.dataset.auto === "1") syncAutoQty2(row);
    onChange();
  });
  q2.addEventListener("blur", () => {
    const v = parseDecimal(q2.value);
    if (v > 0) q2.value = formatNum(v);
  });
}

/* Error text for a row's second-unit amount, or "". */
function qty2Error(p, qty2) {
  if (!hasUnit2(p)) return "";
  if (Number.isNaN(qty2)) return `مقدار ${p.unit2} نامعتبر است`;
  if (!qty2 && !p.unit2_ratio) return `مقدار ${p.unit2} را وارد کنید`;
  return "";
}

function setInvProduct(input, p) {
  setLineProduct(input, p);
}

function refreshInvLineCaptions() {
  document.querySelectorAll(".inv-product-input").forEach((input) => {
    const p = productById(input.dataset.productId);
    if (p) setLineCaption(input, productCaption(p));
  });
}

function invRowValues(row) {
  const qty = parseDecimal(row.querySelector(".inv-qty").value);
  const qty2 = parseDecimal(row.querySelector(".inv-qty2").value);
  const price = parseAmount(row.querySelector(".inv-price").value);
  const discEl = row.querySelector(".inv-disc-input");
  const discKind = row.querySelector(".inv-disc-kind").dataset.kind;
  const discValue = discKind === "percent" ? parseDecimal(discEl.value) : parseAmount(discEl.value);
  const gross = Number.isNaN(qty) ? 0 : invLineAmount(qty, price);
  const disc = discountOf(gross, discKind, discValue);
  return {
    productId: row.querySelector(".inv-product-input").dataset.productId || "",
    productText: row.querySelector(".inv-product-input").value.trim(),
    qty,
    qty2,
    price,
    priceText: row.querySelector(".inv-price").value.trim(),
    gross,
    discKind,
    discValue,
    discText: discEl.value.trim(),
    discount: disc.amount,
    discError: disc.error,
    amount: gross - disc.amount,
    description: row.querySelector(".inv-desc-input").value.trim(),
  };
}

function isBlankInvRow(v) {
  return !v.productText && !v.qty && !v.priceText && !v.discText && !v.description;
}

function lastPrice(productId, kind) {
  let best = null;
  for (const invc of sales.lists[kind] || []) {
    for (const l of invc.lines || []) {
      if (l.product_id !== productId) continue;
      if (!best || invc.invoice_date > best.date || (invc.invoice_date === best.date && invc.invoice_no > best.no)) {
        best = { date: invc.invoice_date, no: invc.invoice_no, price: l.unit_price };
      }
    }
  }
  return best?.price || 0;
}

function onEnter(el, fn) {
  el.addEventListener("keydown", (e) => {
    if (e.key === "Enter" && !e.ctrlKey && !e.metaKey) {
      e.preventDefault();
      fn();
    }
  });
}

function addInvLine(line = null) {
  const wrap = $("invLines");
  if (!wrap) return null;
  const row = document.createElement("div");
  row.className = "inv-line";
  row.innerHTML = `
    <span class="je-line-no" aria-hidden="true"></span>
    <div class="acc-combo">
      <input class="inv-product-input inv-code-input" type="text" autocomplete="off" placeholder="کد یا نام کالا…" />
      <div class="acc-name"></div>
      <div class="acc-suggest hidden"></div>
    </div>
    <input class="inv-qty inv-num" type="text" inputmode="decimal" dir="ltr" placeholder="۰" />
    <input class="inv-qty2 inv-num inv-col2" type="text" inputmode="decimal" dir="ltr" placeholder="—" disabled />
    <input class="inv-price inv-num" type="text" inputmode="numeric" dir="ltr" placeholder="۰" />
    <div class="inv-disc">
      <input class="inv-disc-input inv-num" type="text" inputmode="decimal" dir="ltr" placeholder="۰" />
      <button type="button" class="inv-disc-kind" tabindex="-1" title="تغییر بین درصد و مبلغ">٪</button>
    </div>
    <output class="inv-amount">—</output>
    <input class="inv-desc-input" type="text" autocomplete="off" placeholder="اختیاری" />
    <button type="button" class="je-remove" title="حذف ردیف" aria-label="حذف ردیف" tabindex="-1">×</button>`;
  wrap.appendChild(row);
  const productInput = row.querySelector(".inv-product-input");
  const qtyEl = row.querySelector(".inv-qty");
  const qty2El = row.querySelector(".inv-qty2");
  const priceEl = row.querySelector(".inv-price");
  const discEl = row.querySelector(".inv-disc-input");
  const discBtn = row.querySelector(".inv-disc-kind");
  const descEl = row.querySelector(".inv-desc-input");
  setDiscKind(discBtn, "percent");
  bindQty2(row, () => updateInvRow(row));

  if (line) {
    qtyEl.value = formatNum(line.quantity);
    setInvProduct(productInput, productById(line.product_id));
    if (!productInput.dataset.productId) productInput.value = line.product_id;
    if (line.quantity2 && !qty2El.disabled) {
      qty2El.value = formatNum(line.quantity2);
      qty2El.dataset.auto = "0";
    }
    priceEl.value = formatAmountInput(line.unit_price);
    setDiscKind(discBtn, line.discount_kind);
    discEl.value = discInputValue(line.discount_kind, line.discount_value);
    descEl.value = line.description || "";
  }

  bindLineCombo(productInput, {
    idKey: "productId",
    byId: productById,
    filter: (q) => filterProducts(q),
    find: (q) => findProduct(q),
    itemHtml: productItemHtml,
    emptyMsg: () => (sales.products.length ? "کالایی یافت نشد" : "کالایی تعریف نشده؛ از «انبار › تعریف کالاها» اضافه کنید"),
    set: setInvProduct,
    validate: validateInvForm,
    onPick: (p) => {
      if (!priceEl.value.trim()) {
        const price = lastPrice(p.id, invKind());
        if (price) priceEl.value = formatAmountInput(price);
      }
      updateInvRow(row);
    },
    next: () => focusField(qtyEl),
  });

  qtyEl.addEventListener("input", () => {
    syncAutoQty2(row);
    updateInvRow(row);
  });
  qtyEl.addEventListener("blur", () => {
    const q = parseDecimal(qtyEl.value);
    if (q > 0) qtyEl.value = formatNum(q);
  });
  priceEl.addEventListener("input", () => {
    regroupAmountInput(priceEl);
    updateInvRow(row);
  });
  discEl.addEventListener("input", () => {
    if (discBtn.dataset.kind === "amount") regroupAmountInput(discEl);
    updateInvRow(row);
  });
  discBtn.addEventListener("click", () => {
    toggleDiscKind(discBtn, discEl);
    updateInvRow(row);
  });
  onEnter(qtyEl, () => focusField(qty2El.disabled || !showUnit2() ? priceEl : qty2El));
  onEnter(qty2El, () => focusField(priceEl));
  onEnter(priceEl, () => focusField(discEl));
  onEnter(discEl, () => focusAfterInvLine(row));
  onEnter(descEl, () => focusAfterInvLine(row));
  descEl.addEventListener("input", () => validateInvForm());
  row.querySelector(".je-remove").addEventListener("click", () => {
    if (wrap.children.length <= 1) {
      setInvProduct(productInput, null);
      qtyEl.value = "";
      qty2El.value = "";
      priceEl.value = "";
      discEl.value = "";
      descEl.value = "";
    } else {
      row.remove();
    }
    updateInvTotals();
  });
  updateInvRow(row);
  return row;
}

function focusAfterInvLine(row) {
  const next = row.nextElementSibling;
  if (next) {
    focusField(next.querySelector(".inv-product-input"));
    return;
  }
  focusField(addInvLine()?.querySelector(".inv-product-input"));
}

function updateInvRow(row) {
  const v = invRowValues(row);
  row.querySelector(".inv-amount").textContent = v.amount ? formatNum(v.amount) : "—";
  row.querySelector(".inv-qty").classList.toggle("input-error", Number.isNaN(v.qty));
  row.querySelector(".inv-qty2").classList.toggle("input-error", Number.isNaN(v.qty2));
  row.querySelector(".inv-disc-input").classList.toggle("input-error", Boolean(v.discError));
  row.querySelector(".inv-disc-input").title = v.discount ? `تخفیف: ${formatNum(v.discount)} ریال` : "";
  updateInvTotals();
}

/* Same order as the server: line discounts, then the invoice discount, then tax on the net. */
function invTotals() {
  let qty = 0;
  let lineDisc = 0;
  let after = 0;
  document.querySelectorAll(".inv-line").forEach((row) => {
    const v = invRowValues(row);
    if (v.qty > 0) qty += v.qty;
    lineDisc += v.discount;
    after += v.amount;
  });
  const kind = $("invDiscKind").dataset.kind;
  const raw = $("invDiscValue").value;
  const discValue = kind === "percent" ? parseDecimal(raw) : parseAmount(raw);
  const d = discountOf(after, kind, discValue);
  const net = after - d.amount;
  const rate = parseDecimal($("invTaxRate").value);
  const rateOk = !Number.isNaN(rate) && rate <= 100;
  const tax = rateOk && net > 0 ? mulDivRound(net, Math.round(rate * 100), 10000) : 0;
  return {
    qty, lineDisc, after, discKind: kind, discValue, invDisc: d.amount, discError: d.error,
    net, rate, rateOk, tax, total: net + tax,
  };
}

function updateInvTotals() {
  if (!$("invTotal")) return null;
  const t = invTotals();
  $("invTotalQty").textContent = formatNum(Math.round(t.qty * 1000) / 1000);
  $("invLinesDiscount").textContent = t.lineDisc ? formatNum(t.lineDisc) : "—";
  $("invLinesTotal").textContent = formatNum(t.after);
  $("invSumDiscount").textContent = t.invDisc ? formatNum(t.invDisc) : "—";
  $("invSumNet").textContent = formatNum(t.net);
  $("invSumTax").textContent = t.tax ? formatNum(t.tax) : "—";
  $("invTotal").textContent = formatNum(t.total);
  $("invDiscValue").classList.toggle("input-error", Boolean(t.discError));
  $("invTaxRate").classList.toggle("input-error", !t.rateOk);
  validateInvForm();
  return t;
}

/* Returns an error message for the current form, or "" when it can be submitted. */
function invFormError() {
  const kind = invKind();
  const miss = missingSettings(kind);
  if (miss.length) return `تنظیمات کامل نیست: ${miss.join("، ")}`;
  if (!Jalali.jalaliInputToISO($("invDate").value)) return "تاریخ فاکتور نامعتبر است";
  const partyId = $("invParty").dataset.tafziliId;
  if (!partyId) return `${invPartyLabel[kind]} را انتخاب کنید`;
  if (!partyOptions(kind).some((t) => t.id === partyId)) return `${invPartyLabel[kind]} انتخاب‌شده در فهرست تنظیمات نیست`;
  const allowed = new Set(productOptions().map((p) => p.id));
  let count = 0;
  const rows = [...document.querySelectorAll(".inv-line")];
  for (let i = 0; i < rows.length; i++) {
    const v = invRowValues(rows[i]);
    if (isBlankInvRow(v)) continue;
    const n = formatNum(i + 1);
    if (!v.productId) return `ردیف ${n}: کالا انتخاب نشده است`;
    if (!allowed.has(v.productId)) return `ردیف ${n}: کالا غیرفعال است یا تعریف نشده`;
    const p = productById(v.productId);
    if (!productLedgerOf(p)) return `ردیف ${n}: معین موجودی کالای «${p.name}» مشخص نیست`;
    if (Number.isNaN(v.qty) || !v.qty) return `ردیف ${n}: تعداد را وارد کنید`;
    const q2err = qty2Error(p, v.qty2);
    if (q2err) return `ردیف ${n}: ${q2err}`;
    if (!v.priceText) return `ردیف ${n}: فی را وارد کنید`;
    if (v.discError) return `ردیف ${n}: ${v.discError}`;
    count++;
  }
  if (!count) return "حداقل یک ردیف کالا لازم است";
  const t = invTotals();
  if (t.discError) return `تخفیف فاکتور: ${t.discError}`;
  if (!t.rateOk) return "نرخ مالیات باید بین ۰ تا ۱۰۰ باشد";
  if (t.net <= 0) return "مبلغ فاکتور پس از تخفیف باید بیشتر از صفر باشد";
  if (t.tax > 0 && !taxAccount(kind)) return `معین مالیات ${kind === "sale" ? "فروش" : "خرید"} در تنظیمات مشخص نشده است`;
  return "";
}

function stockWarning() {
  if (invKind() !== "sale" || sales.editId || sales.settings?.allow_negative_stock) return "";
  const need = {};
  document.querySelectorAll(".inv-line").forEach((row) => {
    const v = invRowValues(row);
    if (v.productId && v.qty > 0) need[v.productId] = (need[v.productId] || 0) + v.qty;
  });
  for (const [id, qty] of Object.entries(need)) {
    const bal = stockOf(id).qty;
    const p = productById(id);
    if (qty > bal + 1e-9) return `موجودی «${p?.name || ""}» ${qtyText(bal, p?.unit)} است و کمتر از تعداد فاکتور است`;
  }
  return "";
}

function validateInvForm() {
  const msg = $("invValidateMsg");
  if (!msg) return false;
  const err = invFormError();
  const rows = [...document.querySelectorAll(".inv-line")].map(invRowValues);
  const touched = $("invParty").value.trim() || rows.some((v) => !isBlankInvRow(v));
  if (err) {
    msg.textContent = touched ? err : "";
    msg.className = `je-validate${touched ? " err" : ""}`;
    return false;
  }
  const warn = stockWarning();
  msg.textContent = warn ? `⚠ ${warn}` : "فاکتور آماده ثبت است";
  msg.className = `je-validate ${warn ? "err" : "ok"}`;
  return true;
}

function collectInvLines() {
  const lines = [];
  document.querySelectorAll(".inv-line").forEach((row) => {
    const v = invRowValues(row);
    if (isBlankInvRow(v)) return;
    lines.push({
      product_id: v.productId,
      quantity: v.qty,
      quantity2: v.qty2 || 0,
      unit_price: v.price,
      discount_kind: v.discKind,
      discount_value: v.discValue || 0,
      description: v.description,
    });
  });
  return lines;
}

async function submitInvoice() {
  if (sales.saving) return;
  if (!state.selectedOrgId || !state.selectedFyId) {
    toast("سال مالی فعال را از نوار بالا انتخاب کنید", "err");
    return;
  }
  if (!isFyWritable()) {
    toast("سال مالی فعال باز نیست؛ ثبت فاکتور ممکن نیست", "err");
    return;
  }
  const err = invFormError();
  if (err) {
    validateInvForm();
    toast(err, "err");
    return;
  }
  let date;
  try {
    date = Jalali.readInputISO($("invDate"), "فاکتور");
  } catch (e) {
    toast(e.message, "err");
    return;
  }
  const kind = invKind();
  const t = invTotals();
  const payload = {
    fiscal_year_id: state.selectedFyId,
    kind,
    invoice_date: date,
    party_id: $("invParty").dataset.tafziliId,
    description: $("invDesc").value.trim(),
    discount_kind: t.discKind,
    discount_value: t.discValue || 0,
    tax_rate: t.rate || 0,
    lines: collectInvLines(),
  };
  sales.saving = true;
  $("invSaveBtn").disabled = true;
  try {
    const editing = Boolean(sales.editId);
    const back = sales.returnTo;
    const out = editing
      ? await api(`/invoices/${sales.editId}`, { method: "PUT", body: JSON.stringify(payload) })
      : await api(`/organizations/${state.selectedOrgId}/invoices`, { method: "POST", body: JSON.stringify(payload) });
    const entry = out.journal_entry_no ? ` — سند حسابداری #${formatNum(out.journal_entry_no)}` : "";
    toast(`${invKindLabel[kind]} #${formatNum(out.invoice_no)} ${editing ? "به‌روزرسانی شد" : "ثبت شد"}${entry}`, "ok");
    resetInvForm();
    await Promise.all([loadInvoices(kind), loadSalesStock(), loadJournal(), loadTafziliLinks()]);
    if (back) {
      await returnToTbReport(true, back);
      return;
    }
    $("invParty")?.focus();
  } catch (e) {
    toast(e.message, "err");
  } finally {
    sales.saving = false;
    $("invSaveBtn").disabled = false;
  }
}

function canEditInvoice(invc) {
  return invc && invc.fiscal_year_id === state.selectedFyId && isFyWritable();
}

function startEditInvoice(id, back = null) {
  const invc = (sales.lists[invKind()] || []).find((x) => x.id === id);
  if (!invc) {
    toast("فاکتور در سال مالی فعال یافت نشد", "err");
    return;
  }
  if (!canEditInvoice(invc)) {
    toast("سال مالی باز نیست؛ فاکتور قابل ویرایش نیست", "err");
    return;
  }
  sales.editId = invc.id;
  sales.editNo = invc.invoice_no;
  sales.formKind = invc.kind;
  sales.returnTo = back;
  sales.taxTouched = true;
  Jalali.setInputFromISO($("invDate"), invc.invoice_date);
  setInvParty(tafziliById(invc.party_id));
  $("invDesc").value = invc.description || "";
  $("invLines").innerHTML = "";
  for (const l of invc.lines || []) addInvLine(l);
  if (!$("invLines").children.length) addInvLine();
  setDiscKind($("invDiscKind"), invc.discount_kind);
  $("invDiscValue").value = discInputValue(invc.discount_kind, invc.discount_value);
  $("invTaxRate").value = invc.tax_rate ? formatNum(invc.tax_rate) : "";
  updateInvTotals();
  syncInvFormChrome();
  renderInvTable();
  $("invForm").scrollIntoView({ behavior: "smooth", block: "start" });
}

/* Opens an invoice from elsewhere (journal entry view, kardex) in its own tab.
   back is the report view to return to after saving. */
async function openInvoice(kind, id, back = null) {
  sales.tab = kind === "purchase" ? "purchase" : "sale";
  showPanel("sales");
  try {
    await Promise.all([loadSalesSettings(), loadProducts()]);
    await loadInvoices(sales.tab);
  } catch (e) {
    toast(e.message, "err");
    return;
  }
  syncSalesTab();
  startEditInvoice(id, back);
}

/* ——— Invoice list ——— */

function invMatches(invc, q) {
  if (!q) return true;
  const party = tafziliById(invc.party_id);
  const products = (invc.lines || []).map((l) => {
    const p = productById(l.product_id);
    return p ? `${p.code} ${p.name}` : "";
  });
  const hay = normalizeSearch([
    invc.invoice_no,
    formatDate(invc.invoice_date),
    invc.invoice_date,
    party?.code,
    party?.name,
    invc.description,
    invc.total_amount,
    ...products,
  ].join(" "));
  return hay.includes(q);
}

function filteredInvoices() {
  const q = normalizeSearch(sales.search);
  return (sales.lists[invKind()] || []).filter((x) => invMatches(x, q));
}

function itemsSummary(invc) {
  const names = (invc.lines || []).map((l) => productById(l.product_id)?.name || "—");
  const head = names.slice(0, 2).join("، ");
  return names.length > 2 ? `${head} و ${formatNum(names.length - 2)} قلم دیگر` : head;
}

function invDiscountTotal(invc) {
  return (invc.lines_discount || 0) + (invc.discount_amount || 0);
}

function renderInvTable() {
  const tbody = $("invTableBody");
  const empty = $("invEmpty");
  const count = $("invCount");
  if (!tbody) return;
  tbody.innerHTML = "";
  if (!state.selectedOrgId || !state.selectedFyId) {
    empty.textContent = state.selectedOrgId ? "برای این شرکت سال مالی انتخاب نشده است" : "ابتدا شرکت را انتخاب کنید";
    empty.classList.remove("hidden");
    count.textContent = "";
    return;
  }
  const all = sales.lists[invKind()] || [];
  const rows = filteredInvoices();
  count.textContent = all.length ? `${formatNum(rows.length)} از ${formatNum(all.length)}` : "";
  if (!rows.length) {
    empty.textContent = all.length ? "موردی یافت نشد" : `در سال مالی «${activeFy()?.name || ""}» ${invKindLabel[invKind()]}ی ثبت نشده است`;
    empty.classList.remove("hidden");
    return;
  }
  empty.classList.add("hidden");
  const ledger = partyLedger();
  for (const invc of rows) {
    const party = tafziliById(invc.party_id);
    const editable = canEditInvoice(invc);
    const disc = invDiscountTotal(invc);
    const tr = document.createElement("tr");
    tr.className = `status-row-posted${sales.editId === invc.id ? " row-editing" : ""}`;
    tr.innerHTML = `
      <td class="num"><strong>#${formatNum(invc.invoice_no)}</strong></td>
      <td class="num">${formatDate(invc.invoice_date)}</td>
      <td>${party ? `${codeHtml(tafCode(party, ledger))} ${escapeHtml(party.name)}` : "—"}</td>
      <td>${escapeHtml(itemsSummary(invc))}</td>
      <td class="num">${disc ? formatNum(disc) : "—"}</td>
      <td class="num">${invc.tax_amount ? formatNum(invc.tax_amount) : "—"}</td>
      <td class="num"><strong>${formatNum(invc.total_amount)}</strong></td>
      <td class="num">${invc.journal_entry_no ? `#${formatNum(invc.journal_entry_no)}` : "—"}</td>
      <td class="col-actions">
        <div class="actions">
          ${editable ? `<button type="button" class="small" data-inv-edit="${invc.id}">باز کردن</button>` : ""}
          <button type="button" class="small secondary" data-inv-print="${invc.id}">چاپ</button>
          ${editable ? `<button type="button" class="small danger" data-inv-delete="${invc.id}">حذف</button>` : ""}
        </div>
      </td>`;
    tbody.appendChild(tr);
  }
  tbody.querySelectorAll("[data-inv-edit]").forEach((btn) => {
    btn.addEventListener("click", () => startEditInvoice(btn.dataset.invEdit));
  });
  tbody.querySelectorAll("[data-inv-print]").forEach((btn) => {
    btn.addEventListener("click", () => printInvoice(btn.dataset.invPrint));
  });
  tbody.querySelectorAll("[data-inv-delete]").forEach((btn) => {
    btn.addEventListener("click", () => {
      const id = btn.dataset.invDelete;
      const invc = all.find((x) => x.id === id);
      const kind = invKind();
      confirmAction({
        title: `حذف ${invKindLabel[kind]}`,
        message: `${invKindLabel[kind]} #${formatNum(invc?.invoice_no || "")} و سند حسابداری آن حذف شود؟ این کار برگشت‌پذیر نیست.`,
        okText: "حذف فاکتور",
        onConfirm: async () => {
          try {
            await api(`/invoices/${id}`, { method: "DELETE" });
            toast("فاکتور و سند حسابداری آن حذف شد", "ok");
            if (sales.editId === id) resetInvForm();
            await Promise.all([loadInvoices(kind), loadSalesStock(), loadJournal(), loadTafziliLinks()]);
          } catch (e) { toast(e.message, "err"); }
        },
      });
    });
  });
}

function lineDiscountText(l) {
  if (!l.discount_amount) return "—";
  const pct = l.discount_kind === "percent" ? ` (${formatNum(l.discount_value)}٪)` : "";
  return `${formatNum(l.discount_amount)}${pct}`;
}

function printInvoice(id) {
  const kind = invKind();
  const invc = (sales.lists[kind] || []).find((x) => x.id === id);
  if (!invc) return;
  const party = tafziliById(invc.party_id);
  const lines = (invc.lines || []).map((l, i) => {
    const p = productById(l.product_id);
    return `<tr>
      <td>${formatNum(i + 1)}</td>
      <td>${p ? codeHtml(p.code) : "—"}</td>
      <td>${escapeHtml(p?.name || "")}</td>
      <td class="num">${formatNum(l.quantity)}${l.quantity2 && p?.unit2 ? ` <small>(${formatNum(l.quantity2)} ${escapeHtml(p.unit2)})</small>` : ""}</td>
      <td>${escapeHtml(p?.unit || "")}</td>
      <td class="num">${formatNum(l.unit_price)}</td>
      <td class="num">${formatNum(l.gross_amount)}</td>
      <td class="num">${lineDiscountText(l)}</td>
      <td class="num">${formatNum(l.gross_amount - l.discount_amount)}</td>
      <td>${escapeHtml(l.description || "")}</td>
    </tr>`;
  }).join("");
  const linesNet = invc.subtotal_amount - (invc.lines_discount || 0);
  const discPct = invc.discount_kind === "percent" && invc.discount_value ? ` (${formatNum(invc.discount_value)}٪)` : "";
  const sumRow = (label, value) => `<tr><td colspan="8">${label}</td><td class="num">${value}</td><td></td></tr>`;
  openPrintWindow(`${invKindLabel[kind]} #${invc.invoice_no}`, `
    <h1>${invKindLabel[kind]} شماره ${formatNum(invc.invoice_no)}</h1>
    <p>${escapeHtml(scopeLabel())}</p>
    <p>تاریخ: ${formatDate(invc.invoice_date)} · ${invPartyLabel[kind]}: ${party ? `${codeHtml(tafCode(party, partyLedger(kind)))} ${escapeHtml(party.name)}` : "—"}</p>
    ${invc.description ? `<p>شرح: ${escapeHtml(invc.description)}</p>` : ""}
    <table>
      <thead><tr><th>ردیف</th><th>کد کالا</th><th>کالا</th><th>تعداد</th><th>واحد</th><th>فی (ریال)</th><th>مبلغ</th><th>تخفیف</th><th>مبلغ پس از تخفیف</th><th>شرح</th></tr></thead>
      <tbody>${lines}</tbody>
      <tfoot>
        ${sumRow("جمع ردیف‌ها", formatNum(linesNet))}
        ${invc.discount_amount ? sumRow(`تخفیف فاکتور${discPct}`, formatNum(invc.discount_amount)) : ""}
        ${invc.tax_amount ? sumRow(`مالیات بر ارزش افزوده (${formatNum(invc.tax_rate)}٪)`, formatNum(invc.tax_amount)) : ""}
        ${sumRow("مبلغ قابل پرداخت", `<strong>${formatNum(invc.total_amount)}</strong>`)}
      </tfoot>
    </table>
    <p style="margin-top:12px">سند حسابداری: ${invc.journal_entry_no ? `#${formatNum(invc.journal_entry_no)}` : "—"}</p>`);
}

function printInvoiceList() {
  const kind = invKind();
  const list = filteredInvoices();
  const rows = list.map((invc) => {
    const party = tafziliById(invc.party_id);
    const disc = invDiscountTotal(invc);
    return `<tr>
      <td>#${formatNum(invc.invoice_no)}</td>
      <td>${formatDate(invc.invoice_date)}</td>
      <td>${escapeHtml(party?.name || "")}</td>
      <td>${escapeHtml(itemsSummary(invc))}</td>
      <td class="num">${disc ? formatNum(disc) : "—"}</td>
      <td class="num">${invc.tax_amount ? formatNum(invc.tax_amount) : "—"}</td>
      <td class="num">${formatNum(invc.total_amount)}</td>
      <td>${invc.journal_entry_no ? `#${formatNum(invc.journal_entry_no)}` : "—"}</td>
    </tr>`;
  }).join("");
  const sum = (f) => list.reduce((s, x) => s + f(x), 0);
  openPrintWindow(`${invKindLabel[kind]}ها`, `
    <h1>فهرست ${invKindLabel[kind]}ها</h1>
    <p>${escapeHtml(scopeLabel())}</p>
    <table>
      <thead><tr><th>شماره</th><th>تاریخ</th><th>${invPartyLabel[kind]}</th><th>اقلام</th><th>تخفیف</th><th>مالیات</th><th>مبلغ کل</th><th>سند</th></tr></thead>
      <tbody>${rows}</tbody>
      <tfoot><tr><td colspan="4">جمع</td>
        <td class="num">${formatNum(sum(invDiscountTotal))}</td>
        <td class="num">${formatNum(sum((x) => x.tax_amount || 0))}</td>
        <td class="num">${formatNum(sum((x) => x.total_amount))}</td><td></td></tr></tfoot>
    </table>`);
}

function exportInvoicesExcel() {
  const kind = invKind();
  const list = filteredInvoices();
  if (!list.length) {
    toast("فاکتوری برای خروجی نیست", "err");
    return;
  }
  const rows = [
    [scopeLabel()],
    [`${invKindLabel[kind]}ها`],
    [],
    ["شماره", "تاریخ", `کد ${invPartyLabel[kind]}`, invPartyLabel[kind], "کد کالا", "کالا", "تعداد", "واحد", "مقدار واحد دوم", "واحد دوم", "فی", "مبلغ",
      "تخفیف ردیف", "سهم تخفیف فاکتور", "مبلغ خالص", "شرح ردیف", "مالیات فاکتور", "مبلغ کل فاکتور", "سند حسابداری"],
  ];
  for (const invc of list) {
    const party = tafziliById(invc.party_id);
    (invc.lines || []).forEach((l, i) => {
      const p = productById(l.product_id);
      rows.push([
        invc.invoice_no,
        formatDate(invc.invoice_date),
        party ? tafCode(party, partyLedger(kind)) : "",
        party?.name || "",
        p?.code || "",
        p?.name || "",
        l.quantity,
        p?.unit || "",
        l.quantity2 || "",
        l.quantity2 ? p?.unit2 || "" : "",
        l.unit_price,
        l.gross_amount,
        l.discount_amount,
        l.invoice_discount_share,
        l.amount,
        l.description || "",
        i === 0 ? invc.tax_amount : "",
        i === 0 ? invc.total_amount : "",
        invc.journal_entry_no || "",
      ]);
    });
  }
  downloadCSV(`${kind === "sale" ? "sales" : "purchases"}-invoices.csv`, rows);
}

/* ——— Settings ——— */

const settingFields = [
  { key: "product_account_id", sel: "setProductAcc", expect: "asset" },
  { key: "customer_account_id", sel: "setCustomerAcc", expect: "asset" },
  { key: "supplier_account_id", sel: "setSupplierAcc", expect: "liability" },
  { key: "sales_account_id", sel: "setSalesAcc", expect: "revenue" },
  { key: "sales_discount_account_id", sel: "setSalesDiscountAcc", expect: "" },
  { key: "cogs_account_id", sel: "setCogsAcc", expect: "expense" },
  { key: "sales_tax_account_id", sel: "setSalesTaxAcc", expect: "liability" },
  { key: "purchase_tax_account_id", sel: "setPurchaseTaxAcc", expect: "asset" },
];
const prefixFields = [
  { key: "customer_code_prefix", input: "setCustomerPrefix" },
  { key: "supplier_code_prefix", input: "setSupplierPrefix" },
];

function fillLedgerSelect(sel, selectedId, emptyLabel = "— انتخاب نشده —") {
  const groups = state.accounts.filter((a) => a.level === "group").sort(byCode);
  sel.innerHTML = "";
  sel.appendChild(new Option(emptyLabel, ""));
  for (const g of groups) {
    const ledgers = state.accounts
      .filter((a) => a.parent_id === g.id && a.level === "ledger" && a.is_active && a.is_postable)
      .sort(byCode);
    if (!ledgers.length) continue;
    const og = document.createElement("optgroup");
    og.label = `${g.code} — ${g.name}`;
    for (const a of ledgers) {
      og.appendChild(new Option(`${codeText(fullAccountCode(a))} — ${a.name} (${isNestedLedger(a) ? "تفصیلی زیرمجموعه" : "شناور"})`, a.id));
    }
    sel.appendChild(og);
  }
  if (selectedId && ![...sel.options].some((o) => o.value === selectedId)) {
    const a = accountById(selectedId);
    sel.appendChild(new Option(`${a ? a.name : "حساب حذف‌شده"} (غیرفعال)`, selectedId));
  }
  sel.value = selectedId || "";
}

function fillSettingsForm() {
  const s = sales.settings || {};
  for (const f of settingFields) fillLedgerSelect($(f.sel), s[f.key] || "");
  for (const f of prefixFields) $(f.input).value = s[f.key] || "";
  $("setCogsEnabled").checked = Boolean(s.cogs_enabled);
  $("setAllowNegative").checked = Boolean(s.allow_negative_stock);
  $("setTaxRate").value = s.tax_rate ? formatNum(s.tax_rate) : "";
  const method = s.costing_method || "average";
  document.querySelectorAll('input[name="setCostMethod"]').forEach((r) => { r.checked = r.value === method; });
  const units = String(s.units_count === 2 ? 2 : 1);
  document.querySelectorAll('input[name="setUnitsCount"]').forEach((r) => { r.checked = r.value === units; });
  renderUnitList();
  syncSettingsPreview();
}

/* ——— Units (saved immediately, not with the settings button) ——— */

function renderUnitList() {
  const box = $("setUnitList");
  if (!box) return;
  if (!sales.units.length) {
    box.innerHTML = `<span class="muted">واحدی تعریف نشده است</span>`;
    return;
  }
  box.innerHTML = sales.units.map((u) => `
    <span class="unit-chip${u.in_use ? " in-use" : ""}" title="${u.in_use ? "در تعریف کالا استفاده شده و قابل حذف نیست" : ""}">
      <input type="text" value="${escapeHtml(u.name)}" data-unit-id="${u.id}" size="${Math.max(3, u.name.length + 1)}" aria-label="نام واحد" autocomplete="off" />
      ${u.in_use
        ? '<span class="unit-used" aria-hidden="true">●</span>'
        : `<button type="button" class="unit-del" data-unit-del="${u.id}" title="حذف واحد" aria-label="حذف واحد">×</button>`}
    </span>`).join("");
  box.querySelectorAll("[data-unit-id]").forEach((input) => {
    input.addEventListener("keydown", (e) => {
      if (e.key === "Enter") {
        e.preventDefault();
        input.blur();
      } else if (e.key === "Escape") {
        input.value = unitById(input.dataset.unitId)?.name || "";
        input.blur();
      }
    });
    input.addEventListener("input", () => { input.size = Math.max(3, input.value.length + 1); });
    input.addEventListener("change", () => renameUnit(input.dataset.unitId, input.value));
  });
  box.querySelectorAll("[data-unit-del]").forEach((btn) => {
    btn.addEventListener("click", () => deleteUnit(btn.dataset.unitDel));
  });
}

async function addUnit() {
  const input = $("setUnitName");
  const name = input.value.trim();
  if (!state.selectedOrgId) return;
  if (!name) {
    toast("نام واحد را وارد کنید", "err");
    input.focus();
    return;
  }
  try {
    await api(`/organizations/${state.selectedOrgId}/units`, { method: "POST", body: JSON.stringify({ name }) });
    input.value = "";
    await loadUnits();
    renderUnitList();
    toast(`واحد «${name}» تعریف شد`, "ok");
    input.focus();
  } catch (e) {
    toast(e.message, "err");
  }
}

async function renameUnit(id, raw) {
  const u = unitById(id);
  const name = String(raw || "").trim();
  if (!u || name === u.name) return;
  if (!name) {
    renderUnitList();
    return;
  }
  try {
    await api(`/units/${id}`, { method: "PUT", body: JSON.stringify({ name }) });
    await loadProducts(true);
    renderUnitList();
    toast(`نام واحد به «${name}» تغییر کرد`, "ok");
  } catch (e) {
    toast(e.message, "err");
    renderUnitList();
  }
}

function deleteUnit(id) {
  const u = unitById(id);
  if (!u) return;
  confirmAction({
    title: "حذف واحد",
    message: `واحد «${u.name}» حذف شود؟`,
    okText: "حذف واحد",
    onConfirm: async () => {
      try {
        await api(`/units/${id}`, { method: "DELETE" });
        await loadUnits();
        renderUnitList();
        toast("واحد حذف شد", "ok");
      } catch (e) { toast(e.message, "err"); }
    },
  });
}

function settingsFormValues() {
  const v = {};
  for (const f of settingFields) v[f.key] = $(f.sel).value || null;
  for (const f of prefixFields) v[f.key] = $(f.input).value.trim();
  v.cogs_enabled = $("setCogsEnabled").checked;
  v.allow_negative_stock = $("setAllowNegative").checked;
  v.tax_rate = parseDecimal($("setTaxRate").value);
  v.costing_method = document.querySelector('input[name="setCostMethod"]:checked')?.value || "average";
  v.units_count = Number(document.querySelector('input[name="setUnitsCount"]:checked')?.value || 1);
  return v;
}

function sourcePreviewHtml(ledgerId, prefix, noun) {
  const ledger = ledgerId ? accountById(ledgerId) : null;
  if (!ledger) return `<span class="muted">معین را انتخاب کنید</span>`;
  const list = sourceOptions(ledgerId, prefix);
  if (!list.length) {
    const where = isNestedLedger(ledger)
      ? `زیر معین «${escapeHtml(ledger.name)}» در زبانه «تفصیلی» کدینگ`
      : "در زبانه «شناور» کدینگ";
    return `<span class="warn-text">هیچ ${noun} فعالی پیدا نشد؛ ${where} تعریف کنید${prefix ? " یا پیشوند را تغییر دهید" : ""}</span>`;
  }
  const names = list.slice(0, 4).map((t) => escapeHtml(t.name)).join("، ");
  return `<strong>${formatNum(list.length)}</strong> ${noun}: ${names}${list.length > 4 ? " …" : ""}`;
}

function productsPreviewHtml(ledgerId) {
  const active = productOptions().length;
  const own = sales.products.filter((p) => p.account_id).length;
  const ledger = ledgerId ? accountById(ledgerId) : null;
  const parts = [`<strong>${formatNum(active)}</strong> کالای فعال تعریف شده`];
  if (own) parts.push(`${formatNum(own)} کالا معین موجودی جداگانه دارد`);
  if (!ledger) parts.push(`<span class="warn-text">کالاهایی که معین جداگانه ندارند بدون این معین قابل ثبت نیستند</span>`);
  return `${parts.join(" · ")} <button type="button" class="link-btn" data-goto-products>تعریف کالاها در انبار</button>`;
}

function typeWarning(id, expect) {
  const a = id ? accountById(id) : null;
  if (!a || !expect || a.account_type === expect) return "";
  return ` <span class="warn-text" title="معمولاً «${typeLabel[expect]}» انتخاب می‌شود">⚠ نوع: ${escapeHtml(accountTypeName(a))}</span>`;
}

function syncSettingsPreview() {
  const v = settingsFormValues();
  $("setCogsField").classList.toggle("hidden", !v.cogs_enabled);
  $("setProductPreview").innerHTML = productsPreviewHtml(v.product_account_id);
  $("setProductPreview").querySelector("[data-goto-products]")?.addEventListener("click", () => gotoProducts());
  $("setCustomerPreview").innerHTML = sourcePreviewHtml(v.customer_account_id, v.customer_code_prefix, "مشتری");
  $("setSupplierPreview").innerHTML = sourcePreviewHtml(v.supplier_account_id, v.supplier_code_prefix, "تأمین‌کننده");
  $("setTaxRate").classList.toggle("input-error", Number.isNaN(v.tax_rate) || v.tax_rate > 100);

  const expectOf = (key) => settingFields.find((f) => f.key === key).expect;
  const name = (key, optional = false) => {
    const a = v[key] ? accountById(v[key]) : null;
    if (!a) return optional ? `<span class="muted">انتخاب نشده</span>` : `<span class="warn-text">انتخاب نشده</span>`;
    return `${codeHtml(fullAccountCode(a))} ${escapeHtml(a.name)}${typeWarning(v[key], expectOf(key))}`;
  };
  const salesAcc = accountById(v.sales_account_id);
  const productAcc = accountById(v.product_account_id);
  /* Product تفصیلی fit on the sales معین only when both use the floating catalog. */
  const perProduct = salesAcc && productAcc && !isNestedLedger(productAcc) && !isNestedLedger(salesAcc)
    ? "هر ردیف با تفصیلی کالا"
    : "یک سطر جمع";
  const inventory = `معین موجودی هر کالا (پیش‌فرض: ${name("product_account_id")})`;
  const taxNote = v.tax_rate > 0 ? "" : " (نرخ پیش‌فرض صفر است)";
  const rows = [
    ["فاکتور فروش", "بدهکار", name("customer_account_id"), "تفصیلی مشتری", "مبلغ قابل پرداخت (با مالیات)"],
    ["", "بستانکار", name("sales_account_id"), perProduct, v.sales_discount_account_id ? "مبلغ ناخالص فروش" : "مبلغ فروش پس از تخفیف"],
  ];
  if (v.sales_discount_account_id) rows.push(["", "بدهکار", name("sales_discount_account_id"), "—", "جمع تخفیف‌ها"]);
  rows.push(["", "بستانکار", name("sales_tax_account_id", true), "—", `مالیات بر ارزش افزوده${taxNote}`]);
  if (v.cogs_enabled) {
    rows.push(
      ["", "بدهکار", name("cogs_account_id"), "—", `بهای تمام‌شده (${costMethodLabel[v.costing_method]})`],
      ["", "بستانکار", inventory, "تفصیلی کالا (اگر متصل باشد)", "بهای تمام‌شده"],
    );
  }
  rows.push(
    ["فاکتور خرید", "بدهکار", inventory, "تفصیلی کالا (اگر متصل باشد)", "مبلغ هر ردیف پس از تخفیف"],
    ["", "بدهکار", name("purchase_tax_account_id", true), "—", `مالیات بر ارزش افزوده${taxNote}`],
    ["", "بستانکار", name("supplier_account_id"), "تفصیلی تأمین‌کننده", "مبلغ قابل پرداخت (با مالیات)"],
  );
  $("setPostingPreview").innerHTML = `
    <h4>سند حسابداری که با هر فاکتور خودکار ثبت می‌شود</h4>
    <table class="data-table">
      <thead><tr><th>فاکتور</th><th>طرف</th><th>معین</th><th>تفصیلی</th><th>مبلغ</th></tr></thead>
      <tbody>${rows.map((r) => `<tr>${r.map((c, i) => `<td${i === 1 ? ' class="side"' : ""}>${c}</td>`).join("")}</tr>`).join("")}</tbody>
    </table>`;
}

async function saveSalesSettings() {
  if (!state.selectedOrgId) return;
  const v = settingsFormValues();
  if (v.cogs_enabled && !v.cogs_account_id) {
    toast("معین بهای تمام‌شده کالای فروش‌رفته را انتخاب کنید", "err");
    return;
  }
  if (Number.isNaN(v.tax_rate) || v.tax_rate > 100) {
    toast("نرخ مالیات باید بین ۰ تا ۱۰۰ باشد", "err");
    return;
  }
  try {
    const out = await api(`/organizations/${state.selectedOrgId}/invoice-settings`, {
      method: "PUT",
      body: JSON.stringify(v),
    });
    sales.settings = out;
    sales.settingsOrg = state.selectedOrgId;
    fillSettingsForm();
    applyDefaultTax();
    syncInvFormChrome();
    syncProdUnitFields();
    toast("تنظیمات فروش و فاکتور ذخیره شد", "ok");
  } catch (e) {
    toast(e.message, "err");
  }
}

/* ——— Warehouse tabs ——— */

function setStockTab(tab) {
  sales.stock.tab = tab;
  document.querySelectorAll("[data-stock-tab]").forEach((b) => b.classList.toggle("active", b.dataset.stockTab === tab));
  $("prodView").classList.toggle("hidden", tab !== "products");
  $("convView").classList.toggle("hidden", tab !== "convert");
  $("stockView").classList.toggle("hidden", tab !== "stock");
  $("stockPrintBtn").classList.toggle("hidden", tab !== "stock");
  $("stockExcelBtn").classList.toggle("hidden", tab !== "stock");
  if (tab === "products") {
    fillProdAccountSelect();
    syncProdUnitFields();
    syncProdLink();
    renderProducts();
  } else if (tab === "convert") {
    syncConvChrome();
    refreshConvCaptions();
    loadConversions().catch((e) => toast(e.message, "err"));
  } else {
    runStock();
  }
}

/* ——— Product catalog ——— */

function fillUnitSelects() {
  const main = $("prodUnit");
  const second = $("prodUnit2");
  if (!main || !second) return;
  const keep = [main.value, second.value];
  const opts = sales.units.map((u) => `<option value="${u.id}">${escapeHtml(u.name)}</option>`).join("");
  main.innerHTML = opts || '<option value="">— واحدی تعریف نشده —</option>';
  second.innerHTML = `<option value="">— بدون واحد دوم —</option>${opts}`;
  if (keep[0] && unitById(keep[0])) main.value = keep[0];
  second.value = keep[1] && unitById(keep[1]) ? keep[1] : "";
  syncProdUnitFields();
}

function fillGroupList() {
  const list = $("prodGroups");
  if (!list) return;
  const groups = [...new Set(sales.products.map((p) => p.group).filter(Boolean))].sort();
  list.innerHTML = groups.map((g) => `<option value="${escapeHtml(g)}"></option>`).join("");
}

function defaultUnitId() {
  return (sales.units.find((u) => u.name === "عدد") || sales.units[0])?.id || "";
}

/* The second unit is offered in two-unit mode, or when the edited product already has one. */
function syncProdUnitFields() {
  if (!$("prodUnit2Field")) return;
  const editing = productById(sales.prod.editId);
  const show = dualUnits() || hasUnit2(editing) || Boolean($("prodUnit2").value);
  $("prodUnit2Field").classList.toggle("hidden", !show);
  const u2 = unitById($("prodUnit2").value);
  $("prodRatioField").classList.toggle("hidden", !show || !u2);
  const u1 = unitById($("prodUnit").value);
  $("prodRatioLabel").textContent = u2
    ? `هر ۱ ${u1?.name || "واحد اصلی"} چند ${u2.name} است؟ (اختیاری)`
    : "مقدار واحد دوم در هر واحد اصلی";
  $("prodUnit2").querySelectorAll("option").forEach((o) => { o.disabled = Boolean(o.value) && o.value === $("prodUnit").value; });
  if ($("prodUnit2").value && $("prodUnit2").value === $("prodUnit").value) $("prodUnit2").value = "";
}

function fillProdAccountSelect() {
  const sel = $("prodAccount");
  if (!sel) return;
  const def = accountById(sales.settings?.product_account_id);
  fillLedgerSelect(sel, sel.value, def ? `پیش‌فرض تنظیمات: ${def.name}` : "پیش‌فرض تنظیمات (انتخاب نشده)");
}

function prodLedger() {
  return accountById($("prodAccount").value || sales.settings?.product_account_id) || null;
}

function prodTafOptions() {
  const ledger = prodLedger();
  return ledger ? activeTafzili().filter((t) => tafziliAllowedOn(t, ledger)).sort(byCode) : [];
}

function setProdTaf(t) {
  const input = $("prodTaf");
  setLinePick(input, t ? tafCode(t, prodLedger()) : "", t?.name || "");
  input.dataset.tafziliId = t ? t.id : "";
}

function syncProdLink() {
  const mode = $("prodTafMode").value;
  $("prodTafField").classList.toggle("hidden", mode !== "existing");
  const ledger = prodLedger();
  const linked = tafziliById($("prodTaf").dataset.tafziliId);
  if (linked && !tafziliAllowedOn(linked, ledger)) setProdTaf(null);
  const hint = $("prodLinkHint");
  if (!ledger) {
    hint.innerHTML = `<span class="warn-text">معین موجودی انتخاب نشده و در «فروش و فاکتور › تنظیمات» هم معین پیش‌فرض کالاها مشخص نیست</span>`;
    return;
  }
  const code = $("prodCode").value.trim();
  const name = $("prodName").value.trim();
  let taf = "بدون تفصیلی — همه کالاهای این معین در حسابداری یک‌جا جمع می‌شوند";
  if (mode === "new") {
    taf = `تفصیلی جدید «${escapeHtml(code || "کد")} — ${escapeHtml(name || "نام")}» ${isNestedLedger(ledger) ? "زیر همین معین" : "در کدهای شناور"} ساخته و متصل می‌شود`;
  } else if (mode === "existing") {
    const t = tafziliById($("prodTaf").dataset.tafziliId);
    taf = t ? `تفصیلی ${codeHtml(tafCode(t, ledger))} ${escapeHtml(t.name)}` : `<span class="warn-text">تفصیلی را انتخاب کنید</span>`;
  }
  hint.innerHTML = `در سند خرید و بهای تمام‌شده: ${codeHtml(fullAccountCode(ledger))} ${escapeHtml(ledger.name)} · ${taf}`;
}

function suggestProductCode() {
  const nums = sales.products.map((p) => String(p.code)).filter((c) => /^\d+$/.test(c));
  if (!nums.length) return "";
  const max = nums.reduce((a, b) => (b.length > a.length || (b.length === a.length && b > a) ? b : a));
  return String(BigInt(max) + 1n).padStart(max.length, "0");
}

function resetProdForm() {
  sales.prod.editId = "";
  if (!$("prodForm")) return;
  $("prodCode").value = suggestProductCode();
  $("prodName").value = "";
  $("prodUnit").value = defaultUnitId();
  $("prodUnit2").value = "";
  $("prodRatio").value = "";
  $("prodGroup").value = "";
  $("prodAccount").value = "";
  $("prodTafMode").value = "new";
  setProdTaf(null);
  $("prodDesc").value = "";
  $("prodActive").checked = true;
  $("prodService").checked = false;
  $("prodEditBar").classList.add("hidden");
  $("prodSaveBtn").textContent = "ذخیره کالا (Ctrl+Enter)";
  $("prodForm").classList.remove("is-editing");
  syncProdUnitFields();
  syncProdLink();
  renderProducts();
}

function startEditProduct(id) {
  const p = productById(id);
  if (!p) return;
  sales.prod.editId = p.id;
  fillProdAccountSelect();
  $("prodCode").value = p.code;
  $("prodName").value = p.name;
  $("prodUnit").value = p.unit_id;
  $("prodUnit2").value = p.unit2_id || "";
  $("prodRatio").value = p.unit2_ratio ? formatNum(p.unit2_ratio) : "";
  $("prodGroup").value = p.group || "";
  syncProdUnitFields();
  $("prodAccount").value = p.account_id || "";
  $("prodTafMode").value = p.tafzili_id ? "existing" : "none";
  setProdTaf(tafziliById(p.tafzili_id));
  $("prodDesc").value = p.description || "";
  $("prodActive").checked = p.is_active;
  $("prodService").checked = Boolean(p.is_service);
  $("prodEditBar").classList.remove("hidden");
  $("prodEditLabel").textContent = `${p.code} — ${p.name}`;
  $("prodSaveBtn").textContent = "ذخیره تغییرات (Ctrl+Enter)";
  $("prodForm").classList.add("is-editing");
  syncProdLink();
  renderProducts();
  $("prodForm").scrollIntoView({ behavior: "smooth", block: "start" });
  $("prodName").focus();
}

async function submitProduct() {
  if (sales.prod.saving || !state.selectedOrgId) return;
  const code = $("prodCode").value.trim();
  const name = $("prodName").value.trim();
  const unitId = $("prodUnit").value;
  const unit2Id = $("prodUnit2Field").classList.contains("hidden") ? "" : $("prodUnit2").value;
  const ratio = unit2Id ? parseDecimal($("prodRatio").value) : 0;
  const mode = $("prodTafMode").value;
  const tafId = $("prodTaf").dataset.tafziliId || "";
  let err = "";
  if (!code) err = "کد کالا را وارد کنید";
  else if (!name) err = "نام کالا را وارد کنید";
  else if (!unitId) err = "واحد اصلی را انتخاب کنید (واحدها در «فروش و فاکتور › تنظیمات» تعریف می‌شوند)";
  else if (Number.isNaN(ratio)) err = "مقدار واحد دوم در هر واحد اصلی نامعتبر است";
  else if (mode !== "none" && !prodLedger()) err = "معین موجودی کالا را انتخاب کنید";
  else if (mode === "existing" && !tafId) err = "تفصیلی را انتخاب کنید";
  if (err) {
    toast(err, "err");
    return;
  }
  const body = {
    code,
    name,
    unit_id: unitId,
    unit2_id: unit2Id || null,
    unit2_ratio: ratio || 0,
    group: $("prodGroup").value.trim(),
    account_id: $("prodAccount").value || null,
    tafzili_id: mode === "existing" ? tafId : null,
    create_tafzili: mode === "new",
    description: $("prodDesc").value.trim(),
    is_active: $("prodActive").checked,
    is_service: $("prodService").checked,
  };
  const editing = Boolean(sales.prod.editId);
  sales.prod.saving = true;
  $("prodSaveBtn").disabled = true;
  try {
    await api(editing ? `/products/${sales.prod.editId}` : `/organizations/${state.selectedOrgId}/products`, {
      method: editing ? "PUT" : "POST",
      body: JSON.stringify(body),
    });
    toast(`کالای «${name}» ${editing ? "به‌روزرسانی شد" : "تعریف شد"}`, "ok");
    await Promise.all([loadProducts(true), mode === "new" ? loadTafzili() : null]);
    resetProdForm();
    $("prodCode").focus();
  } catch (e) {
    toast(e.message, "err");
  } finally {
    sales.prod.saving = false;
    $("prodSaveBtn").disabled = false;
  }
}

function filteredProducts() {
  const q = normalizeSearch(sales.prod.search);
  return sales.products.slice().sort(byCode)
    .filter((p) => !q || normalizeSearch(`${p.code} ${p.name} ${p.group || ""} ${p.unit} ${p.unit2 || ""} ${p.description || ""}`).includes(q));
}

/* "عدد" or "عدد / گرم (هر عدد ۵ گرم)". */
function unitsText(p) {
  if (!hasUnit2(p)) return p.unit;
  return `${p.unit} / ${p.unit2}${p.unit2_ratio ? ` (هر ${p.unit} ${formatNum(p.unit2_ratio)} ${p.unit2})` : ""}`;
}

function renderProducts() {
  const tbody = $("prodTableBody");
  if (!tbody) return;
  const empty = $("prodEmpty");
  const list = filteredProducts();
  $("prodCount").textContent = sales.products.length ? `${formatNum(list.length)} از ${formatNum(sales.products.length)}` : "";
  let msg = "";
  if (!state.selectedOrgId) msg = "ابتدا شرکت را انتخاب کنید";
  else if (!sales.products.length) msg = "هنوز کالایی تعریف نشده است";
  else if (!list.length) msg = "موردی یافت نشد";
  empty.textContent = msg;
  empty.classList.toggle("hidden", !msg);
  tbody.innerHTML = list.map((p) => {
    const ledger = productLedgerOf(p);
    const t = p.tafzili_id ? tafziliById(p.tafzili_id) : null;
    const bal = stockOf(p.id).qty;
    return `<tr class="${sales.prod.editId === p.id ? "row-editing" : ""}">
      <td>${codeHtml(p.code)}</td>
      <td>${escapeHtml(p.name)}${p.is_service ? ' <span class="badge status-draft">خدماتی</span>' : ""}${p.description ? ` <span class="muted">— ${escapeHtml(p.description)}</span>` : ""}</td>
      <td>${p.group ? escapeHtml(p.group) : '<span class="muted">—</span>'}</td>
      <td>${escapeHtml(unitsText(p))}</td>
      <td>${ledger ? `${codeHtml(fullAccountCode(ledger))} ${escapeHtml(ledger.name)}${p.account_id ? "" : ' <span class="muted">(پیش‌فرض)</span>'}` : '<span class="warn-text">تعیین نشده</span>'}</td>
      <td>${t ? `${codeHtml(tafCode(t, ledger))} ${escapeHtml(t.name)}` : "—"}</td>
      <td class="num${bal < 0 ? " neg" : ""}">${escapeHtml(stockText(p))}</td>
      <td>${p.is_active ? '<span class="badge status-open">فعال</span>' : '<span class="badge status-closed">غیرفعال</span>'}</td>
      <td class="col-actions">
        <div class="actions">
          <button type="button" class="small" data-prod-edit="${p.id}">ویرایش</button>
          <button type="button" class="small secondary" data-prod-kardex="${p.id}">کاردکس</button>
          ${p.in_use ? "" : `<button type="button" class="small danger" data-prod-delete="${p.id}">حذف</button>`}
        </div>
      </td>
    </tr>`;
  }).join("");
  tbody.querySelectorAll("[data-prod-edit]").forEach((btn) => {
    btn.addEventListener("click", () => startEditProduct(btn.dataset.prodEdit));
  });
  tbody.querySelectorAll("[data-prod-kardex]").forEach((btn) => {
    btn.addEventListener("click", () => {
      sales.stock.productId = btn.dataset.prodKardex;
      sales.stock.kardex = null;
      setStockTab("stock");
    });
  });
  tbody.querySelectorAll("[data-prod-delete]").forEach((btn) => {
    btn.addEventListener("click", () => {
      const p = productById(btn.dataset.prodDelete);
      if (!p) return;
      confirmAction({
        title: "حذف کالا",
        message: `کالای «${p.code} — ${p.name}» حذف شود؟ تفصیلی متصل به آن در کدینگ باقی می‌ماند.`,
        okText: "حذف کالا",
        onConfirm: async () => {
          try {
            await api(`/products/${p.id}`, { method: "DELETE" });
            toast("کالا حذف شد", "ok");
            if (sales.prod.editId === p.id) resetProdForm();
            await loadProducts(true);
            renderProducts();
          } catch (e) { toast(e.message, "err"); }
        },
      });
    });
  });
}

function exportProductsExcel() {
  const list = filteredProducts();
  if (!list.length) {
    toast("کالایی برای خروجی نیست", "err");
    return;
  }
  const rows = [[scopeLabel()], ["تعریف کالاها"], [],
    ["کد", "نام کالا", "گروه", "واحد", "واحد دوم", "نسبت واحد دوم", "کد معین موجودی", "معین موجودی", "کد تفصیلی", "تفصیلی",
      "موجودی", "موجودی واحد دوم", "وضعیت", "توضیحات"]];
  for (const p of list) {
    const ledger = productLedgerOf(p);
    const t = p.tafzili_id ? tafziliById(p.tafzili_id) : null;
    const s = stockOf(p.id);
    rows.push([p.code, p.name, p.group || "", p.unit, p.unit2 || "", p.unit2_ratio || "", ledger ? fullAccountCode(ledger) : "", ledger?.name || "",
      t ? tafCode(t, ledger) : "", t?.name || "", s.qty, hasUnit2(p) ? s.qty2 : "", p.is_active ? "فعال" : "غیرفعال", p.description || ""]);
  }
  downloadCSV("products.csv", rows);
}

/* ——— Warehouse: stock summary and kardex ——— */

function stockApplyPreset(kind, run = true) {
  const fy = activeFy();
  const today = todayIso();
  let from = "";
  let to = today;
  if (fy && kind !== "all") {
    const start = String(fy.start_date).slice(0, 10);
    const end = String(fy.end_date).slice(0, 10);
    from = start;
    to = kind === "today" ? clampIso(today, start, end) : end;
  }
  if ($("stockFrom")) Jalali.setInputFromISO($("stockFrom"), from);
  if ($("stockTo")) Jalali.setInputFromISO($("stockTo"), to);
  if (run) runStock();
}

function readStockRange() {
  const read = (el, label) => {
    if (!el.value.trim()) return "";
    const iso = Jalali.jalaliInputToISO(el.value);
    if (!iso) throw new Error(`تاریخ ${label} نامعتبر است`);
    return iso;
  };
  const from = read($("stockFrom"), "شروع");
  const to = read($("stockTo"), "پایان");
  if (from && to && to < from) throw new Error("تاریخ پایان قبل از تاریخ شروع است");
  return { from, to };
}

async function refreshStockPanel() {
  renderSalesScope();
  if (!$("stockFrom").value.trim() && !$("stockTo").value.trim()) stockApplyPreset("year", false);
  try {
    await Promise.all([loadSalesSettings(), loadProducts(), loadSalesStock()]);
  } catch (e) {
    toast(e.message, "err");
  }
  setStockTab(sales.stock.tab);
}

async function runStock() {
  const st = sales.stock;
  const orgId = state.selectedOrgId;
  if (!orgId) {
    st.rows = [];
    st.kardex = null;
    renderStock();
    return;
  }
  let range;
  try {
    range = readStockRange();
  } catch (e) {
    toast(e.message, "err");
    return;
  }
  const seq = ++st.seq;
  const qs = `from=${range.from}&to=${range.to}`;
  try {
    if (st.productId) {
      const k = await api(`/organizations/${orgId}/inventory/kardex?product_id=${st.productId}&${qs}`);
      if (seq !== st.seq) return;
      st.kardex = k;
    } else {
      const rows = await api(`/organizations/${orgId}/inventory/stock?${qs}`);
      if (seq !== st.seq) return;
      st.rows = rows || [];
    }
    st.range = range;
    renderStock();
  } catch (e) {
    if (seq === st.seq) toast(e.message, "err");
  }
}

function openKardex(productId) {
  sales.stock.productId = productId;
  sales.stock.kardex = null;
  renderStock();
  runStock();
}

function closeKardex() {
  sales.stock.productId = "";
  sales.stock.kardex = null;
  renderStock();
  runStock();
}

function stockRangeText() {
  const { from, to } = sales.stock.range;
  if (!from && !to) return "همه تاریخ‌ها";
  return `${from ? `از ${formatDate(from)}` : "از ابتدا"} ${to ? `تا ${formatDate(to)}` : "تا امروز"}`;
}

function methodText() {
  return costMethodLabel[sales.settings?.costing_method] || costMethodLabel.average;
}

function qtyCell(n) {
  return `<td class="num${n < 0 ? " neg" : ""}">${n ? formatNum(n) : "—"}</td>`;
}

function amtCell(n, strong = false) {
  const v = n ? formatNum(n) : "—";
  return `<td class="num${n < 0 ? " neg" : ""}">${strong ? `<strong>${v}</strong>` : v}</td>`;
}

/* A quantity cell with the second-unit amount beneath it when the product has one. */
function qty2Cell(qty, qty2, unit2) {
  const neg = qty < 0 || (unit2 && qty2 < 0);
  const main = qty ? formatNum(qty) : "—";
  const second = unit2 && qty2 ? `<small class="q2">${formatNum(qty2)} ${escapeHtml(unit2)}</small>` : "";
  return `<td class="num${neg ? " neg" : ""}">${main}${second}</td>`;
}

/* Sum of key over rows when they share one unit, shown with that unit; "" otherwise. */
function unitSum(rows, key, unitKey) {
  const units = new Set(rows.map((r) => r[unitKey]).filter(Boolean));
  if (units.size !== 1 || rows.some((r) => !r[unitKey])) return null;
  return { sum: round3(rows.reduce((s, r) => s + (r[key] || 0), 0)), unit: [...units][0] };
}

function groupQtyCell(rows, key) {
  const main = unitSum(rows, key, "unit");
  const second = unitSum(rows, `${key}2`, "unit2");
  const neg = (main && main.sum < 0) || (second && second.sum < 0);
  const a = main ? `${formatNum(main.sum)} <small>${escapeHtml(main.unit)}</small>` : "—";
  const b = second ? `<small class="q2">${formatNum(second.sum)} ${escapeHtml(second.unit)}</small>` : "";
  return `<td class="num${neg ? " neg" : ""}"><strong>${a}</strong>${b}</td>`;
}

function filteredStockRows() {
  const q = normalizeSearch(sales.stock.search);
  return sales.stock.rows.filter((r) => {
    if (sales.stock.hideEmpty && !r.opening_qty && !r.in_qty && !r.out_qty && !r.balance_qty
      && !r.opening_qty2 && !r.in_qty2 && !r.out_qty2 && !r.balance_qty2) return false;
    return !q || normalizeSearch(`${r.code} ${r.name} ${r.group || ""} ${r.unit} ${r.unit2 || ""}`).includes(q);
  });
}

function stockUnitText(r) {
  return r.unit2 ? `${r.unit} / ${r.unit2}` : r.unit;
}

function setStockSummary(html) {
  const el = $("stockSummary");
  el.innerHTML = html;
  el.classList.toggle("hidden", !html);
}

/* "۴۰ گرم" per second unit; several units stay separate. */
function unit2TotalsHtml(rows) {
  const totals = new Map();
  for (const r of rows) {
    if (!r.unit2) continue;
    totals.set(r.unit2, round3((totals.get(r.unit2) || 0) + (r.balance_qty2 || 0)));
  }
  return [...totals].map(([u, n]) => `<strong class="${n < 0 ? "neg" : ""}">${formatNum(n)} ${escapeHtml(u)}</strong>`).join(" و ");
}

function stockListSummary(rows) {
  const total = unit2TotalsHtml(rows);
  if (!total) return "";
  const groups = new Map();
  for (const r of rows) {
    if (!r.group || !r.unit2) continue;
    if (!groups.has(r.group)) groups.set(r.group, []);
    groups.get(r.group).push(r);
  }
  const parts = [...groups].map(([g, list]) => `${escapeHtml(g)}: ${unit2TotalsHtml(list)}`);
  const oneGroupOnly = parts.length === 1 && !rows.some((r) => r.unit2 && !r.group);
  const breakdown = parts.length && !oneGroupOnly ? ` <span class="muted">(${parts.join(" · ")})</span>` : "";
  return `موجودی بر اساس واحد دوم در پایان دوره: ${total}${breakdown}`;
}

function kardexSummary(k, unit, unit2) {
  if (!k || !unit2) return "";
  const last = k.rows[k.rows.length - 1];
  const qty = last?.balance_qty || 0;
  const qty2 = last?.balance_qty2 || 0;
  return `موجودی «${escapeHtml(k.name)}» در پایان دوره: <strong class="${qty2 < 0 ? "neg" : ""}">${formatNum(qty2)} ${escapeHtml(unit2)}</strong>`
    + ` <span class="muted">(${formatNum(qty)} ${escapeHtml(unit)})</span>`;
}

function renderStock() {
  const st = sales.stock;
  $("stockBackBtn").classList.toggle("hidden", !st.productId);
  if (st.productId) renderKardexView();
  else renderStockList();
}

function renderStockList() {
  const rows = filteredStockRows();
  $("stockTitle").textContent = "موجودی کالاها";
  $("stockMeta").textContent = `${stockRangeText()} · ${methodText()} · روی هر کالا کلیک کنید تا کاردکس آن باز شود`;
  $("stockThead").innerHTML = `
    <tr>
      <th rowspan="2">کد</th><th rowspan="2">کالا</th><th rowspan="2">واحد</th>
      <th colspan="2" class="grp">اول دوره</th>
      <th colspan="3" class="grp">ورود (خرید و تبدیل)</th>
      <th colspan="3" class="grp">خروج (فروش و تبدیل)</th>
      <th colspan="3" class="grp">مانده</th>
    </tr>
    <tr>
      <th class="num">مقدار</th><th class="num">مبلغ</th>
      <th class="num">مقدار</th><th class="num">نرخ میانگین</th><th class="num">مبلغ</th>
      <th class="num">مقدار</th><th class="num">بهای تمام‌شده</th><th class="num">مبلغ فروش</th>
      <th class="num">مقدار</th><th class="num">نرخ میانگین</th><th class="num">ارزش</th>
    </tr>`;
  const tbody = $("stockTbody");
  const productRow = (r) => `
    <tr class="rep-drill" tabindex="0" data-stock-product="${r.product_id}">
      <td>${codeHtml(r.code)}</td>
      <td>${escapeHtml(r.name)}${r.is_active ? "" : ' <span class="muted">(غیرفعال)</span>'}</td>
      <td>${escapeHtml(stockUnitText(r))}</td>
      ${qty2Cell(r.opening_qty, r.opening_qty2, r.unit2)}${amtCell(r.opening_value)}
      ${qty2Cell(r.in_qty, r.in_qty2, r.unit2)}${amtCell(r.in_rate)}${amtCell(r.in_value)}
      ${qty2Cell(r.out_qty, r.out_qty2, r.unit2)}${amtCell(r.out_cost)}${amtCell(r.sales_amount)}
      ${qty2Cell(r.balance_qty, r.balance_qty2, r.unit2)}${amtCell(r.avg_cost)}${amtCell(r.balance_value, true)}
    </tr>`;
  const sumOf = (list, k) => list.reduce((s, r) => s + (r[k] || 0), 0);
  const groupRows = (name, list) => `
    <tr class="stock-group-head"><td colspan="14">${name ? `گروه: <strong>${escapeHtml(name)}</strong>` : "بدون گروه"}</td></tr>
    ${list.map(productRow).join("")}
    <tr class="stock-group-sum">
      <td colspan="3">جمع ${name ? `گروه «${escapeHtml(name)}»` : "کالاهای بدون گروه"} (${formatNum(list.length)} کالا)</td>
      ${groupQtyCell(list, "opening_qty")}${amtCell(sumOf(list, "opening_value"))}
      ${groupQtyCell(list, "in_qty")}<td></td>${amtCell(sumOf(list, "in_value"))}
      ${groupQtyCell(list, "out_qty")}${amtCell(sumOf(list, "out_cost"))}${amtCell(sumOf(list, "sales_amount"))}
      ${groupQtyCell(list, "balance_qty")}<td></td>${amtCell(sumOf(list, "balance_value"), true)}
    </tr>`;
  if (rows.some((r) => r.group)) {
    const groups = new Map();
    for (const r of rows) {
      const g = r.group || "";
      if (!groups.has(g)) groups.set(g, []);
      groups.get(g).push(r);
    }
    tbody.innerHTML = [...groups].map(([g, list]) => groupRows(g, list)).join("");
  } else {
    tbody.innerHTML = rows.map(productRow).join("");
  }
  setStockSummary(stockListSummary(rows));
  const sum = (k) => rows.reduce((s, r) => s + (r[k] || 0), 0);
  $("stockTfoot").innerHTML = rows.length ? `<tr>
      <td colspan="3">جمع مبالغ</td>
      <td></td>${amtCell(sum("opening_value"))}
      <td></td><td></td>${amtCell(sum("in_value"))}
      <td></td>${amtCell(sum("out_cost"))}${amtCell(sum("sales_amount"))}
      <td></td><td></td>${amtCell(sum("balance_value"), true)}
    </tr>` : "";
  const empty = $("stockEmpty");
  let msg = "";
  if (!state.selectedOrgId) msg = "ابتدا شرکت را انتخاب کنید";
  else if (!sales.stock.rows.length) msg = "کالایی تعریف نشده است؛ از زبانه «تعریف کالاها» کالا اضافه کنید";
  else if (!rows.length) msg = "موردی یافت نشد";
  empty.textContent = msg;
  empty.classList.toggle("hidden", !msg);
  tbody.querySelectorAll("[data-stock-product]").forEach((tr) => {
    const open = () => openKardex(tr.dataset.stockProduct);
    tr.addEventListener("click", open);
    tr.addEventListener("keydown", (e) => {
      if (e.key === "Enter") open();
    });
  });
}

function kardexRowText(r) {
  if (r.kind === "opening") return "مانده از قبل";
  const label = `${invKindLabel[r.kind]} #${formatNum(r.invoice_no)}`;
  if (r.kind === "conversion") return `${label} — ${r.in_qty ? "حاصل تبدیل" : "مصرف در تبدیل"}`;
  return r.party_name ? `${label} — ${r.party_name}` : label;
}

function renderKardexView() {
  const k = sales.stock.kardex;
  const p = productById(sales.stock.productId);
  const unit = k?.unit || p?.unit || "";
  const unit2 = k ? k.unit2 || "" : p?.unit2 || "";
  $("stockTitle").textContent = `کاردکس کالا: ${k?.name || p?.name || ""}${unit ? ` (واحد: ${unit}${unit2 ? ` و ${unit2}` : ""})` : ""}`;
  const method = costMethodLabel[k?.costing_method] || methodText();
  $("stockMeta").textContent = `${stockRangeText()} · ${method} · روی هر ردیف کلیک کنید تا فاکتور یا سند تبدیل باز شود`;
  $("stockThead").innerHTML = `
    <tr>
      <th rowspan="2">تاریخ</th><th rowspan="2">شرح</th>
      <th colspan="3" class="grp">ورود</th>
      <th colspan="3" class="grp">خروج</th>
      <th colspan="3" class="grp">مانده</th>
    </tr>
    <tr>
      <th class="num">مقدار</th><th class="num">نرخ</th><th class="num">مبلغ</th>
      <th class="num">مقدار</th><th class="num">نرخ</th><th class="num">مبلغ</th>
      <th class="num">مقدار</th><th class="num">نرخ</th><th class="num">مبلغ</th>
    </tr>`;
  const rows = k?.rows || [];
  setStockSummary(kardexSummary(k, unit, unit2));
  const tbody = $("stockTbody");
  tbody.innerHTML = rows.map((r) => `
    <tr class="${r.kind === "opening" ? "rep-opening" : "rep-drill tb-doc"}"${r.invoice_id ? ` tabindex="0" data-kardex-inv="${r.invoice_id}" data-kardex-kind="${r.kind}"` : ""}>
      <td class="num">${r.date ? formatDate(r.date) : "—"}</td>
      <td>${escapeHtml(kardexRowText(r))}${r.kind === "sale" && r.sale_amount ? ` <span class="muted">(فروش ${formatNum(r.sale_amount)})</span>` : ""}</td>
      ${qty2Cell(r.in_qty, r.in_qty2, unit2)}${amtCell(r.in_rate)}${amtCell(r.in_value)}
      ${qty2Cell(r.out_qty, r.out_qty2, unit2)}${amtCell(r.out_rate)}${amtCell(r.out_value)}
      ${qty2Cell(r.balance_qty, r.balance_qty2, unit2)}${amtCell(r.balance_rate)}${amtCell(r.balance_value, true)}
    </tr>`).join("");
  const docs = rows.filter((r) => r.kind !== "opening");
  const sum = (key) => round3(docs.reduce((s, r) => s + (r[key] || 0), 0));
  const last = rows[rows.length - 1];
  $("stockTfoot").innerHTML = rows.length ? `<tr>
      <td colspan="2">جمع دوره</td>
      ${qty2Cell(sum("in_qty"), sum("in_qty2"), unit2)}<td></td>${amtCell(sum("in_value"))}
      ${qty2Cell(sum("out_qty"), sum("out_qty2"), unit2)}<td></td>${amtCell(sum("out_value"))}
      ${qty2Cell(last.balance_qty, last.balance_qty2, unit2)}${amtCell(last.balance_rate)}${amtCell(last.balance_value, true)}
    </tr>` : "";
  const empty = $("stockEmpty");
  const msg = !k ? "در حال بارگذاری…" : rows.length ? "" : "این کالا در این بازه گردشی ندارد";
  empty.textContent = msg;
  empty.classList.toggle("hidden", !msg);
  tbody.querySelectorAll("[data-kardex-inv]").forEach((tr) => {
    const open = () => (tr.dataset.kardexKind === "conversion"
      ? openConversion(tr.dataset.kardexInv)
      : openInvoice(tr.dataset.kardexKind, tr.dataset.kardexInv));
    tr.addEventListener("click", open);
    tr.addEventListener("keydown", (e) => {
      if (e.key === "Enter") open();
    });
  });
}

function printStock() {
  const st = sales.stock;
  const title = st.productId ? $("stockTitle").textContent : "موجودی کالاها";
  const table = document.querySelector(".stock-table").cloneNode(true);
  table.querySelectorAll("[tabindex]").forEach((el) => el.removeAttribute("tabindex"));
  openPrintWindow(title, `
    <h1>${escapeHtml(title)}</h1>
    <p>${escapeHtml(scopeLabel())} · ${escapeHtml(stockRangeText())} · ${escapeHtml(methodText())}</p>
    ${$("stockSummary").innerHTML ? `<p>${$("stockSummary").innerHTML}</p>` : ""}
    ${table.outerHTML}`);
}

function exportStockExcel() {
  const st = sales.stock;
  const summary = $("stockSummary").textContent.trim();
  const head = [[scopeLabel()], [stockRangeText()], [methodText()], ...(summary ? [[summary]] : []), []];
  if (st.productId) {
    const k = st.kardex;
    if (!k) return;
    const u2 = k.unit2 || "";
    const q2 = (label) => (u2 ? [`${label} (${u2})`] : []);
    const rows = [...head, [`کاردکس کالا ${k.code} — ${k.name} (واحد: ${k.unit}${u2 ? ` و ${u2}` : ""})`], [],
      ["تاریخ", "شرح", "ورود مقدار", ...q2("ورود"), "ورود نرخ", "ورود مبلغ", "خروج مقدار", ...q2("خروج"), "خروج نرخ", "خروج مبلغ",
        "مبلغ فروش", "مانده مقدار", ...q2("مانده"), "مانده نرخ", "مانده مبلغ"]];
    for (const r of k.rows) {
      const v2 = (n) => (u2 ? [n] : []);
      rows.push([r.date ? formatDate(r.date) : "", kardexRowText(r), r.in_qty, ...v2(r.in_qty2), r.in_rate, r.in_value,
        r.out_qty, ...v2(r.out_qty2), r.out_rate, r.out_value, r.sale_amount, r.balance_qty, ...v2(r.balance_qty2), r.balance_rate, r.balance_value]);
    }
    downloadCSV(`kardex-${k.code}.csv`, rows);
    return;
  }
  const list = filteredStockRows();
  if (!list.length) {
    toast("کالایی برای خروجی نیست", "err");
    return;
  }
  const rows = [...head,
    ["کد", "کالا", "گروه", "واحد", "واحد دوم", "اول دوره مقدار", "اول دوره واحد دوم", "اول دوره مبلغ",
      "ورود مقدار", "ورود واحد دوم", "ورود نرخ میانگین", "ورود مبلغ",
      "خروج مقدار", "خروج واحد دوم", "بهای تمام‌شده", "مبلغ فروش",
      "مانده مقدار", "مانده واحد دوم", "نرخ میانگین", "ارزش مانده"]];
  for (const r of list) {
    const v2 = (n) => (r.unit2 ? n : "");
    rows.push([r.code, r.name, r.group || "", r.unit, r.unit2 || "", r.opening_qty, v2(r.opening_qty2), r.opening_value,
      r.in_qty, v2(r.in_qty2), r.in_rate, r.in_value, r.out_qty, v2(r.out_qty2), r.out_cost, r.sales_amount,
      r.balance_qty, v2(r.balance_qty2), r.avg_cost, r.balance_value]);
  }
  downloadCSV("stock.csv", rows);
}

/* ——— Warehouse: stock conversion (تبدیل کالا) ———
   Consumed lines leave stock at their cost under the costing method; the produced lines receive
   that cost by weight (second-unit amounts when all have one, else quantities). */

const convDirLabel = { out: "مصرفی", in: "حاصل" };

function convWrap(dir) {
  return dir === "in" ? $("convInLines") : $("convOutLines");
}

function addConvLine(dir, line = null) {
  const wrap = convWrap(dir);
  if (!wrap) return null;
  const row = document.createElement("div");
  row.className = "conv-line";
  row.dataset.dir = dir;
  row.innerHTML = `
    <span class="je-line-no" aria-hidden="true"></span>
    <div class="acc-combo">
      <input class="inv-product-input inv-code-input" type="text" autocomplete="off" placeholder="کد یا نام کالا…" />
      <div class="acc-name"></div>
      <div class="acc-suggest hidden"></div>
    </div>
    <input class="inv-qty inv-num" type="text" inputmode="decimal" dir="ltr" placeholder="۰" />
    <input class="inv-qty2 inv-num inv-col2" type="text" inputmode="decimal" dir="ltr" placeholder="—" disabled />
    <input class="inv-desc-input" type="text" autocomplete="off" placeholder="اختیاری" />
    <button type="button" class="je-remove" title="حذف ردیف" aria-label="حذف ردیف" tabindex="-1">×</button>`;
  wrap.appendChild(row);
  const productInput = row.querySelector(".inv-product-input");
  const qtyEl = row.querySelector(".inv-qty");
  const qty2El = row.querySelector(".inv-qty2");
  const descEl = row.querySelector(".inv-desc-input");
  bindQty2(row, validateConvForm);

  if (line) {
    qtyEl.value = formatNum(line.quantity);
    setLineProduct(productInput, productById(line.product_id));
    if (!productInput.dataset.productId) productInput.value = line.product_id;
    if (line.quantity2 && !qty2El.disabled) {
      qty2El.value = formatNum(line.quantity2);
      qty2El.dataset.auto = "0";
    }
    descEl.value = line.description || "";
  }

  bindLineCombo(productInput, {
    idKey: "productId",
    byId: productById,
    filter: (q) => filterProducts(q),
    find: (q) => findProduct(q),
    itemHtml: productItemHtml,
    emptyMsg: () => (sales.products.length ? "کالایی یافت نشد" : "کالایی تعریف نشده؛ از زبانه «تعریف کالاها» اضافه کنید"),
    set: setLineProduct,
    validate: validateConvForm,
    onPick: () => validateConvForm(),
    next: () => focusField(qtyEl),
  });
  qtyEl.addEventListener("input", () => {
    syncAutoQty2(row);
    validateConvForm();
  });
  qtyEl.addEventListener("blur", () => {
    const q = parseDecimal(qtyEl.value);
    if (q > 0) qtyEl.value = formatNum(q);
  });
  descEl.addEventListener("input", () => validateConvForm());
  const nextRow = () => {
    const next = row.nextElementSibling;
    focusField((next || addConvLine(dir))?.querySelector(".inv-product-input"));
  };
  onEnter(qtyEl, () => (qty2El.disabled || !showUnit2() ? focusField(descEl) : focusField(qty2El)));
  onEnter(qty2El, () => focusField(descEl));
  onEnter(descEl, nextRow);
  row.querySelector(".je-remove").addEventListener("click", () => {
    if (wrap.children.length <= 1) {
      setLineProduct(productInput, null);
      qtyEl.value = "";
      qty2El.value = "";
      descEl.value = "";
    } else {
      row.remove();
    }
    validateConvForm();
  });
  validateConvForm();
  return row;
}

function convRowValues(row) {
  const input = row.querySelector(".inv-product-input");
  return {
    dir: row.dataset.dir,
    productId: input.dataset.productId || "",
    productText: input.value.trim(),
    qty: parseDecimal(row.querySelector(".inv-qty").value),
    qty2: parseDecimal(row.querySelector(".inv-qty2").value),
    description: row.querySelector(".inv-desc-input").value.trim(),
  };
}

function convRows(dir) {
  return [...(convWrap(dir)?.querySelectorAll(".conv-line") || [])].map(convRowValues)
    .filter((v) => v.productText || v.qty || v.description);
}

/* Totals per unit: "۱ عدد · ۱۰ گرم". */
function convTotals(rows) {
  const byUnit = new Map();
  const add = (unit, n) => {
    if (!unit || !(n > 0)) return;
    byUnit.set(unit, round3((byUnit.get(unit) || 0) + n));
  };
  for (const v of rows) {
    const p = productById(v.productId);
    if (!p) continue;
    add(p.unit, v.qty);
    if (hasUnit2(p)) add(p.unit2, v.qty2 || defaultQty2(p, v.qty) || 0);
  }
  return byUnit;
}

function unitTotalsText(map) {
  return [...map].map(([u, n]) => `${formatNum(n)} ${u}`).join(" · ");
}

function convFormError() {
  if (!Jalali.jalaliInputToISO($("convDate").value)) return "تاریخ سند تبدیل نامعتبر است";
  const allowed = new Set(productOptions().map((p) => p.id));
  for (const dir of ["out", "in"]) {
    const rows = [...(convWrap(dir)?.querySelectorAll(".conv-line") || [])].map(convRowValues);
    let count = 0;
    for (let i = 0; i < rows.length; i++) {
      const v = rows[i];
      if (!v.productText && !v.qty && !v.description) continue;
      const where = `${convDirLabel[dir]} ردیف ${formatNum(i + 1)}`;
      if (!v.productId) return `${where}: کالا انتخاب نشده است`;
      if (!allowed.has(v.productId)) return `${where}: کالا غیرفعال است یا تعریف نشده`;
      const p = productById(v.productId);
      if (!productLedgerOf(p)) return `${where}: معین موجودی کالای «${p.name}» مشخص نیست`;
      if (Number.isNaN(v.qty) || !v.qty) return `${where}: تعداد را وارد کنید`;
      const q2err = qty2Error(p, v.qty2);
      if (q2err) return `${where}: ${q2err}`;
      count++;
    }
    if (!count) return dir === "out" ? "حداقل یک کالای مصرفی لازم است" : "حداقل یک کالای حاصل لازم است";
  }
  return "";
}

function convStockWarning() {
  if (sales.conv.editId || sales.settings?.allow_negative_stock) return "";
  const need = {};
  for (const v of convRows("out")) {
    if (v.productId && v.qty > 0) need[v.productId] = (need[v.productId] || 0) + v.qty;
  }
  for (const [id, qty] of Object.entries(need)) {
    const p = productById(id);
    const bal = stockOf(id).qty;
    if (qty > bal + 1e-9) return `موجودی «${p?.name || ""}» ${qtyText(bal, p?.unit)} است و کمتر از مقدار مصرفی است`;
  }
  return "";
}

function validateConvForm() {
  const msg = $("convValidateMsg");
  if (!msg) return false;
  const outRows = convRows("out");
  const inRows = convRows("in");
  const outTotals = convTotals(outRows);
  const inTotals = convTotals(inRows);
  $("convOutSum").textContent = outTotals.size ? `جمع: ${unitTotalsText(outTotals)}` : "";
  $("convInSum").textContent = inTotals.size ? `جمع: ${unitTotalsText(inTotals)}` : "";

  const products = [...outRows, ...inRows].map((v) => productById(v.productId)).filter(Boolean);
  const outputs = inRows.map((v) => productById(v.productId)).filter(Boolean);
  const byWeight = outputs.length && outputs.every(hasUnit2)
    && inRows.every((v) => !productById(v.productId) || v.qty2 > 0 || defaultQty2(productById(v.productId), v.qty));
  const notes = [];
  if (outputs.length) {
    notes.push(byWeight
      ? "بهای کالاهای مصرفی به نسبت مقدار واحد دوم (مثلاً وزن) بین کالاهای حاصل تقسیم می‌شود"
      : "بهای کالاهای مصرفی به نسبت تعداد بین کالاهای حاصل تقسیم می‌شود");
  }
  for (const [unit, n] of outTotals) {
    if (!inTotals.has(unit) || !products.some((p) => p.unit2 === unit)) continue;
    const diff = round3(n - inTotals.get(unit));
    if (diff) notes.push(`<span class="warn-text">اختلاف ${escapeHtml(unit)}: ${formatNum(diff)} ${diff > 0 ? "(کاهش/ضایعات)" : "(افزایش)"}</span>`);
  }
  $("convHint").innerHTML = notes.join(" · ");

  const err = convFormError();
  const touched = outRows.length || inRows.length;
  if (err) {
    msg.textContent = touched ? err : "";
    msg.className = `je-validate${touched ? " err" : ""}`;
    return false;
  }
  const warn = convStockWarning();
  msg.textContent = warn ? `⚠ ${warn}` : "سند تبدیل آماده ثبت است";
  msg.className = `je-validate ${warn ? "err" : "ok"}`;
  return true;
}

function syncConvChrome() {
  const editing = Boolean(sales.conv.editId);
  $("convEditBar").classList.toggle("hidden", !editing);
  $("convEditLabel").textContent = editing ? `#${formatNum(sales.conv.editNo)}` : "";
  $("convBackToReport").classList.toggle("hidden", !(editing && sales.conv.returnTo));
  $("convForm").classList.toggle("is-editing", editing);
  $("convForm").classList.toggle("is-readonly", !isFyWritable());
  $("convSaveBtn").textContent = editing ? "ذخیره تغییرات (Ctrl+Enter)" : "ثبت سند تبدیل (Ctrl+Enter)";
  syncUnit2Columns();
}

function refreshConvCaptions() {
  document.querySelectorAll(".conv-line .inv-product-input").forEach((input) => {
    const p = productById(input.dataset.productId);
    if (p) setLineCaption(input, productCaption(p));
  });
}

function resetConvForm() {
  sales.conv.editId = "";
  sales.conv.editNo = null;
  sales.conv.returnTo = null;
  if (!$("convForm")) return;
  $("convDesc").value = "";
  $("convOutLines").innerHTML = "";
  $("convInLines").innerHTML = "";
  addConvLine("out");
  addConvLine("in");
  const date = Jalali.jalaliInputToISO($("convDate").value);
  const fy = activeFy();
  if (!date || (fy && (date < String(fy.start_date).slice(0, 10) || date > String(fy.end_date).slice(0, 10)))) {
    Jalali.setInputFromISO($("convDate"), defaultDocDate());
  }
  const msg = $("convValidateMsg");
  msg.textContent = "";
  msg.className = "je-validate";
  syncConvChrome();
  validateConvForm();
  renderConvTable();
}

async function loadConversions() {
  if (!state.selectedOrgId || !state.selectedFyId) {
    sales.conv.list = [];
    renderConvTable();
    return;
  }
  const key = scopeKey();
  const rows = await api(`/organizations/${state.selectedOrgId}/stock-conversions?fiscal_year_id=${state.selectedFyId}`);
  if (key !== scopeKey()) return;
  sales.conv.list = rows || [];
  renderConvTable();
}

function convLinesText(lines) {
  const names = (lines || []).map((l) => {
    const p = productById(l.product_id);
    if (!p) return "—";
    return `${p.name} × ${qty2Text(l.quantity, p.unit, l.quantity2, l.quantity2 ? p.unit2 : "")}`;
  });
  const head = names.slice(0, 2).join("، ");
  return names.length > 2 ? `${head} و ${formatNum(names.length - 2)} قلم دیگر` : head;
}

function filteredConversions() {
  const q = normalizeSearch(sales.conv.search);
  if (!q) return sales.conv.list;
  return sales.conv.list.filter((c) => normalizeSearch([
    c.conversion_no, formatDate(c.conversion_date), c.conversion_date, c.description,
    ...[...c.inputs, ...c.outputs].map((l) => {
      const p = productById(l.product_id);
      return p ? `${p.code} ${p.name}` : "";
    }),
  ].join(" ")).includes(q));
}

function renderConvTable() {
  const tbody = $("convTableBody");
  if (!tbody) return;
  const empty = $("convEmpty");
  const all = sales.conv.list;
  const rows = filteredConversions();
  $("convCount").textContent = all.length ? `${formatNum(rows.length)} از ${formatNum(all.length)}` : "";
  let msg = "";
  if (!state.selectedOrgId) msg = "ابتدا شرکت را انتخاب کنید";
  else if (!state.selectedFyId) msg = "برای این شرکت سال مالی انتخاب نشده است";
  else if (!all.length) msg = `در سال مالی «${activeFy()?.name || ""}» سند تبدیلی ثبت نشده است`;
  else if (!rows.length) msg = "موردی یافت نشد";
  empty.textContent = msg;
  empty.classList.toggle("hidden", !msg);
  const writable = isFyWritable();
  tbody.innerHTML = rows.map((c) => `
    <tr class="${sales.conv.editId === c.id ? "row-editing" : ""}">
      <td class="num"><strong>#${formatNum(c.conversion_no)}</strong></td>
      <td class="num">${formatDate(c.conversion_date)}</td>
      <td>${escapeHtml(convLinesText(c.inputs))}</td>
      <td>${escapeHtml(convLinesText(c.outputs))}${c.description ? ` <span class="muted">— ${escapeHtml(c.description)}</span>` : ""}</td>
      <td class="num">${c.total_cost ? formatNum(c.total_cost) : "—"}</td>
      <td class="num">${c.journal_entry_no ? `#${formatNum(c.journal_entry_no)}` : "—"}</td>
      <td class="col-actions">
        <div class="actions">
          ${writable ? `<button type="button" class="small" data-conv-edit="${c.id}">باز کردن</button>` : ""}
          ${writable ? `<button type="button" class="small danger" data-conv-delete="${c.id}">حذف</button>` : ""}
        </div>
      </td>
    </tr>`).join("");
  tbody.querySelectorAll("[data-conv-edit]").forEach((btn) => {
    btn.addEventListener("click", () => startEditConversion(btn.dataset.convEdit));
  });
  tbody.querySelectorAll("[data-conv-delete]").forEach((btn) => {
    btn.addEventListener("click", () => deleteConversion(btn.dataset.convDelete));
  });
}

function startEditConversion(id, back = null) {
  const c = sales.conv.list.find((x) => x.id === id);
  if (!c) {
    toast("سند تبدیل در سال مالی فعال یافت نشد", "err");
    return;
  }
  if (!isFyWritable()) {
    toast("سال مالی باز نیست؛ سند تبدیل قابل ویرایش نیست", "err");
    return;
  }
  sales.conv.editId = c.id;
  sales.conv.editNo = c.conversion_no;
  sales.conv.returnTo = back;
  Jalali.setInputFromISO($("convDate"), c.conversion_date);
  $("convDesc").value = c.description || "";
  $("convOutLines").innerHTML = "";
  $("convInLines").innerHTML = "";
  for (const l of c.inputs) addConvLine("out", l);
  for (const l of c.outputs) addConvLine("in", l);
  if (!$("convOutLines").children.length) addConvLine("out");
  if (!$("convInLines").children.length) addConvLine("in");
  syncConvChrome();
  validateConvForm();
  renderConvTable();
  $("convForm").scrollIntoView({ behavior: "smooth", block: "start" });
}

/* Opens a conversion from elsewhere (journal entry view, kardex); back is the report to return to. */
async function openConversion(id, back = null) {
  showPanel("inventory");
  try {
    await Promise.all([loadSalesSettings(), loadProducts()]);
    sales.stock.tab = "convert";
    setStockTab("convert");
    await loadConversions();
  } catch (e) {
    toast(e.message, "err");
    return;
  }
  startEditConversion(id, back);
}

function collectConvLines(dir) {
  return convRows(dir).map((v) => ({
    product_id: v.productId,
    quantity: v.qty,
    quantity2: v.qty2 || 0,
    description: v.description,
  }));
}

async function submitConversion() {
  if (sales.conv.saving) return;
  if (!state.selectedOrgId || !state.selectedFyId) {
    toast("سال مالی فعال را از نوار بالا انتخاب کنید", "err");
    return;
  }
  if (!isFyWritable()) {
    toast("سال مالی فعال باز نیست؛ ثبت سند تبدیل ممکن نیست", "err");
    return;
  }
  const err = convFormError();
  if (err) {
    validateConvForm();
    toast(err, "err");
    return;
  }
  let date;
  try {
    date = Jalali.readInputISO($("convDate"), "سند تبدیل");
  } catch (e) {
    toast(e.message, "err");
    return;
  }
  const payload = {
    fiscal_year_id: state.selectedFyId,
    conversion_date: date,
    description: $("convDesc").value.trim(),
    inputs: collectConvLines("out"),
    outputs: collectConvLines("in"),
  };
  sales.conv.saving = true;
  $("convSaveBtn").disabled = true;
  try {
    const editing = Boolean(sales.conv.editId);
    const back = sales.conv.returnTo;
    const out = editing
      ? await api(`/stock-conversions/${sales.conv.editId}`, { method: "PUT", body: JSON.stringify(payload) })
      : await api(`/organizations/${state.selectedOrgId}/stock-conversions`, { method: "POST", body: JSON.stringify(payload) });
    const entry = out.journal_entry_no ? ` — سند حسابداری #${formatNum(out.journal_entry_no)}` : "";
    toast(`سند تبدیل #${formatNum(out.conversion_no)} ${editing ? "به‌روزرسانی شد" : "ثبت شد"}${entry}`, "ok");
    resetConvForm();
    await Promise.all([loadConversions(), loadSalesStock(), loadJournal()]);
    refreshConvCaptions();
    if (back) {
      await returnToTbReport(true, back);
      return;
    }
    focusField($("convOutLines").querySelector(".inv-product-input"));
  } catch (e) {
    toast(e.message, "err");
  } finally {
    sales.conv.saving = false;
    $("convSaveBtn").disabled = false;
  }
}

function deleteConversion(id) {
  const c = sales.conv.list.find((x) => x.id === id);
  confirmAction({
    title: "حذف سند تبدیل",
    message: `سند تبدیل #${formatNum(c?.conversion_no || "")} و سند حسابداری آن حذف شود؟ این کار برگشت‌پذیر نیست.`,
    okText: "حذف سند تبدیل",
    onConfirm: async () => {
      try {
        await api(`/stock-conversions/${id}`, { method: "DELETE" });
        toast("سند تبدیل و سند حسابداری آن حذف شد", "ok");
        if (sales.conv.editId === id) resetConvForm();
        await Promise.all([loadConversions(), loadSalesStock(), loadJournal()]);
      } catch (e) { toast(e.message, "err"); }
    },
  });
}

/* ——— Wiring ——— */

function anyModalOpen() {
  return ["confirmModal", "codeEditModal", "typesModal", "tbModal", "jeViewModal"].some((id) => !$(id)?.classList.contains("hidden"));
}

function comboOpenIn(el) {
  return [...el.querySelectorAll(".acc-suggest")].some((s) => !s.classList.contains("hidden"));
}

/* Capture phase, so an open dialog is still visible here before app.js's handler closes it. */
function salesKeydown(e) {
  if (state.panel !== "sales" && state.panel !== "inventory") return;
  if (anyModalOpen()) return;
  const tag = (e.target && e.target.tagName) || "";
  const typing = tag === "INPUT" || tag === "TEXTAREA" || tag === "SELECT";
  if (state.panel === "inventory") {
    if (sales.stock.tab === "products") {
      if (e.key === "Escape") {
        if (comboOpenIn($("prodForm"))) return;
        closeAllAccSuggest();
        resetProdForm();
      } else if ((e.ctrlKey || e.metaKey) && e.key === "Enter") {
        e.preventDefault();
        submitProduct();
      } else if (e.key === "/" && !typing) {
        e.preventDefault();
        $("prodSearch").focus();
      }
      return;
    }
    if (sales.stock.tab === "convert") {
      if (e.key === "Escape") {
        if (comboOpenIn($("convForm")) || document.querySelector(".jalali-picker")) return;
        closeAllAccSuggest();
        resetConvForm();
      } else if ((e.ctrlKey || e.metaKey) && e.key === "Enter") {
        e.preventDefault();
        submitConversion();
      } else if (e.key === "/" && !typing) {
        e.preventDefault();
        $("convSearch").focus();
      }
      return;
    }
    if (e.key === "/" && !typing) {
      e.preventDefault();
      $("stockSearch").focus();
    } else if (e.key === "Backspace" && !typing && sales.stock.productId) {
      e.preventDefault();
      closeKardex();
    }
    return;
  }
  if (!isDocTab()) return;
  if (e.key === "Escape") {
    if (comboOpenIn($("invForm")) || document.querySelector(".jalali-picker")) return;
    closeAllAccSuggest();
    resetInvForm();
  } else if ((e.ctrlKey || e.metaKey) && e.key === "Enter") {
    e.preventDefault();
    submitInvoice();
  } else if ((e.ctrlKey || e.metaKey) && !e.shiftKey && !e.altKey && e.code === "KeyL") {
    e.preventDefault();
    focusField(addInvLine()?.querySelector(".inv-product-input"));
  } else if (e.key === "/" && !typing && !e.ctrlKey) {
    e.preventDefault();
    $("invSearch").focus();
    $("invSearch").select();
  }
}

function initInvoiceForm() {
  document.querySelectorAll("[data-sales-tab]").forEach((btn) => {
    btn.addEventListener("click", () => setSalesTab(btn.dataset.salesTab));
  });
  bindLineCombo($("invParty"), {
    idKey: "tafziliId",
    byId: tafziliById,
    filter: (q) => filterTafziliQuery(q, partyOptions(), partyLedger()),
    find: (q) => findTafziliByQuery(q, partyOptions(), partyLedger()),
    itemHtml: (t) => `<strong>${codeHtml(tafCode(t, partyLedger()))}</strong> <span>${escapeHtml(t.name)}</span>`,
    emptyMsg: () => (partyLedger()
      ? `${invPartyLabel[invKind()]}ی یافت نشد`
      : `معین ${invKind() === "sale" ? "مشتریان" : "تأمین‌کنندگان"} در تنظیمات مشخص نشده است`),
    set: (input, t) => setInvParty(t),
    validate: validateInvForm,
    next: () => focusField($("invLines").querySelector(".inv-product-input")),
  });
  $("invDate").addEventListener("change", () => validateInvForm());
  onEnter($("invDate"), () => focusField($("invParty")));
  onEnter($("invDesc"), () => focusField($("invLines").querySelector(".inv-product-input")));
  $("invAddLineBtn").addEventListener("click", () => focusField(addInvLine()?.querySelector(".inv-product-input")));
  $("invResetBtn").addEventListener("click", () => resetInvForm());
  $("invSaveBtn").addEventListener("click", () => submitInvoice());
  $("invBackToReport").addEventListener("click", () => {
    const back = sales.returnTo;
    resetInvForm();
    returnToTbReport(false, back);
  });
  $("invDiscValue").addEventListener("input", () => {
    if ($("invDiscKind").dataset.kind === "amount") regroupAmountInput($("invDiscValue"));
    updateInvTotals();
  });
  $("invDiscKind").addEventListener("click", () => {
    toggleDiscKind($("invDiscKind"), $("invDiscValue"));
    updateInvTotals();
  });
  $("invTaxRate").addEventListener("input", () => {
    sales.taxTouched = true;
    updateInvTotals();
  });
  $("invSearch").addEventListener("input", (e) => {
    sales.search = e.target.value;
    renderInvTable();
  });
  $("invPrintListBtn").addEventListener("click", () => printInvoiceList());
  $("invExcelBtn").addEventListener("click", () => exportInvoicesExcel());
}

function initSettingsForm() {
  for (const f of settingFields) $(f.sel).addEventListener("change", syncSettingsPreview);
  for (const f of prefixFields) $(f.input).addEventListener("input", syncSettingsPreview);
  $("setCogsEnabled").addEventListener("change", syncSettingsPreview);
  $("setTaxRate").addEventListener("input", syncSettingsPreview);
  document.querySelectorAll('input[name="setCostMethod"]').forEach((r) => r.addEventListener("change", syncSettingsPreview));
  document.querySelectorAll('input[name="setUnitsCount"]').forEach((r) => r.addEventListener("change", syncSettingsPreview));
  $("setUnitAddBtn").addEventListener("click", () => addUnit());
  onEnter($("setUnitName"), () => addUnit());
  $("setSaveBtn").addEventListener("click", () => saveSalesSettings());
}

function initWarehouse() {
  document.querySelectorAll("[data-stock-tab]").forEach((btn) => {
    btn.addEventListener("click", () => setStockTab(btn.dataset.stockTab));
  });
  $("stockRunBtn").addEventListener("click", () => runStock());
  $("stockBackBtn").addEventListener("click", () => closeKardex());
  $("stockSearch").addEventListener("input", (e) => {
    sales.stock.search = e.target.value;
    if (!sales.stock.productId) renderStockList();
  });
  $("stockHideEmpty").addEventListener("change", (e) => {
    sales.stock.hideEmpty = e.target.checked;
    if (!sales.stock.productId) renderStockList();
  });
  document.querySelectorAll("[data-stock-preset]").forEach((btn) => {
    btn.addEventListener("click", () => stockApplyPreset(btn.dataset.stockPreset));
  });
  ["stockFrom", "stockTo"].forEach((id) => onEnter($(id), () => runStock()));
  $("stockPrintBtn").addEventListener("click", () => printStock());
  $("stockExcelBtn").addEventListener("click", () => exportStockExcel());

  bindLineCombo($("prodTaf"), {
    idKey: "tafziliId",
    byId: tafziliById,
    filter: (q) => filterTafziliQuery(q, prodTafOptions(), prodLedger()),
    find: (q) => findTafziliByQuery(q, prodTafOptions(), prodLedger()),
    itemHtml: (t) => `<strong>${codeHtml(tafCode(t, prodLedger()))}</strong> <span>${escapeHtml(t.name)}</span>`,
    emptyMsg: () => (prodLedger() ? "تفصیلی مجازی روی این معین یافت نشد" : "ابتدا معین موجودی را مشخص کنید"),
    set: (input, t) => setProdTaf(t),
    validate: syncProdLink,
    next: () => focusField($("prodDesc")),
  });
  onEnter($("prodCode"), () => focusField($("prodName")));
  onEnter($("prodName"), () => focusField($("prodUnit")));
  const visible = (id) => !$(id).classList.contains("hidden");
  onEnter($("prodUnit"), () => focusField(visible("prodUnit2Field") ? $("prodUnit2") : $("prodGroup")));
  onEnter($("prodUnit2"), () => focusField(visible("prodRatioField") ? $("prodRatio") : $("prodGroup")));
  onEnter($("prodRatio"), () => focusField($("prodGroup")));
  onEnter($("prodGroup"), () => focusField($("prodDesc")));
  onEnter($("prodDesc"), () => submitProduct());
  ["prodUnit", "prodUnit2"].forEach((id) => $(id).addEventListener("change", () => syncProdUnitFields()));
  $("prodRatio").addEventListener("blur", () => {
    const v = parseDecimal($("prodRatio").value);
    if (v > 0) $("prodRatio").value = formatNum(v);
  });
  ["prodCode", "prodName"].forEach((id) => $(id).addEventListener("input", syncProdLink));
  ["prodAccount", "prodTafMode"].forEach((id) => $(id).addEventListener("change", () => {
    syncProdLink();
    if (id === "prodTafMode" && $("prodTafMode").value === "existing") focusField($("prodTaf"));
  }));
  $("prodResetBtn").addEventListener("click", () => resetProdForm());
  $("shopKeyCreateBtn")?.addEventListener("click", () => createShopKey());
  $("shopKeyCopyBtn")?.addEventListener("click", () => copyShopKey());
  $("shopKeyBody")?.addEventListener("click", (e) => {
    const btn = e.target.closest("[data-shop-revoke]");
    if (!btn) return;
    revokeShopKey(btn.dataset.shopRevoke);
  });
  $("prodSaveBtn").addEventListener("click", () => submitProduct());
  $("prodSearch").addEventListener("input", (e) => {
    sales.prod.search = e.target.value;
    renderProducts();
  });
  $("prodExcelBtn").addEventListener("click", () => exportProductsExcel());

  document.querySelectorAll("[data-conv-add]").forEach((btn) => {
    btn.addEventListener("click", () => focusField(addConvLine(btn.dataset.convAdd)?.querySelector(".inv-product-input")));
  });
  $("convDate").addEventListener("change", () => validateConvForm());
  onEnter($("convDate"), () => focusField($("convDesc")));
  onEnter($("convDesc"), () => focusField($("convOutLines").querySelector(".inv-product-input")));
  $("convResetBtn").addEventListener("click", () => resetConvForm());
  $("convSaveBtn").addEventListener("click", () => submitConversion());
  $("convBackToReport").addEventListener("click", () => {
    const back = sales.conv.returnTo;
    resetConvForm();
    returnToTbReport(false, back);
  });
  $("convSearch").addEventListener("input", (e) => {
    sales.conv.search = e.target.value;
    renderConvTable();
  });
}

function initSales() {
  window.addEventListener("keydown", salesKeydown, true);
  initInvoiceForm();
  initSettingsForm();
  initWarehouse();
  fillUnitSelects();
  resetInvForm();
  resetProdForm();
  resetConvForm();
}

async function loadShopKeys() {
  const body = $("shopKeyBody");
  if (!body || !state.selectedOrgId) return;
  const rows = await api(`/organizations/${state.selectedOrgId}/integration-keys`);
  const empty = $("shopKeyEmpty");
  const list = rows || [];
  empty.textContent = list.length ? "" : "هنوز کلیدی ساخته نشده است";
  empty.classList.toggle("hidden", list.length > 0);
  body.innerHTML = list.map((k) => {
    const used = k.last_used_at ? escapeHtml(k.last_used_at.replace("T", " ").slice(0, 16)) : "—";
    const dead = Boolean(k.revoked_at);
    return `<tr>
      <td>${escapeHtml(k.name)}</td>
      <td dir="ltr">${escapeHtml(k.key_prefix)}</td>
      <td dir="ltr">${used}</td>
      <td>${dead ? '<span class="badge status-closed">لغوشده</span>' : '<span class="badge status-open">فعال</span>'}</td>
      <td class="col-actions">${dead ? "" : `<button type="button" class="small danger" data-shop-revoke="${k.id}">لغو</button>`}</td>
    </tr>`;
  }).join("");
}

async function createShopKey() {
  if (!state.selectedOrgId) return;
  const name = $("shopKeyName").value.trim();
  if (!name) {
    toast("نام کلید را وارد کنید", "err");
    return;
  }
  try {
    const created = await api(`/organizations/${state.selectedOrgId}/integration-keys`, {
      method: "POST",
      body: JSON.stringify({ name, source: "shop" }),
    });
    $("shopKeyName").value = "";
    $("shopKeySecret").value = created.key || "";
    $("shopKeyReveal").classList.remove("hidden");
    toast("کلید ساخته شد؛ همین حالا کپی‌اش کنید", "ok");
    await loadShopKeys();
  } catch (e) {
    toast(e.message, "err");
  }
}

async function copyShopKey() {
  const value = $("shopKeySecret").value;
  if (!value) return;
  try {
    await navigator.clipboard.writeText(value);
    toast("کلید کپی شد", "ok");
  } catch {
    $("shopKeySecret").select();
    toast("کپی خودکار ممکن نشد؛ کلید را انتخاب کنید", "err");
  }
}

async function revokeShopKey(id) {
  if (!id || !confirm("این کلید دیگر نتواند به فروشگاه وصل شود؟")) return;
  try {
    await api(`/integration-keys/${id}`, { method: "DELETE" });
    toast("کلید لغو شد", "ok");
    await loadShopKeys();
  } catch (e) {
    toast(e.message, "err");
  }
}
