<?php
declare(strict_types=1);

/*
 * Apply pending migrations. Usage: php bin/migrate.php
 */

require __DIR__ . '/../bootstrap.php';

use GfpvLink\Db;
use GfpvLink\Migrator;

$pdo = Db::connect(gfpv_config()['db']);

// v1 used tables named events, heats, rounds and ranks. Refuse to mix the two schemas.
$hasTable = static function (string $name) use ($pdo): bool {
    try {
        $pdo->query("SELECT 1 FROM $name LIMIT 1");
        return true;
    } catch (PDOException) {
        return false;
    }
};
if (!$hasTable('schema_migrations') && ($hasTable('rounds') || $hasTable('ranks'))) {
    fwrite(STDERR, "This database holds GFPV Link v1 tables (events, heats, rounds, ranks).\n"
        . "Point config.php at a new, empty database for v2 (the v1 data stays untouched).\n");
    exit(1);
}

$applied = Migrator::run($pdo);
echo $applied ? 'Applied: ' . implode(', ', $applied) . "\n" : "Nothing to apply.\n";
