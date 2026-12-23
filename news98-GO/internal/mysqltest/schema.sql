-- news98-laravel 的 MySQL schema（依 news98-laravel/database/migrations/*.php 在 MySQL 8 產生的結果手寫）。
-- 只用於測試與本機開發（make mysql-seed），正式環境的 MySQL 由 Laravel 的 migration 建立。
-- 欄位順序與型別要和 Laravel 一致；PostgreSQL 版見 internal/migrate/sql/20261223_00_baseline.sql。

CREATE TABLE admin_users (
    id int unsigned NOT NULL AUTO_INCREMENT PRIMARY KEY,
    username varchar(190) NOT NULL,
    password varchar(60) NOT NULL,
    name varchar(255) NOT NULL,
    avatar varchar(255) NULL,
    remember_token varchar(100) NULL,
    created_at timestamp NULL,
    updated_at timestamp NULL,
    UNIQUE KEY admin_users_username_unique (username)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE admin_roles (
    id int unsigned NOT NULL AUTO_INCREMENT PRIMARY KEY,
    name varchar(50) NOT NULL,
    slug varchar(50) NOT NULL,
    created_at timestamp NULL,
    updated_at timestamp NULL,
    UNIQUE KEY admin_roles_name_unique (name),
    UNIQUE KEY admin_roles_slug_unique (slug)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE admin_permissions (
    id int unsigned NOT NULL AUTO_INCREMENT PRIMARY KEY,
    name varchar(50) NOT NULL,
    slug varchar(50) NOT NULL,
    http_method varchar(255) NULL,
    http_path text NULL,
    created_at timestamp NULL,
    updated_at timestamp NULL,
    UNIQUE KEY admin_permissions_name_unique (name),
    UNIQUE KEY admin_permissions_slug_unique (slug)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE admin_menu (
    id int unsigned NOT NULL AUTO_INCREMENT PRIMARY KEY,
    parent_id int NOT NULL DEFAULT 0,
    `order` int NOT NULL DEFAULT 0,
    title varchar(50) NOT NULL,
    icon varchar(50) NOT NULL,
    uri varchar(255) NULL,
    permission varchar(255) NULL,
    created_at timestamp NULL,
    updated_at timestamp NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE admin_role_users (
    role_id int NOT NULL,
    user_id int NOT NULL,
    created_at timestamp NULL,
    updated_at timestamp NULL,
    KEY admin_role_users_role_id_user_id_index (role_id, user_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE admin_role_permissions (
    role_id int NOT NULL,
    permission_id int NOT NULL,
    created_at timestamp NULL,
    updated_at timestamp NULL,
    KEY admin_role_permissions_role_id_permission_id_index (role_id, permission_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE admin_user_permissions (
    user_id int NOT NULL,
    permission_id int NOT NULL,
    created_at timestamp NULL,
    updated_at timestamp NULL,
    KEY admin_user_permissions_user_id_permission_id_index (user_id, permission_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE admin_role_menu (
    role_id int NOT NULL,
    menu_id int NOT NULL,
    created_at timestamp NULL,
    updated_at timestamp NULL,
    KEY admin_role_menu_role_id_menu_id_index (role_id, menu_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE admin_operation_log (
    id int unsigned NOT NULL AUTO_INCREMENT PRIMARY KEY,
    user_id int NOT NULL,
    path varchar(255) NOT NULL,
    method varchar(10) NOT NULL,
    ip varchar(255) NOT NULL,
    input text NOT NULL,
    created_at timestamp NULL,
    updated_at timestamp NULL,
    KEY admin_operation_log_user_id_index (user_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE ads (
    id int unsigned NOT NULL AUTO_INCREMENT PRIMARY KEY,
    image varchar(255) NOT NULL,
    link varchar(255) NULL,
    title varchar(255) NOT NULL DEFAULT '',
    type tinyint NOT NULL DEFAULT 1,
    is_delete tinyint(1) NOT NULL DEFAULT 0,
    start_datetime datetime NOT NULL,
    end_datetime datetime NOT NULL,
    created_at timestamp NULL,
    updated_at timestamp NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE programlist_weekdays (
    id int unsigned NOT NULL AUTO_INCREMENT PRIMARY KEY,
    weekday tinyint unsigned NOT NULL,
    start_time time NOT NULL,
    end_time time NOT NULL,
    is_delete tinyint(1) NOT NULL DEFAULT 0,
    created_at timestamp NULL,
    updated_at timestamp NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE programlists (
    id int unsigned NOT NULL AUTO_INCREMENT PRIMARY KEY,
    weekday_id int unsigned NOT NULL,
    title varchar(255) NOT NULL,
    emcee varchar(255) NOT NULL,
    live_link varchar(255) NULL,
    image varchar(255) NOT NULL,
    rundown text NULL,
    created_at timestamp NULL,
    updated_at timestamp NULL,
    CONSTRAINT programlists_weekday_id_foreign FOREIGN KEY (weekday_id) REFERENCES programlist_weekdays (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE programs (
    id bigint unsigned NOT NULL AUTO_INCREMENT PRIMARY KEY,
    pwdt_id varchar(255) NOT NULL,
    start_dt timestamp NOT NULL DEFAULT CURRENT_TIMESTAMP,
    end_dt timestamp NOT NULL DEFAULT CURRENT_TIMESTAMP,
    during int unsigned NOT NULL DEFAULT 0,
    title varchar(255) NOT NULL,
    emcee varchar(255) NOT NULL,
    live_link varchar(255) NULL,
    kkbox_link varchar(255) NULL,
    himalaya_link varchar(255) NULL,
    podcast_link varchar(255) NULL,
    soundcloud_link varchar(255) NULL,
    spotify_link varchar(255) NULL,
    image varchar(255) NOT NULL,
    rundown text NULL,
    ad_id int NULL,
    is_delete tinyint(1) NOT NULL DEFAULT 0,
    created_at timestamp NULL,
    updated_at timestamp NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE links (
    id bigint unsigned NOT NULL AUTO_INCREMENT PRIMARY KEY,
    title varchar(255) NOT NULL,
    image varchar(255) NOT NULL,
    link varchar(255) NULL,
    `order` int unsigned NOT NULL,
    created_at timestamp NULL,
    updated_at timestamp NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE settings (
    id bigint unsigned NOT NULL AUTO_INCREMENT PRIMARY KEY,
    `key` varchar(255) NOT NULL,
    value text NOT NULL,
    type char(20) NOT NULL DEFAULT 'string',
    created_at timestamp NULL,
    updated_at timestamp NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE online_users (
    device_id char(36) NOT NULL PRIMARY KEY,
    is_online tinyint(1) NOT NULL,
    created_at timestamp NULL,
    updated_at timestamp NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE apns_devices (
    id bigint unsigned NOT NULL AUTO_INCREMENT PRIMARY KEY,
    active tinyint(1) NOT NULL DEFAULT 1,
    device_id char(36) NULL DEFAULT '',
    registration_id varchar(200) NULL,
    created_at timestamp NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE KEY apns_devices_registration_id_unique (registration_id),
    KEY apns_devices_device_id_index (device_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE programables (
    program_id bigint unsigned NOT NULL,
    programable_id bigint unsigned NOT NULL,
    programable_type varchar(255) NOT NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
