# Phase 1 — Identity & Organization

| فیلد | مقدار |
|------|--------|
| وضعیت | ✅ پیاده‌سازی‌شده · آماده تأیید |
| هدف | پایه سیستم: چه کسی، برای چه سازمان، با چه نقش، در چه سال مالی |
| بعدی | Phase 2 فقط بعد از تکمیل Acceptance |

## خروجی

User می‌تواند Register/Login کند، Organization بسازد (با role=owner)، عضو اضافه کند، Fiscal Year بسازد و Open/Close کند.

## API

| Method | Path | Auth |
|--------|------|------|
| POST | `/api/v1/auth/register` | خیر |
| POST | `/api/v1/auth/login` | خیر |
| GET | `/api/v1/auth/me` | بله |
| POST | `/api/v1/organizations` | بله |
| GET | `/api/v1/organizations` | بله |
| GET | `/api/v1/organizations/{id}` | بله |
| PATCH | `/api/v1/organizations/{id}` | بله (owner/admin) |
| POST | `/api/v1/organizations/{id}/members` | بله |
| GET | `/api/v1/organizations/{id}/members` | بله |
| POST | `/api/v1/organizations/{orgID}/fiscal-years` | بله |
| GET | `/api/v1/organizations/{orgID}/fiscal-years` | بله |
| GET | `/api/v1/fiscal-years/{id}` | بله |
| POST | `/api/v1/fiscal-years/{id}/open` | بله |
| POST | `/api/v1/fiscal-years/{id}/close` | بله |

## قوانین

- هر Organization یک «شرکت» مستقل است (مثلاً فروشگاه اونت، فروشگاه علی)؛ داده‌های مالی بین شرکت‌ها جداست
- Role روی Membership: `owner` / `admin` / `member`
- سازنده Organization = Membership با `owner`
- تغییر نام Organization فقط برای owner/admin
- FiscalYear: `draft` → `open` → `closed`؛ سال بسته را می‌توان دوباره `open` کرد (اگر سال باز دیگری نباشد)
- فقط یک FiscalYear با وضعیت `open` در هر Organization
- فقط owner/admin می‌توانند FiscalYear را مدیریت کنند و عضو اضافه کنند
- اضافه کردن role=`owner` از API اعضا ممنوع است

## اجرا

```bash
make migrate-up
make run
go test ./internal/modules/...
```

## Acceptance Criteria

- [x] ثبت‌نام و ورود کار می‌کند
- [x] JWT معتبر است و Current User برمی‌گرداند
- [x] Organization ساخته می‌شود
- [x] Membership به Organization وصل می‌شود
- [x] Role به Membership اعمال می‌شود
- [x] Fiscal Year ساخته و Open/Close می‌شود
- [x] Unit Test دامنه نوشته شده
- [ ] Integration Test کامل (اختیاری بعدی)
- [x] Documentation به‌روز است
