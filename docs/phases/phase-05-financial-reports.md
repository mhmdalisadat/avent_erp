# Phase 5 — Financial Reports

| فیلد | مقدار |
|------|--------|
| وضعیت | ✅ پیاده‌سازی‌شده |
| هدف | تبدیل داده حسابداری به صورت‌های مالی |
| وابستگی | Ledger / Posting (فاز ۴) |
| بعدی | Phase 6 فقط بعد از تکمیل Acceptance |

## خروجی

حسابدار می‌تواند پنج گزارش مالی را بر اساس Organization و Fiscal Year ببیند: دفتر روزنامه، دفتر کل، تراز آزمایشی، سود و زیان، ترازنامه.

## اصل مهم

> منبع حقیقت مالی، Journal Entries است (همان فاز ۴).

گزارش‌ها از خطوط اسناد با وضعیت `posted` محاسبه می‌شوند. مانده جدا ذخیره **نمی‌شود**. Migration جدید نیست.

## اتصال به فازهای قبلی

| فاز | نقش |
|-----|-----|
| 1 Org | JWT + عضویت برای مشاهده |
| 1 Fiscal Year | محدوده گزارش |
| 2 Accounts | فقط حساب‌های postable؛ تفکیک نوع |
| 3 Journal | منبع حرکات |
| 4 Ledger | Opening / Period / Closing |

## گزارش‌ها

| گزارش | محتوا |
|--------|--------|
| دفتر روزنامه | اسناد Posted با سطرها، به ترتیب تاریخ |
| دفتر کل | Opening / Period / Closing هر حساب postable |
| تراز آزمایشی | یک ردیف برای هر معین/تفصیلی: کد کامل، نام و کد کل، نام و کد معین، نام و کد تفصیلی/شناور، گردش بدهکار/بستانکار (سال‌های قبل + این سال)، مانده بدهکار/بستانکار + جمع‌ها و `is_balanced`؛ ردیف بدون گردش نمایش داده نمی‌شود |
| سود و زیان | درآمد − هزینه دوره = سود خالص |
| ترازنامه | دارایی = بدهی + سرمایه + سود دوره |

## قواعد

```text
دارایی = بدهی + سرمایه + سود دوره
سود = درآمد - هزینه   (گردش دوره)
```

مبالغ به ریال (`int64`). Draft در گزارش نیست.

## API

| Method | Path | نقش |
|--------|------|-----|
| GET | `/api/v1/organizations/{orgID}/reports/journal-book?fiscal_year_id=` | member |
| GET | `/api/v1/organizations/{orgID}/reports/general-ledger?fiscal_year_id=` | member |
| GET | `/api/v1/organizations/{orgID}/reports/trial-balance?fiscal_year_id=` | member |
| GET | `/api/v1/organizations/{orgID}/reports/income-statement?fiscal_year_id=` | member |
| GET | `/api/v1/organizations/{orgID}/reports/balance-sheet?fiscal_year_id=` | member |

## بدون Migration جدید

کوئری sqlc روی جداول فاز ۳ (+ join به `accounts`).

## اجرا

```bash
make sqlc
make run
go test ./internal/modules/...
```

## ممنوع

Treasury · Plugin · ذخیره مانده مستقل · float برای مبلغ

## Acceptance Criteria

- [x] هر ۵ گزارش خروجی می‌دهند
- [x] تراز آزمایشی متوازن است (وقتی اسناد متوازن‌اند)
- [x] فیلتر بر اساس Organization / Fiscal Year
- [x] Unit Test دامنه
- [x] Documentation به‌روز
- [x] UI ساده
- [ ] Integration Test کامل (اختیاری بعدی)
