<?php
declare(strict_types=1);

/*
 * API test suite: runs App::handle() against in-memory SQLite with the fixtures.
 * Usage: php tests/run.php        (exit code 0 = all passed)
 */

require __DIR__ . '/../bootstrap.php';

use GfpvLink\App;
use GfpvLink\Db;
use GfpvLink\Http\Request;
use GfpvLink\Http\Response;
use GfpvLink\Migrator;
use GfpvLink\Repo\EventRepo;

$failures = 0;
$passes = 0;

function check(bool $cond, string $what): void
{
    global $failures, $passes;
    if ($cond) {
        $passes++;
    } else {
        $failures++;
        echo "  FAIL: $what\n";
    }
}

function fixture(string $name): array
{
    return json_decode((string) file_get_contents(__DIR__ . "/fixtures/$name"), true, 512, JSON_THROW_ON_ERROR);
}

/**
 * Fresh app + DB for each test. In-memory SQLite by default; set GFPV_TEST_DSN (plus
 * GFPV_TEST_USER / GFPV_TEST_PASS) to run against a throwaway MySQL database instead.
 * All its tables are dropped before every test.
 */
function setup(): array
{
    $dsn = getenv('GFPV_TEST_DSN') ?: 'sqlite::memory:';
    $pdo = Db::connect(['dsn' => $dsn, 'user' => getenv('GFPV_TEST_USER') ?: null, 'pass' => getenv('GFPV_TEST_PASS') ?: null]);
    if (Db::driver($pdo) === 'mysql') {
        $pdo->exec('SET FOREIGN_KEY_CHECKS = 0');
        foreach ($pdo->query('SHOW TABLES')->fetchAll(PDO::FETCH_COLUMN) as $table) {
            $pdo->exec("DROP TABLE `$table`");
        }
        $pdo->exec('SET FOREIGN_KEY_CHECKS = 1');
    }
    Migrator::run($pdo);
    $app = new App($pdo, ['max_body' => 4 * 1024 * 1024, 'bad_token_delay' => 0]);
    $repo = new EventRepo($pdo);
    $ev = $repo->create('GFPV Cup — Round 3', '2026-11-27');
    return [$app, $repo, $ev['slug'], $ev['token'], $pdo];
}

function req(App $app, string $method, string $path, mixed $body = null, array $headers = []): Response
{
    $raw = is_string($body) ? $body : ($body === null ? '' : json_encode($body, JSON_THROW_ON_ERROR));
    return $app->handle(new Request($method, $path, array_change_key_case($headers), $raw, '127.0.0.1'));
}

function body(Response $r): array
{
    return json_decode($r->body, true) ?? [];
}

function byId(array $list, string $key = 'id'): array
{
    $out = [];
    foreach ($list as $item) {
        $out[$item[$key]] = $item;
    }
    ksort($out);
    return $out;
}

function test(string $name, callable $fn): void
{
    echo "- $name\n";
    try {
        $fn();
    } catch (Throwable $e) {
        check(false, "$name threw " . get_class($e) . ': ' . $e->getMessage());
    }
}

$snapshot = fixture('snapshot_raceday.json');
$delta = fixture('delta_race7_done.json');

test('health', function () {
    [$app] = setup();
    $r = req($app, 'GET', '/api/v2/health');
    check($r->status === 200 && body($r)['protocol'] === 2, 'health returns protocol 2');
});

test('unknown routes and events', function () {
    [$app] = setup();
    check(req($app, 'GET', '/api/v2/nope')->status === 404, '404 on unknown path');
    check(req($app, 'GET', '/api/v2/events/does-not-exist')->status === 404, '404 on unknown event');
    [$app, , $slug] = setup();
    check(req($app, 'DELETE', "/api/v2/events/$slug")->status === 405, '405 on wrong method');
});

test('empty event and ETag', function () {
    [$app, , $slug] = setup();
    $r = req($app, 'GET', "/api/v2/events/$slug");
    $b = body($r);
    check($r->status === 200, 'GET 200');
    check($b['revision'] === 0 && $b['heats'] === [] && $b['live']['state'] === 'idle', 'empty state');
    check($b['event']['name'] === 'GFPV Cup — Round 3', 'unicode name round-trips');
    $etag = $r->headers['ETag'] ?? '';
    check($etag === "W/\"$slug-0\"", 'etag format');
    check(req($app, 'GET', "/api/v2/events/$slug", null, ['If-None-Match' => $etag])->status === 304, '304 on matching etag');
    $gz = "W/\"$slug-0-gzip\"";
    check(req($app, 'GET', "/api/v2/events/$slug", null, ['If-None-Match' => $gz])->status === 304, '304 on etag rewritten by mod_deflate');
    check(req($app, 'GET', "/api/v2/events/$slug", null, ['If-None-Match' => "W/\"x-1\", $etag"])->status === 304, '304 on etag list');
    check(req($app, 'GET', "/api/v2/events/$slug", null, ['If-None-Match' => "W/\"$slug-1\""])->status === 200, '200 on stale etag');
});

test('auth', function () use ($snapshot) {
    [$app, , $slug, $token] = setup();
    check(req($app, 'PUT', "/api/v2/events/$slug/snapshot", $snapshot)->status === 401, 'no token -> 401');
    check(req($app, 'PUT', "/api/v2/events/$slug/snapshot", $snapshot, ['Authorization' => 'Bearer nope'])->status === 401, 'bad token -> 401');
    check(req($app, 'PUT', "/api/v2/events/$slug/snapshot", $snapshot, ['X-GFPV-Token' => $token])->status === 200, 'X-GFPV-Token accepted');
    check(req($app, 'PUT', "/api/v2/events/$slug/snapshot", $snapshot, ['Authorization' => "Bearer $token"])->status === 200, 'Bearer accepted');
});

test('snapshot round-trip', function () use ($snapshot) {
    [$app, , $slug, $token] = setup();
    $r = req($app, 'PUT', "/api/v2/events/$slug/snapshot", $snapshot, ['Authorization' => "Bearer $token"]);
    check($r->status === 200 && body($r)['revision'] === 1, 'snapshot accepted, revision 1');

    $b = body(req($app, 'GET', "/api/v2/events/$slug"));
    check($b['revision'] === 1, 'GET revision 1');
    foreach (['classes', 'pilots', 'heats', 'races'] as $k) {
        check(byId($b[$k]) == byId($snapshot[$k]), "$k identical after round-trip");
    }
    check($b['live'] == $snapshot['live'], 'live identical');
    $heats = byId($b['heats']);
    check($heats[201]['slots'][0]['seed'] === ['type' => 'class', 'id' => 1, 'rank' => 1], 'class seed kept');
    check($heats[209]['slots'][0]['pilot_id'] === null && $heats[209]['slots'][0]['seed']['type'] === 'heat', 'unresolved seeded slot kept');
    $first = $b['races'][0]['results'];
    check($first[0]['position'] === 1 && is_int($first[0]['laps'][0]), 'results ordered by position with int laps');
});

test('snapshot recorded from a real RotorHazard 4.5.2', function () {
    [$app, , $slug, $token] = setup();
    $real = fixture('snapshot_rh452_recorded.json');
    $r = req($app, 'PUT', "/api/v2/events/$slug/snapshot", $real, ['Authorization' => "Bearer $token"]);
    check($r->status === 200, 'real plugin output accepted: ' . $r->body);
    $b = body(req($app, 'GET', "/api/v2/events/$slug"));
    check(byId($b['heats']) == byId($real['heats']), 'real heats round-trip');
});

test('delta applies and bumps ETag', function () use ($snapshot, $delta) {
    [$app, , $slug, $token] = setup();
    $auth = ['Authorization' => "Bearer $token"];
    req($app, 'PUT', "/api/v2/events/$slug/snapshot", $snapshot, $auth);
    $etag1 = req($app, 'GET', "/api/v2/events/$slug")->headers['ETag'];

    $r = req($app, 'POST', "/api/v2/events/$slug/delta", $delta, $auth);
    check($r->status === 200 && body($r)['revision'] === 2, 'delta accepted, revision 2');
    $g = req($app, 'GET', "/api/v2/events/$slug", null, ['If-None-Match' => $etag1]);
    check($g->status === 200, 'old etag no longer matches');
    $b = body($g);
    check(count($b['races']) === count($snapshot['races']) + 1, 'race added');
    check($b['live']['current_heat_id'] === 208 && $b['live']['state'] === 'idle', 'live updated');
    $heats = byId($b['heats']);
    check($heats[212]['slots'][0]['pilot_id'] !== null, 'race 12 got race 7 finisher');
    check(count($b['heats']) === count($snapshot['heats']), 'heat count unchanged');
    check(count($b['classes'][0]['ranking']) === 16, 'ranking untouched by delta without classes');
});

test('delta live-only bumps revision', function () use ($snapshot) {
    [$app, , $slug, $token] = setup();
    $auth = ['Authorization' => "Bearer $token"];
    req($app, 'PUT', "/api/v2/events/$slug/snapshot", $snapshot, $auth);
    $r = req($app, 'POST', "/api/v2/events/$slug/delta", ['protocol' => 2, 'live' => ['current_heat_id' => 207, 'state' => 'staging', 'updated_at' => 1]], $auth);
    check(body($r)['revision'] === 2, 'revision bumped');
    check(body(req($app, 'GET', "/api/v2/events/$slug"))['live']['state'] === 'staging', 'state staging');
});

test('delta deletions cascade', function () use ($snapshot) {
    [$app, , $slug, $token, $pdo] = setup();
    $auth = ['Authorization' => "Bearer $token"];
    req($app, 'PUT', "/api/v2/events/$slug/snapshot", $snapshot, $auth);

    req($app, 'POST', "/api/v2/events/$slug/delta", ['protocol' => 2, 'deleted' => ['heats' => [201]]], $auth);
    $b = body(req($app, 'GET', "/api/v2/events/$slug"));
    check(!isset(byId($b['heats'])[201]), 'heat 201 gone');
    check(array_filter($b['races'], fn($r) => $r['heat_id'] === 201) === [], 'its races gone');
    $orphans = $pdo->query('SELECT COUNT(*) FROM results WHERE race_rh_id NOT IN (SELECT rh_id FROM races)')->fetchColumn();
    check((int) $orphans === 0, 'no orphan results');

    req($app, 'POST', "/api/v2/events/$slug/delta", ['protocol' => 2, 'deleted' => ['classes' => [1]]], $auth);
    $b = body(req($app, 'GET', "/api/v2/events/$slug"));
    check(count($b['classes']) === 1 && array_filter($b['heats'], fn($h) => $h['class_id'] === 1) === [], 'class 1 and its heats gone');
    $left = (int) $pdo->query('SELECT COUNT(*) FROM rankings')->fetchColumn();
    check($left === 0, 'class 1 ranking gone');
});

test('snapshot replaces everything', function () use ($snapshot) {
    [$app, , $slug, $token] = setup();
    $auth = ['Authorization' => "Bearer $token"];
    req($app, 'PUT', "/api/v2/events/$slug/snapshot", $snapshot, $auth);
    $small = $snapshot;
    $small['heats'] = array_slice($snapshot['heats'], 0, 2);
    $small['races'] = [];
    req($app, 'PUT', "/api/v2/events/$slug/snapshot", $small, $auth);
    $b = body(req($app, 'GET', "/api/v2/events/$slug"));
    check(count($b['heats']) === 2 && $b['races'] === [], 'old heats and races removed');
});

test('validation', function () use ($snapshot) {
    [$app, , $slug, $token] = setup();
    $auth = ['Authorization' => "Bearer $token"];
    $put = fn($body) => req($app, 'PUT', "/api/v2/events/$slug/snapshot", $body, $auth);

    check($put('{nope')->status === 400, 'bad json -> 400');
    $r = $put(['classes' => []]);
    check($r->status === 422 && str_contains(body($r)['message'], 'protocol'), 'missing protocol -> 422');
    $s = $snapshot;
    unset($s['live']);
    check($put($s)->status === 422, 'snapshot without live -> 422');
    $s = $snapshot;
    $s['classes'][1]['kind'] = 'elimination';
    $r = $put($s);
    check($r->status === 422 && str_contains(body($r)['message'], 'classes[1].kind'), 'bad enum reports path');
    $s = $snapshot;
    $s['heats'][] = $s['heats'][0];
    check($put($s)->status === 422, 'duplicate heat id -> 422');
    $s = $snapshot;
    $s['races'][0]['results'][0]['laps'][0] = '19.5';
    check($put($s)->status === 422, 'string lap -> 422');
    $s = $snapshot;
    $s['pilots'][0]['callsign'] = str_repeat('x', 121);
    check($put($s)->status === 422, 'too long callsign -> 422');
    $s = $snapshot;
    $s['pilots'][0]['color'] = 'red;background:url(x)';
    check($put($s)->status === 422, 'non-hex color -> 422');
    check(req($app, 'POST', "/api/v2/events/$slug/delta", ['protocol' => 2, 'deleted' => ['heats' => ['1']]], $auth)->status === 422, 'string delete id -> 422');
    // Nothing was written by rejected payloads.
    check(body(req($app, 'GET', "/api/v2/events/$slug"))['revision'] === 0, 'rejected pushes write nothing');
});

test('html in names is stored as text', function () use ($snapshot) {
    [$app, , $slug, $token] = setup();
    $s = $snapshot;
    $s['pilots'][0]['callsign'] = '<img src=x onerror=alert(1)>';
    req($app, 'PUT', "/api/v2/events/$slug/snapshot", $s, ['Authorization' => "Bearer $token"]);
    $b = body(req($app, 'GET', "/api/v2/events/$slug"));
    check(in_array('<img src=x onerror=alert(1)>', array_column($b['pilots'], 'callsign'), true), 'callsign kept verbatim (escaping is the UI job)');
});

test('locked and archived events', function () use ($snapshot) {
    [$app, $repo, $slug, $token] = setup();
    $auth = ['Authorization' => "Bearer $token"];
    $repo->setStatus($slug, 'locked');
    check(req($app, 'PUT', "/api/v2/events/$slug/snapshot", $snapshot, $auth)->status === 423, 'locked -> 423');
    check(count(body(req($app, 'GET', '/api/v2/events'))['events']) === 1, 'locked still listed');
    $repo->setStatus($slug, 'archived');
    check(body(req($app, 'GET', '/api/v2/events'))['events'] === [], 'archived not listed');
    check(req($app, 'GET', "/api/v2/events/$slug")->status === 200, 'archived readable by slug');
});

test('token rotation', function () use ($snapshot) {
    [$app, $repo, $slug, $token] = setup();
    $new = $repo->rotateToken($slug);
    check(req($app, 'PUT', "/api/v2/events/$slug/snapshot", $snapshot, ['Authorization' => "Bearer $token"])->status === 401, 'old token rejected');
    check(req($app, 'PUT', "/api/v2/events/$slug/snapshot", $snapshot, ['Authorization' => "Bearer $new"])->status === 200, 'new token accepted');
});

test('admin auth', function () {
    [, , , , $pdo] = setup();
    $off = new App($pdo, ['max_body' => 1024, 'bad_token_delay' => 0]);
    check(req($off, 'GET', '/api/v2/admin/events')->status === 403, 'admin off without a password hash');

    $app = new App($pdo, ['max_body' => 1024, 'bad_token_delay' => 0, 'admin_password_hash' => password_hash('correct horse', PASSWORD_DEFAULT)]);
    $basic = static fn(string $pw) => ['Authorization' => 'Basic ' . base64_encode("admin:$pw")];
    $r = req($app, 'GET', '/api/v2/admin/events');
    check($r->status === 401 && !isset($r->headers['WWW-Authenticate']), 'no password -> 401 without browser dialog');
    check(req($app, 'GET', '/api/v2/admin/events', null, $basic('wrong'))->status === 401, 'wrong password -> 401');
    $r = req($app, 'GET', '/api/v2/admin/events', null, $basic('correct horse'));
    check($r->status === 200 && count(body($r)['events']) === 1, 'right password lists events');
    check(($r->headers['Cache-Control'] ?? '') === 'no-store', 'admin answers are not cached');

    $apache = $app->handle(new Request('GET', '/api/v2/admin/events', [], '', '127.0.0.1', 'arnaud'));
    check($apache->status === 200, 'user authenticated by Apache is trusted');
    check(req($app, 'GET', '/api/v2/events/x/snapshot', null, $basic('correct horse'))->status === 405, 'admin password does not open push');
});

test('admin manages events', function () use ($snapshot) {
    [, , , , $pdo] = setup();
    $app = new App($pdo, ['max_body' => 4 * 1024 * 1024, 'bad_token_delay' => 0, 'admin_password_hash' => password_hash('correct horse', PASSWORD_DEFAULT)]);
    $auth = ['Authorization' => 'Basic ' . base64_encode('admin:correct horse')];

    check(req($app, 'POST', '/api/v2/admin/events', ['name' => ''], $auth)->status === 422, 'empty name refused');
    check(req($app, 'POST', '/api/v2/admin/events', ['name' => 'X', 'date' => '2026-02-30'], $auth)->status === 422, 'impossible date refused');
    $r = req($app, 'POST', '/api/v2/admin/events', ['name' => 'Coupe de Noël', 'date' => '2026-12-20'], $auth);
    $made = body($r);
    check($r->status === 201 && str_starts_with($made['slug'], 'coupe-de-noel-') && strlen($made['token']) >= 32, 'create returns slug and token');
    check(req($app, 'PUT', "/api/v2/events/{$made['slug']}/snapshot", $snapshot, ['Authorization' => "Bearer {$made['token']}"])->status === 200, 'new token pushes');

    $row = body(req($app, 'GET', '/api/v2/admin/events', null, $auth))['events'][0];
    check($row['slug'] === $made['slug'] && $row['counts']['pilots'] === count($snapshot['pilots']) && $row['plugin_version'] !== null, 'list shows counts and plugin version');

    $before = body(req($app, 'GET', "/api/v2/events/{$made['slug']}"))['revision'];
    $r = req($app, 'PATCH', "/api/v2/admin/events/{$made['slug']}", ['name' => 'Coupe de Noël 2026', 'status' => 'locked'], $auth);
    check($r->status === 200 && body($r)['name'] === 'Coupe de Noël 2026' && body($r)['status'] === 'locked', 'rename and lock');
    $pub = body(req($app, 'GET', "/api/v2/events/{$made['slug']}"));
    check($pub['revision'] > $before && $pub['event']['status'] === 'locked', 'phones see the change (revision bumped)');
    check(req($app, 'PUT', "/api/v2/events/{$made['slug']}/snapshot", $snapshot, ['Authorization' => "Bearer {$made['token']}"])->status === 423, 'locked event refuses pushes');
    check(req($app, 'PATCH', "/api/v2/admin/events/{$made['slug']}", ['status' => 'gone'], $auth)->status === 422, 'unknown status refused');

    $new = body(req($app, 'POST', "/api/v2/admin/events/{$made['slug']}/token", null, $auth))['token'];
    req($app, 'PATCH', "/api/v2/admin/events/{$made['slug']}", ['status' => 'live'], $auth);
    check(req($app, 'PUT', "/api/v2/events/{$made['slug']}/snapshot", $snapshot, ['Authorization' => "Bearer {$made['token']}"])->status === 401, 'old token dead after rotation');
    check(req($app, 'PUT', "/api/v2/events/{$made['slug']}/snapshot", $snapshot, ['Authorization' => "Bearer $new"])->status === 200, 'rotated token pushes');
    check(req($app, 'PATCH', '/api/v2/admin/events/nope', ['status' => 'live'], $auth)->status === 404, 'unknown event 404');
});

echo "\n$passes passed, $failures failed\n";
exit($failures === 0 ? 0 : 1);
