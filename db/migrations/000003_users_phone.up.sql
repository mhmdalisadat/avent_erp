ALTER TABLE users RENAME COLUMN email TO phone;
ALTER TABLE users RENAME CONSTRAINT users_email_unique TO users_phone_unique;
