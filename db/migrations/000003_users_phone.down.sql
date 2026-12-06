ALTER TABLE users RENAME CONSTRAINT users_phone_unique TO users_email_unique;
ALTER TABLE users RENAME COLUMN phone TO email;
