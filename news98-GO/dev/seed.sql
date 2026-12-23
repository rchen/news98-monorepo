-- 本機開發用測試資料（make db-seed）。
--
-- ⚠ 會先清空下列資料表再寫入，只能用在本機 DB，不要對正式環境執行。
-- 測試帳號：admin / admin（bcrypt $2y$，與 laravel-admin 相同格式）。
-- id 用小的數字，模擬從 MySQL 同步過來的資料；後台新增的資料 id 會從 1,000,000,000 起算（D17）。
-- 節目依執行當下的日期產生上週、本週、下週三週，資料不會過期。

BEGIN;

TRUNCATE
    admin_users, admin_roles, admin_permissions, admin_menu,
    admin_role_users, admin_role_permissions, admin_user_permissions, admin_role_menu,
    admin_operation_log, go_admin_sessions,
    ads, programs, programlists, programlist_weekdays, links, settings
RESTART IDENTITY CASCADE;

-- ---------------------------------------------------------------------------
-- 帳號、角色、權限（同 news98-laravel 的 AdminTablesSeeder）
-- ---------------------------------------------------------------------------

INSERT INTO admin_users (id, username, password, name, created_at, updated_at) VALUES
    (1, 'admin',  '$2y$10$kQBTX6po6c1cFg7tXWbaLONuLyaCYpU/83QEc9z880wAxya0gbXBO', 'Administrator', now() AT TIME ZONE 'UTC', now() AT TIME ZONE 'UTC'),
    -- editor / admin：只有一般權限，用來測試 RBAC
    (2, 'editor', '$2y$10$kQBTX6po6c1cFg7tXWbaLONuLyaCYpU/83QEc9z880wAxya0gbXBO', '編輯',          now() AT TIME ZONE 'UTC', now() AT TIME ZONE 'UTC');

INSERT INTO admin_roles (id, name, slug, created_at, updated_at) VALUES
    (1, 'Administrator', 'administrator', now() AT TIME ZONE 'UTC', now() AT TIME ZONE 'UTC'),
    (2, '編輯',          'editor',        now() AT TIME ZONE 'UTC', now() AT TIME ZONE 'UTC');

INSERT INTO admin_permissions (id, name, slug, http_method, http_path, created_at, updated_at) VALUES
    (1, 'All permission',  '*',               '',        '*',                                                   now() AT TIME ZONE 'UTC', now() AT TIME ZONE 'UTC'),
    (2, 'Dashboard',       'dashboard',       'GET',     '/',                                                   now() AT TIME ZONE 'UTC', now() AT TIME ZONE 'UTC'),
    (3, 'Login',           'auth.login',      '',        E'/auth/login\r\n/auth/logout',                        now() AT TIME ZONE 'UTC', now() AT TIME ZONE 'UTC'),
    (4, 'User setting',    'auth.setting',    'GET,PUT', '/auth/setting',                                       now() AT TIME ZONE 'UTC', now() AT TIME ZONE 'UTC'),
    (5, 'Auth management', 'auth.management', '',        E'/auth/roles\r\n/auth/permissions\r\n/auth/menu\r\n/auth/logs', now() AT TIME ZONE 'UTC', now() AT TIME ZONE 'UTC'),
    (6, '內容管理',        'content',         '',        E'/ads*\r\n/programs*\r\n/program/*\r\n/link*',         now() AT TIME ZONE 'UTC', now() AT TIME ZONE 'UTC');

INSERT INTO admin_role_users (role_id, user_id, created_at, updated_at) VALUES
    (1, 1, now() AT TIME ZONE 'UTC', now() AT TIME ZONE 'UTC'),
    (2, 2, now() AT TIME ZONE 'UTC', now() AT TIME ZONE 'UTC');

INSERT INTO admin_role_permissions (role_id, permission_id, created_at, updated_at) VALUES
    (1, 1, now() AT TIME ZONE 'UTC', now() AT TIME ZONE 'UTC'),
    (2, 2, now() AT TIME ZONE 'UTC', now() AT TIME ZONE 'UTC'),
    (2, 4, now() AT TIME ZONE 'UTC', now() AT TIME ZONE 'UTC'),
    (2, 6, now() AT TIME ZONE 'UTC', now() AT TIME ZONE 'UTC');

-- ---------------------------------------------------------------------------
-- 選單（規格 §3.4：廣告分三個項目）
-- ---------------------------------------------------------------------------

INSERT INTO admin_menu (id, parent_id, "order", title, icon, uri, created_at, updated_at) VALUES
    (1,  0, 1,  '首頁',         'fa-bar-chart', '/',                     now() AT TIME ZONE 'UTC', now() AT TIME ZONE 'UTC'),
    (2,  0, 2,  '廣告',         'fa-adn',       '',                      now() AT TIME ZONE 'UTC', now() AT TIME ZONE 'UTC'),
    (3,  2, 3,  '大廳廣告',     'fa-image',     'ads?type=boot',         now() AT TIME ZONE 'UTC', now() AT TIME ZONE 'UTC'),
    (4,  2, 4,  '節目廣告',     'fa-image',     'ads?type=program',      now() AT TIME ZONE 'UTC', now() AT TIME ZONE 'UTC'),
    (5,  2, 5,  '節目上方廣告', 'fa-image',     'ads?type=program_top',  now() AT TIME ZONE 'UTC', now() AT TIME ZONE 'UTC'),
    (6,  0, 6,  '節目週曆',     'fa-calendar',  'programs',              now() AT TIME ZONE 'UTC', now() AT TIME ZONE 'UTC'),
    (7,  0, 7,  '站台連結',     'fa-link',      'link',                  now() AT TIME ZONE 'UTC', now() AT TIME ZONE 'UTC'),
    (8,  0, 8,  '設定',         'fa-cog',       'setting',               now() AT TIME ZONE 'UTC', now() AT TIME ZONE 'UTC'),
    (9,  0, 9,  'Admin',        'fa-tasks',     '',                      now() AT TIME ZONE 'UTC', now() AT TIME ZONE 'UTC'),
    (10, 9, 10, 'Users',        'fa-users',     'auth/users',            now() AT TIME ZONE 'UTC', now() AT TIME ZONE 'UTC'),
    (11, 9, 11, 'Roles',        'fa-user',      'auth/roles',            now() AT TIME ZONE 'UTC', now() AT TIME ZONE 'UTC'),
    (12, 9, 12, 'Permission',   'fa-ban',       'auth/permissions',      now() AT TIME ZONE 'UTC', now() AT TIME ZONE 'UTC'),
    (13, 9, 13, 'Menu',         'fa-bars',      'auth/menu',             now() AT TIME ZONE 'UTC', now() AT TIME ZONE 'UTC'),
    (14, 9, 14, 'Operation log','fa-history',   'auth/logs',             now() AT TIME ZONE 'UTC', now() AT TIME ZONE 'UTC');

-- Admin 群組只有 administrator 看得到（同 AdminTablesSeeder 的 Menu::find(2)->roles()）
INSERT INTO admin_role_menu (role_id, menu_id, created_at, updated_at) VALUES
    (1, 9, now() AT TIME ZONE 'UTC', now() AT TIME ZONE 'UTC'),
    (1, 8, now() AT TIME ZONE 'UTC', now() AT TIME ZONE 'UTC');

-- ---------------------------------------------------------------------------
-- 廣告（起訖時間為台灣時間，原樣儲存；節目廣告固定 1970-01-01，規格 §7.2）
-- ---------------------------------------------------------------------------

INSERT INTO ads (id, image, link, title, type, is_delete, start_datetime, end_datetime, created_at, updated_at) VALUES
    (1, 'ad/boot-newyear.png',  'https://www.news98.com.tw/', '新年快樂',     1, false, date_trunc('hour', now() AT TIME ZONE 'Asia/Taipei') - interval '7 days', date_trunc('hour', now() AT TIME ZONE 'Asia/Taipei') + interval '30 days', now() AT TIME ZONE 'UTC', now() AT TIME ZONE 'UTC'),
    (2, 'ad/boot-expired.png',  NULL,                         '過期的大廳廣告', 1, false, '2026-01-01 00:00:00', '2026-01-31 00:00:00', now() AT TIME ZONE 'UTC', now() AT TIME ZONE 'UTC'),
    (3, 'ad/boot-deleted.png',  NULL,                         '已刪除',       1, true,  '2026-01-01 00:00:00', '2026-12-31 00:00:00', now() AT TIME ZONE 'UTC', now() AT TIME ZONE 'UTC'),
    (4, 'ad/program-bank.png',  'https://example.com/bank',   '銀行贊助',     2, false, '1970-01-01 00:00:00', '1970-01-01 00:00:00', now() AT TIME ZONE 'UTC', now() AT TIME ZONE 'UTC'),
    (5, 'ad/program-car.png',   'https://example.com/car',    '汽車贊助',     2, false, '1970-01-01 00:00:00', '1970-01-01 00:00:00', now() AT TIME ZONE 'UTC', now() AT TIME ZONE 'UTC'),
    (6, 'ad/top-podcast.png',   'https://example.com/podcast', 'Podcast 上線', 3, false, date_trunc('hour', now() AT TIME ZONE 'Asia/Taipei'), date_trunc('hour', now() AT TIME ZONE 'Asia/Taipei') + interval '14 days', now() AT TIME ZONE 'UTC', now() AT TIME ZONE 'UTC');

-- ---------------------------------------------------------------------------
-- 節目週曆：上週、本週、下週，每天相同時段（台灣時間），含跨午夜的 23:00–01:00
-- ---------------------------------------------------------------------------

WITH slot(start_clock, minutes, title, emcee, ad_id) AS (
    VALUES
        (time '06:00',  60, '早安新聞',     '王小明', NULL::integer),
        (time '07:00', 120, '新聞早餐',     '李大華', 4),
        (time '09:00', 180, '九八新聞台',   '陳美玲', NULL),
        (time '12:00',  60, '午間新聞',     '張志強', 5),
        (time '13:00', 120, '午後時光',     '林怡君', NULL),
        (time '15:00', 180, '財經一把抓',   '黃建國', 4),
        (time '18:00',  60, '晚間新聞',     '吳淑芬', NULL),
        (time '19:00', 120, '夜光新聞',     '周俊傑', NULL),
        (time '21:00', 120, '音樂夜車',     '鄭雅婷', NULL),
        (time '23:00', 120, '深夜電台',     '謝文華', NULL)   -- 跨午夜到隔天 01:00
),
week AS (
    -- 台灣時間本週日 00:00（date_trunc 的週從週一開始，先加一天再減回來）
    SELECT date_trunc('week', (now() AT TIME ZONE 'Asia/Taipei') + interval '1 day') - interval '1 day' AS sunday
),
local AS (
    SELECT s.*, d AS weekday,
           week.sunday + make_interval(days => w * 7 + d) + s.start_clock AS start_local
    FROM slot s, week, generate_series(-1, 1) AS w, generate_series(0, 6) AS d
)
INSERT INTO programs (id, pwdt_id, start_dt, end_dt, during, title, emcee, live_link, podcast_link, image, rundown, ad_id, is_delete, created_at, updated_at)
SELECT row_number() OVER (ORDER BY start_local),
       weekday || '_' || to_char(start_local, 'HH24:MI') || '-' || to_char(start_local + make_interval(mins => minutes), 'HH24:MI'),
       (start_local AT TIME ZONE 'Asia/Taipei') AT TIME ZONE 'UTC',
       ((start_local + make_interval(mins => minutes)) AT TIME ZONE 'Asia/Taipei') AT TIME ZONE 'UTC',
       minutes, title, emcee,
       'https://stream.example.com/news98', NULL,
       'programlist/sample.png',
       title || ' 今日內容：' || to_char(start_local, 'MM/DD'),
       ad_id, false,
       now() AT TIME ZONE 'UTC', now() AT TIME ZONE 'UTC'
FROM local;

-- 一筆已刪除的節目，週曆不應顯示
UPDATE programs SET is_delete = true, title = '（已刪除）' || title
WHERE id = (SELECT min(id) FROM programs WHERE title = '音樂夜車');

-- ---------------------------------------------------------------------------
-- 舊版固定週節目表
-- ---------------------------------------------------------------------------

INSERT INTO programlist_weekdays (id, weekday, start_time, end_time, is_delete, created_at, updated_at)
SELECT row_number() OVER (ORDER BY d, t), d, t, t + interval '2 hours', false, now() AT TIME ZONE 'UTC', now() AT TIME ZONE 'UTC'
FROM generate_series(1, 5) AS d, (VALUES (time '07:00'), (time '09:00')) AS v(t);

INSERT INTO programlists (id, weekday_id, title, emcee, live_link, image, rundown, created_at, updated_at)
SELECT w.id, w.id,
       CASE WHEN w.start_time = '07:00' THEN '新聞早餐' ELSE '九八新聞台' END,
       CASE WHEN w.start_time = '07:00' THEN '李大華' ELSE '陳美玲' END,
       NULL, 'programlist/sample.png', NULL, now() AT TIME ZONE 'UTC', now() AT TIME ZONE 'UTC'
FROM programlist_weekdays w;

-- ---------------------------------------------------------------------------
-- 站台連結、設定
-- ---------------------------------------------------------------------------

INSERT INTO links (id, title, image, link, "order", created_at, updated_at) VALUES
    (1, 'Podcast',        'link/podcast.png', 'https://podcasts.apple.com/', 1, now() AT TIME ZONE 'UTC', now() AT TIME ZONE 'UTC'),
    (2, E'Spotify\n收聽', 'link/spotify.png', 'https://open.spotify.com/',   2, now() AT TIME ZONE 'UTC', now() AT TIME ZONE 'UTC'),
    (3, 'KKBOX',          'link/kkbox.png',   'https://www.kkbox.com/',      3, now() AT TIME ZONE 'UTC', now() AT TIME ZONE 'UTC');

INSERT INTO settings (id, key, value, type, created_at, updated_at) VALUES
    (1, 'source_url',      'https://stream.example.com/news98.m3u8', 'string', now() AT TIME ZONE 'UTC', now() AT TIME ZONE 'UTC'),
    (2, 'ios_version',     '1.5',                                    'string', now() AT TIME ZONE 'UTC', now() AT TIME ZONE 'UTC'),
    (3, 'android_version', '1.32',                                   'string', now() AT TIME ZONE 'UTC', now() AT TIME ZONE 'UTC');

COMMIT;
