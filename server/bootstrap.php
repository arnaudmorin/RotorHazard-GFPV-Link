<?php
declare(strict_types=1);

/*
 * Shared bootstrap: autoloader + config. Used by public/index.php, bin/* and tests.
 */

spl_autoload_register(static function (string $class): void {
    $prefix = 'GfpvLink\\';
    if (strncmp($class, $prefix, strlen($prefix)) !== 0) {
        return;
    }
    $file = __DIR__ . '/src/' . str_replace('\\', '/', substr($class, strlen($prefix))) . '.php';
    if (is_file($file)) {
        require $file;
    }
});

/**
 * Load config.php (falls back to config.sample.php values for missing keys).
 * GFPV_CONFIG env var can point to another file (used by tests).
 */
function gfpv_config(): array
{
    static $config = null;
    if ($config !== null) {
        return $config;
    }
    $defaults = require __DIR__ . '/config.sample.php';
    $path = getenv('GFPV_CONFIG') ?: __DIR__ . '/config.php';
    $local = is_file($path) ? require $path : [];
    $config = array_replace_recursive($defaults, $local);
    return $config;
}
