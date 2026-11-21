-- Registration no longer requires mailbox ownership; email stays private and unique.
-- Remove queued deliveries and one-time links so older links cannot be used.
DROP TABLE IF EXISTS auth_tokens;
DROP TABLE IF EXISTS mail_outbox;
ALTER TABLE users DROP COLUMN IF EXISTS verified;
