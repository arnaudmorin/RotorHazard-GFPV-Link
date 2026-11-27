<?php
declare(strict_types=1);

/*
 * Prints the config line that turns on the web admin (/admin) with a password.
 *
 *   php bin/admin-password.php            # asks for the password
 *   php bin/admin-password.php 'secret'   # non-interactive
 *
 * Alternatively protect /admin and /api/v2/admin with Apache basic auth (see public/.htaccess);
 * PHP then trusts the user Apache authenticated.
 */

$password = $argv[1] ?? null;
if ($password === null) {
    fwrite(STDERR, 'Admin password: ');
    if (DIRECTORY_SEPARATOR === '/') {
        shell_exec('stty -echo');
    }
    $password = rtrim((string) fgets(STDIN), "\r\n");
    if (DIRECTORY_SEPARATOR === '/') {
        shell_exec('stty echo');
    }
    fwrite(STDERR, "\n");
}
if (strlen($password) < 10) {
    fwrite(STDERR, "Use at least 10 characters.\n");
    exit(1);
}
$hash = password_hash($password, PASSWORD_DEFAULT);
echo "Add this to config.php:\n\n    'admin_password_hash' => '" . $hash . "',\n";
