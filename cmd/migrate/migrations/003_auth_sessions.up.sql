-- Existing users retain email login until they choose a username in a future flow.
ALTER TABLE users ADD COLUMN username VARCHAR(32) NULL, ADD UNIQUE KEY uq_users_username (username);
CREATE TABLE auth_sessions (
 token_hash CHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL PRIMARY KEY,
 user_id CHAR(36) NOT NULL,
 expires_at DATETIME(6) NOT NULL,
 INDEX idx_sessions_user (user_id),
 INDEX idx_sessions_expiry (expires_at),
 CONSTRAINT fk_sessions_user FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
