-- Go 後台的登入 session（architecture.md D6）。
-- id 是 cookie 中隨機 token 的 SHA-256（hex），DB 外洩時無法直接拿來登入。
CREATE TABLE go_admin_sessions (
    id           char(64)     PRIMARY KEY,
    user_id      integer      NOT NULL,
    remember     boolean      NOT NULL DEFAULT false,
    ip           varchar(64)  NOT NULL DEFAULT '',
    user_agent   text         NOT NULL DEFAULT '',
    expires_at   timestamp(0) NOT NULL,
    last_seen_at timestamp(0) NOT NULL DEFAULT (now() AT TIME ZONE 'UTC'),
    created_at   timestamp(0) NOT NULL DEFAULT (now() AT TIME ZONE 'UTC')
);

CREATE INDEX go_admin_sessions_user_id_idx ON go_admin_sessions (user_id);
CREATE INDEX go_admin_sessions_expires_at_idx ON go_admin_sessions (expires_at);
