DROP TABLE IF EXISTS auth_sessions;
ALTER TABLE users DROP INDEX uq_users_username, DROP COLUMN username;
