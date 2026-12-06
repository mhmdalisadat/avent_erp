# Phase 3 — Journal & Accounting Transactions

| فیلد | مقدار |
|------|--------|
| وضعیت | ✅ پیاده‌سازی‌شده |
| هدف | ثبت سند حسابداری متوازن (Draft → Post؛ اصلاح با ویرایش یا حذف) |
| وابستگی | Organization + Fiscal Year (باز) + حساب‌های postable |
| بعدی | Phase 4 فقط بعد از تکمیل Acceptance |

## خروجی

حسابدار می‌تواند سند بسازد، سند ثبت‌شده را ویرایش کند، و در صورت نیاز حذف کند.

## اتصال به فازهای قبلی

| فاز | وابستگی |
|-----|---------|
| 1 Org/Auth | JWT؛ فقط owner/admin ثبت، Post و حذف |
| 1 Fiscal Year | سند روی FY با وضعیت `open`؛ تاریخ داخل بازه |
| 2 Accounts | هر سطر حساب معین `is_postable` و `is_active`؛ تفصیلی شناور اختیاری |

## مفاهیم

- Journal Entry / Journal Line
- Debit / Credit (مبلغ به ریال، `int64`)
- Status: `draft` → `posted`

## قانون اصلی

```text
Total Debit = Total Credit  (هر دو > 0، حداقل ۲ سطر)
```

هر سطر یا فقط بدهکار یا فقط بستانکار است.

## قوانین دامنه

- سطر سند: معین الزامی + تفصیلی اختیاری (`tafzili_id`)؛ تفصیلی باید با نوع تفصیلی معین سازگار باشد (معین شناور ← تفصیلی شناور، معین زیرمجموعه ← تفصیلی زیرمجموعه همان معین)، وگرنه `TAFZILI_NOT_ALLOWED`
- `entry_no` یکتا در هر `(organization, fiscal_year)`
- Draft و Posted قابل ویرایش کامل (جایگزینی خطوط)
- Draft و Posted قابل حذف‌اند، به شرط باز بودن سال مالی و قرار داشتن تاریخ سند در بازه آن؛ سطرها با سند حذف می‌شوند
- با حذف سند، شماره آن آزاد نمی‌شود مگر آخرین سند باشد (شماره بعدی = بیشترین شماره + ۱)
- منطق برگشت (Reverse) حذف شد — migration `000014_drop_journal_reverse` اسناد `reversed` قبلی را `posted` می‌کند
- عملیات Create/Update در یک تراکنش DB

## API

| Method | Path | نقش |
|--------|------|-----|
| POST | `/api/v1/organizations/{orgID}/journal-entries` | admin |
| GET | `/api/v1/organizations/{orgID}/journal-entries?fiscal_year_id=` | member |
| GET | `/api/v1/journal-entries/{id}` | member |
| PUT | `/api/v1/journal-entries/{id}` | admin (draft یا posted) |
| DELETE | `/api/v1/journal-entries/{id}` | admin (draft یا posted؛ FY باز) |
| POST | `/api/v1/journal-entries/{id}/post` | admin |

### Create / Update body

```json
{
  "fiscal_year_id": "...",
  "entry_date": "2026-04-01",
  "description": "فروش نقدی",
  "lines": [
    { "account_id": "<ledger-uuid>", "tafzili_id": "<optional>", "debit": 10000000, "credit": 0, "description": "" },
    { "account_id": "<ledger-uuid>", "debit": 0, "credit": 10000000, "description": "" }
  ]
}
```

در Update فیلد `fiscal_year_id` تغییر نمی‌کند (همان FY سند).

## Database

جداول `journal_entries` و `journal_lines` — migration `000005_phase3_journal`.

## اجرا

```bash
make migrate-up
make sqlc
make run
go test ./internal/modules/...
```

## ممنوع

Ledger Engine · صورت‌های مالی · Treasury · Plugin · float برای مبلغ

## Acceptance Criteria

- [x] ایجاد سند Draft با چند سطر
- [x] رد سند نامتوازن
- [x] Post سند
- [x] ویرایش سند Posted
- [x] حذف سند (Draft و Posted)
- [x] Unit Test دامنه
- [x] Documentation به‌روز
- [ ] Integration Test کامل (اختیاری بعدی)
