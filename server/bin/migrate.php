<?php
declare(strict_types=1);

/*
 * Apply pending migrations. Usage: php bin/migrate.php
 */

require __DIR__ . '/../bootstrap.php';

use GfpvLink\Db;
use GfpvLink\Migrator;

$applied = Migrator::run(Db::connect(gfpv_config()['db']));
echo $applied ? 'Applied: ' . implode(', ', $applied) . "\n" : "Nothing to apply.\n";
