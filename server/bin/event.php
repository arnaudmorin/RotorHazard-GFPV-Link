<?php
declare(strict_types=1);

/*
 * Event admin from the command line (web admin comes in phase 5).
 *
 *   php bin/event.php create "GFPV Cup R3" [2026-11-27]
 *   php bin/event.php rotate-token <slug>
 *   php bin/event.php status <slug> live|locked|archived
 *   php bin/event.php list
 */

require __DIR__ . '/../bootstrap.php';

use GfpvLink\Db;
use GfpvLink\Repo\EventRepo;

$repo = new EventRepo(Db::connect(gfpv_config()['db']));
$cmd = $argv[1] ?? '';

switch ($cmd) {
    case 'create':
        $name = trim($argv[2] ?? '');
        $date = $argv[3] ?? null;
        if ($name === '' || ($date !== null && !preg_match('/^\d{4}-\d{2}-\d{2}$/', $date))) {
            fail('usage: create "<name>" [YYYY-MM-DD]');
        }
        $r = $repo->create($name, $date);
        echo "Event created.\n  Event ID (slug): {$r['slug']}\n  Push token:      {$r['token']}\n";
        echo "Put both in RotorHazard > Settings > GFPV Link. The token is not shown again.\n";
        break;

    case 'rotate-token':
        $token = $repo->rotateToken($argv[2] ?? '') ?? fail('unknown event');
        echo "New push token: $token\n";
        break;

    case 'status':
        $ok = $repo->setStatus($argv[2] ?? '', $argv[3] ?? '');
        echo $ok ? "OK\n" : fail('unknown event');
        break;

    case 'list':
        foreach ($repo->listVisible() as $e) {
            printf("%-40s %-9s %s\n", $e['slug'], $e['status'], $e['name']);
        }
        break;

    default:
        fail("commands: create, rotate-token, status, list");
}

function fail(string $msg): never
{
    fwrite(STDERR, $msg . "\n");
    exit(1);
}
