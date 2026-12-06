# AventERP — Roadmap

هسته مالی یک ERP ماژولار. فعلاً فقط Core مالی؛ Pluginهای تخصصی بعداً.

## اصول

1. اول درست، بعد کامل
2. اول هسته، بعد امکانات
3. قابلیت بعدی فقط بعد از پایدار شدن قبلی
4. منطق صنفی وارد Accounting Core نمی‌شود
5. هر تصمیم معماری دلیل دارد
6. توسعه مرحله‌ای، بدون پراکندگی

## Stack

| لایه | انتخاب |
|------|--------|
| Backend | Go |
| HTTP | chi |
| DB | PostgreSQL + sqlc |
| Auth | JWT |
| Migration | golang-migrate |
| Architecture | Modular Monolith |

Redis و MinIO فقط در صورت نیاز واقعی. Microservice فعلاً ممنوع.

## معماری کلان

```text
                 AventERP
                    |
              Modular Monolith
                    |
     ┌──────────────┼──────────────┐
     │              │              │
  Identity    Organization    Accounting
     │              │              │
     └──────────────┼──────────────┘
                    |
               PostgreSQL
```

## فازها

| # | سند | هدف کوتاه |
|---|-----|-----------|
| 1 | [phase-01](./phases/phase-01-identity-organization.md) | کاربر، سازمان، نقش، سال مالی |
| 2 | [phase-02](./phases/phase-02-chart-of-accounts.md) | کدینگ حساب‌ها |
| 3 | [phase-03](./phases/phase-03-journal.md) | سند حسابداری |
| 4 | [phase-04](./phases/phase-04-ledger-posting.md) | گردش و مانده حساب |
| 5 | [phase-05](./phases/phase-05-financial-reports.md) | صورت‌های مالی |
| 6 | [phase-06](./phases/phase-06-treasury.md) | ~~صندوق/بانک~~ — حذف‌شده |
| 7 | [phase-07](./phases/phase-07-validation.md) | تست واقعی با حسابدار |
| 8 | [phase-08](./phases/phase-08-plugin-gold.md) | معماری Plugin + طلا/نقره/مس |

وضعیت لحظه‌ای: [`STATUS.md`](./STATUS.md)

## معیار عبور فاز

فاز تمام است وقتی:

1. معماری مشخص باشد
2. Domain Rules مشخص باشند
3. Database Design تأیید شده باشد
4. Implementation کامل باشد
5. Unit Test نوشته شده باشد
6. Integration Test نوشته شده باشد
7. Manual Test انجام شده باشد
8. در بخش‌های مالی، حسابدار تأیید کرده باشد
9. Documentation به‌روز باشد

## روش کار هر فاز

1. Understand → 2. Domain → 3. Architecture → 4. Database → 5. API → 6. Taskها → 7. Coding → 8. Testing → 9. Review → 10. Completion
