# Phase 8 — Plugin Architecture + Gold/Silver/Copper

| فیلد | مقدار |
|------|--------|
| وضعیت | ⏳ قفل (بعد از Phase 7) |
| هدف | معماری Plugin روی Core پایدار + اولین Plugin |
| وابستگی | تأیید حسابدار روی Core |

## چه مشکلی را حل می‌کند؟

منطق صنفی نباید داخل Accounting Core برود. Plugin از Core استفاده می‌کند و آن را خراب نمی‌کند.

## Core (ثابت)

```text
Identity · Organization · Accounting · Treasury · Reporting
```

## اولین Plugin

**Gold & Silver & Copper**

```text
Gold Sale → Gold Plugin → Accounting Transaction → Journal
```

## قوانین

- Plugin Accounting Core را تغییر/خراب نمی‌کند
- Plugin فقط از API/سرویس‌های Core استفاده می‌کند
- هیچ منطق وزن/عیار/اجرت قبل از این فاز ساخته نمی‌شود

## دامنه Gold (فقط در این فاز)

- وزن، عیار، اجرت، سنگ
- آبشده، مصنوعات
- خرید طلا از مشتری / فروش طلا
- قیمت روز / ارزش‌گذاری

## خروجی پایان فاز

یک Plugin طلا/نقره/مس که تراکنش صنفی را به Journal Core تبدیل می‌کند.

## Acceptance Criteria (پیشنویس)

- [ ] قرارداد Plugin مشخص است
- [ ] حداقل یک جریان فروش/خرید طلا به Journal وصل می‌شود
- [ ] Core بدون تغییر منطق صنفی باقی می‌ماند
- [ ] تست‌ها و Doc کامل‌اند

> جزئیات Domain / DB / API در شروع همین فاز نوشته می‌شود.
