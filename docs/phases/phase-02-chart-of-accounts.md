# Phase 2 — Chart of Accounts

| فیلد | مقدار |
|------|--------|
| وضعیت | ✅ پیاده‌سازی‌شده |
| هدف | ساخت و مدیریت کدینگ حسابداری سازمان (کدینگ شناور) |
| وابستگی | Identity + Organization + Fiscal Year (فاز ۱) |
| بعدی | Phase 3 فقط بعد از تکمیل Acceptance |

## خروجی

حسابدار (owner/admin) می‌تواند درخت کل/معین، تفصیلی‌های زیرمجموعه معین و کدینگ شناور را بسازد، ببیند و نام/وضعیت فعال را ویرایش کند. اعضا فقط مشاهده می‌کنند.

در UI چهار زبانه تعریف کدینگ وجود دارد:

| زبانه | ساخت |
|-------|------|
| کل | حساب `group` |
| معین | حساب `ledger` زیر یک کل + انتخاب `tafzili_mode` |
| تفصیلی | `tafzili` با `account_id` زیر یک معین `nested` |
| شناور | `tafzili` بدون `account_id` (قابل استفاده روی معین‌های `floating`) |

## مفاهیم

| مفهوم | مقدار |
|--------|--------|
| Account Type | `asset` / `liability` / `equity` / `revenue` / `expense` / `memorandum` |
| Level | `group` (کل) · `ledger` (معین) |
| Parent | ریشه بدون parent؛ معین فرزند کل |
| تفصیلی | جدول `tafzili`؛ شناور (`account_id` خالی، کاتالوگ مشترک سازمان) یا زیرمجموعه یک معین (`account_id` = آن معین) |
| نوع تفصیلی معین | `tafzili_mode`: `floating` (پیش‌فرض) یا `nested` |
| Scope | per-Organization (نه per Fiscal Year) |
| Postable | فقط `ledger` → `is_postable=true` |

## نمونه

```text
حساب‌ها:
1000 دارایی (group/asset)
 ├── 1100 صندوق (ledger, postable)
 └── 1200 بانک (ledger, postable)

تفصیلی شناور (قابل استفاده روی هر معین شناور):
1101 صندوق اصلی
P-1 شخص الف

معین زیرمجموعه:
2200 تأمین‌کنندگان (ledger, tafzili_mode=nested)
 └── 001 تأمین‌کننده الف (فقط روی 2200 سند می‌خورد)
```

## قوانین دامنه

- ریشه فقط `group` و بدون `parent_id`
- فرزند: فقط `group → ledger` با همان `account_type` و همان سازمان
- `code` حساب کل یکتا در هر سازمان؛ کد معین زیر همان کل یکتاست (مقایسه روی بخش بعد از کد کل: `01` و `10001` زیر کل `100` یکی‌اند)
- کد تفصیلی شناور در سازمان یکتاست؛ کد تفصیلی زیرمجموعه زیر همان معین یکتاست
- هر معین `tafzili_mode` دارد:
  - `floating`: روی سطر سند فقط تفصیلی شناور می‌پذیرد
  - `nested`: روی سطر سند فقط تفصیلی‌های زیرمجموعه خودش را می‌پذیرد
- تفصیلی زیرمجموعه فقط زیر معین فعال با `tafzili_mode=nested` ساخته می‌شود
- تغییر `tafzili_mode` فقط وقتی مجاز است که معین تفصیلی زیرمجموعه نداشته باشد و با تفصیلی سند نخورده باشد
- معین دارای تفصیلی زیرمجموعه قابل حذف نیست
- بعد از ایجاد، `code` / `type` / `level` / `parent_id` حساب تغییر نمی‌کنند
- ویرایش مجاز: `name`، `is_active` و (با شرط بالا) `tafzili_mode`
- غیرفعال‌سازی کل با فرزند فعال ممنوع است
- فقط owner/admin ایجاد و ویرایش می‌کنند؛ همه اعضا لیست/جزئیات می‌بینند

## API

| Method | Path | Auth | نقش |
|--------|------|------|-----|
| POST | `/api/v1/organizations/{orgID}/accounts` | بله | admin |
| GET | `/api/v1/organizations/{orgID}/accounts` | بله | member |
| GET | `/api/v1/accounts/{id}` | بله | member |
| PATCH | `/api/v1/accounts/{id}` | بله | admin |
| POST | `/api/v1/organizations/{orgID}/tafzili` | بله | admin |
| GET | `/api/v1/organizations/{orgID}/tafzili` | بله | member |
| GET | `/api/v1/tafzili/{id}` | بله | member |
| PATCH | `/api/v1/tafzili/{id}` | بله | admin |
| DELETE | `/api/v1/tafzili/{id}` | بله | admin |

### Create account body

```json
{
  "code": "1100",
  "name": "صندوق",
  "account_type": "asset",
  "level": "ledger",
  "parent_id": "<group-uuid>",
  "tafzili_mode": "floating"
}
```

### Create tafzili body

```json
{ "code": "P-1", "name": "شخص الف" }
{ "code": "001", "name": "تأمین‌کننده الف", "account_id": "<nested-ledger-uuid>" }
```

## Database

جدول `accounts` — migrations `000004` + `000010` + `000011` + `000013` + `000015`.
جدول `tafzili` — migrations `000011_floating_tafzili` + `000015_ledger_tafzili_mode`.

## اجرا

```bash
make migrate-up
make sqlc
make run
go test ./internal/modules/...
```

## ممنوع

Journal Entry · Posting · Reports · Treasury · Pluginهای صنفی · تغییر parent بعد از ایجاد · seed پیش‌فرض

## Acceptance Criteria

- [x] ایجاد / ویرایش / مشاهده حساب‌های کل و معین
- [x] کاتالوگ تفصیلی شناور مستقل از معین
- [x] انتخاب نوع تفصیلی برای هر معین (شناور / زیرمجموعه)
- [x] سلسله‌مراتب Parent/Child (کل → معین) درست کار می‌کند
- [x] حساب‌ها به Organization محدودند
- [x] Unit Test دامنه نوشته شده
- [x] Documentation به‌روز است
- [ ] Integration Test کامل (اختیاری بعدی)
