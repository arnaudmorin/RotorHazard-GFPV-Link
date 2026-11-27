<?php
/*
 * Copy to config.php and adjust. config.php is git-ignored.
 * Keys missing from config.php fall back to the values below.
 */
return [
    'db' => [
        // MySQL / MariaDB in production:
        'dsn'  => 'mysql:host=localhost;dbname=gfpvlink;charset=utf8mb4',
        'user' => 'gfpvlink',
        'pass' => 'placeholder',
        // Local dev without MySQL:
        // 'dsn' => 'sqlite:' . __DIR__ . '/var/dev.sqlite', 'user' => null, 'pass' => null,
    ],
    // Where app logs go (must be writable by the web server user).
    'log_file' => __DIR__ . '/var/app.log',
    // Max accepted push body, bytes.
    'max_body' => 4 * 1024 * 1024,
    // Seconds to wait before answering a bad token (slows brute force).
    'bad_token_delay' => 1,
    // Web admin (/admin) password hash, from `php bin/admin-password.php`. Empty = admin off,
    // unless Apache basic auth protects /admin and /api/v2/admin (see public/.htaccess).
    'admin_password_hash' => '',
];
