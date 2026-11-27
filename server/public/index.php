<?php
declare(strict_types=1);

/*
 * Front controller for /api/*. Everything else is served as static files
 * (the Svelte build lands in this folder, see .htaccess).
 */

require __DIR__ . '/../bootstrap.php';

use GfpvLink\App;
use GfpvLink\Db;
use GfpvLink\Http\Request;
use GfpvLink\Http\Response;
use GfpvLink\Log;

$config = gfpv_config();
Log::setFile($config['log_file']);

try {
    $pdo = Db::connect($config['db']);
} catch (Throwable $e) {
    Log::write('error', 'DB connect failed: ' . $e->getMessage());
    Response::error(503, 'db_unavailable', 'Database unavailable')->send();
    exit;
}

(new App($pdo, $config))->handle(Request::fromGlobals())->send();
