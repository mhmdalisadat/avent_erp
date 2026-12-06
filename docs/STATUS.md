# وضعیت پروژه

| مورد | مقدار |
|------|--------|
| محصول | AventERP |
| معماری | Modular Monolith |
| فاز فعلی | **Phase 7 — Validation** |
| وضعیت فاز | ✅ اتوماسیون کامل · ⏳ تأیید حسابدار |
| گام فعلی | تکمیل `docs/validation/SIGN_OFF.md` توسط حسابدار |

## پیشرفت فازها

| فاز | عنوان | وضعیت |
|-----|--------|--------|
| 1 | Identity & Organization | ✅ انجام‌شده |
| 2 | Chart of Accounts | ✅ انجام‌شده |
| 3 | Journal & Transactions | ✅ انجام‌شده |
| 4 | Ledger & Posting | ✅ انجام‌شده |
| 5 | Financial Reports | ✅ انجام‌شده |
| 6 | Treasury | ❌ حذف‌شده |
| 7 | Validation & Real-World Testing | 🔄 جاری (اتوماسیون پاس) |
| 8 | Plugin + Gold/Silver/Copper | ⏳ قفل |

## یادداشت

ماژول خزانه از محصول حذف شد. دریافت/پرداخت/انتقال از طریق Journal پوشش داده می‌شود. برای پاک‌سازی جداول: `make migrate-up` (شامل `000007_drop_treasury`).

اتصال فروشگاه (کلید API، نگاشت شناسه خارجی، فاکتور سفارش و کالای خدماتی) در [`integrations-shop.md`](./integrations-shop.md) است.

## اجرای اعتبارسنجی

```bash
make test-validation-docker
```

جزئیات هر فاز: [`phases/`](./phases/)
