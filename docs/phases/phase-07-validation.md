# Phase 7 — Accounting Validation & Real-World Testing

| فیلد | مقدار |
|------|--------|
| وضعیت | ✅ اتوماسیون · ⏳ تأیید حسابدار |
| هدف | تأیید هسته مالی با سناریوی واقعی |
| وابستگی | Core مالی تا Reports (فاز ۵) |
| بعدی | Phase 8 فقط بعد از تأیید حسابدار |

## مسیر

```text
Input → Business Rule → Journal → Posting → Ledger → Report
```

## سناریوها

جزئیات: [`../validation/SCENARIOS.md`](../validation/SCENARIOS.md)  
امضا: [`../validation/SIGN_OFF.md`](../validation/SIGN_OFF.md)

## اجرا

```bash
make test-validation-docker
```

## Acceptance Criteria

- [x] سناریوها مستند شده‌اند
- [x] Integration test مسیر کامل (بدون ماژول Treasury)
- [x] `make test-validation`
- [ ] تأیید کتبی حسابدار
