# Phase 4 — Ledger & Posting Engine

| فیلد | مقدار |
|------|--------|
| وضعیت | ✅ انجام‌شده |
| هدف | گردش و مانده حساب از اسناد Posted |
| وابستگی | Journal Entries (فاز ۳) |
| بعدی | Phase 5 |

## خروجی

سیستم گردش هر حساب را در یک سال مالی محاسبه می‌کند و Opening / Period / Closing را برمی‌گرداند.

## اصل مهم

> منبع حقیقت مالی، Journal Entries است.

مانده به‌صورت جدول جدا ذخیره **نمی‌شود**؛ از خطوط اسناد با وضعیت `posted` محاسبه می‌شود.

- `draft` در گردش نیست
- سند حذف‌شده از گردش خارج می‌شود

## اتصال به فازهای قبلی

| فاز | نقش |
|-----|-----|
| 1 Org | JWT + عضویت برای مشاهده |
| 1 Fiscal Year | محدوده Opening (قبل از start_date) و Period (همان FY) |
| 2 Accounts | فقط حساب‌های postable در خلاصه |
| 3 Journal | منبع حرکات |

## مفاهیم

- Account Ledger (گردش حساب)
- Opening / Period / Closing Balance
- Net balance: بدهکار / بستانکار / صفر

## API

| Method | Path | نقش |
|--------|------|-----|
| GET | `/api/v1/organizations/{orgID}/ledger/summary?fiscal_year_id=` | member |
| GET | `/api/v1/organizations/{orgID}/ledger/accounts/{accountID}?fiscal_year_id=&tafzili_id=` | member — `tafzili_id` اختیاری: شناسه تفصیلی/شناور یا `none` برای سطرهای بدون تفصیلی |
| GET | `/api/v1/organizations/{orgID}/ledger/tafzili/{tafziliID}?fiscal_year_id=` | member — گردش یک تفصیلی/شناور در همه معین‌ها |

### Summary item

```json
{
  "account_id": "...",
  "code": "1101",
  "name": "صندوق",
  "account_type": "asset",
  "opening_debit": 0,
  "opening_credit": 0,
  "period_debit": 10000000,
  "period_credit": 0,
  "closing_debit": 10000000,
  "closing_credit": 0,
  "balance": 10000000,
  "balance_side": "debit"
}
```

### Account ledger

شامل Opening، حرکات دوره (با running balance)، و Closing.

## بدون Migration جدید

فقط کوئری‌های sqlc روی جداول فاز ۳.

## ممنوع

صورت‌های مالی کامل · Treasury · Plugin · ذخیره مانده مستقل

## Acceptance Criteria

- [x] گردش حساب از خطوط Posted محاسبه می‌شود
- [x] Opening / Closing برای دوره مالی
- [x] Unit Test دامنه
- [x] Documentation به‌روز
- [x] UI ساده
- [ ] Integration Test کامل (اختیاری بعدی)
