<?php
declare(strict_types=1);

namespace GfpvLink;

use GfpvLink\Http\HttpError;
use GfpvLink\Http\Request;
use GfpvLink\Http\Response;
use GfpvLink\Read\EventReader;
use GfpvLink\Repo\EventRepo;
use GfpvLink\Sync\PayloadValidator;
use GfpvLink\Sync\SyncWriter;
use PDO;

final class App
{
    public const PROTOCOL = 2;
    public const VERSION = '2.0.0';

    private readonly EventRepo $events;

    public function __construct(private readonly PDO $pdo, private readonly array $config)
    {
        $this->events = new EventRepo($pdo);
    }

    public function handle(Request $req): Response
    {
        try {
            $res = $this->route($req);
        } catch (HttpError $e) {
            $res = Response::error($e->status, $e->errorCode, $e->getMessage());
        } catch (\Throwable $e) {
            Log::write('error', get_class($e) . ': ' . $e->getMessage() . ' @ ' . $e->getFile() . ':' . $e->getLine());
            $res = Response::error(500, 'server_error', 'Internal error');
        }
        $res->headers += [
            'Access-Control-Allow-Origin' => '*',
            'X-Content-Type-Options' => 'nosniff',
        ];
        return $res;
    }

    private function route(Request $req): Response
    {
        $path = $req->path;
        $m = $req->method;

        if ($m === 'OPTIONS') {
            return new Response(204, [
                'Access-Control-Allow-Methods' => 'GET, OPTIONS',
                'Access-Control-Allow-Headers' => 'If-None-Match',
                'Access-Control-Max-Age' => '86400',
            ]);
        }
        if ($path === '/api/v2/health' && $m === 'GET') {
            return Response::json(['protocol' => self::PROTOCOL, 'server' => self::VERSION]);
        }
        if ($path === '/api/v2/events' && $m === 'GET') {
            return Response::json(['events' => $this->events->listVisible()], 200, ['Cache-Control' => 'no-cache']);
        }
        if (str_starts_with($path, '/api/v2/admin/')) {
            $this->requireAdmin($req);
            $res = $this->admin($req, substr($path, strlen('/api/v2/admin')));
            $res->headers['Cache-Control'] = 'no-store';
            return $res;
        }
        if (preg_match('#^/api/v2/events/([a-z0-9-]{1,64})(?:/(snapshot|delta))?$#', $path, $mm)) {
            $slug = $mm[1];
            $action = $mm[2] ?? null;
            if ($action === null && $m === 'GET') {
                return $this->getEvent($req, $slug);
            }
            if ($action === 'snapshot' && $m === 'PUT') {
                return $this->push($req, $slug, true);
            }
            if ($action === 'delta' && $m === 'POST') {
                return $this->push($req, $slug, false);
            }
            throw new HttpError(405, 'method_not_allowed', "$m not allowed here");
        }
        throw new HttpError(404, 'not_found', 'No such endpoint');
    }

    private function getEvent(Request $req, string $slug): Response
    {
        $event = $this->requireEvent($slug);
        $etag = sprintf('W/"%s-%d"', $event['slug'], $event['revision']);
        $headers = ['ETag' => $etag, 'Cache-Control' => 'no-cache'];
        if (self::etagMatches((string) $req->header('if-none-match'), $etag)) {
            return new Response(304, $headers);
        }
        return Response::json((new EventReader($this->pdo))->read($event), 200, $headers);
    }

    /**
     * Apache mod_deflate sends the ETag as `W/"x-gzip"` (or -br), and browsers send that
     * back, so compare without the encoding suffix. If-None-Match may also be a list.
     */
    private static function etagMatches(string $header, string $etag): bool
    {
        foreach (explode(',', $header) as $candidate) {
            $candidate = preg_replace('/-(gzip|br|zstd)"$/', '"', trim($candidate));
            if ($candidate === $etag || $candidate === '*') {
                return true;
            }
        }
        return false;
    }

    private function push(Request $req, string $slug, bool $snapshot): Response
    {
        $event = $this->requireEvent($slug);

        $token = $req->header('x-gfpv-token');
        $auth = $req->header('authorization') ?? '';
        if ($token === null && preg_match('/^Bearer\s+(\S+)$/i', $auth, $mm)) {
            $token = $mm[1];
        }
        if ($token === null || !EventRepo::tokenMatches($event, $token)) {
            Log::write('warn', "bad token from {$req->clientIp}", $slug);
            $delay = (int) ($this->config['bad_token_delay'] ?? 0);
            if ($delay > 0) {
                sleep($delay);
            }
            throw new HttpError(401, 'bad_token', 'Missing or wrong push token');
        }
        if ($event['status'] !== 'live') {
            throw new HttpError(423, 'locked', "Event is {$event['status']}");
        }
        if (strlen($req->body) > (int) $this->config['max_body']) {
            throw new HttpError(413, 'too_large', 'Body too large');
        }
        try {
            $data = json_decode($req->body, true, 64, JSON_THROW_ON_ERROR);
        } catch (\JsonException $e) {
            throw new HttpError(400, 'bad_json', $e->getMessage());
        }

        $payload = (new PayloadValidator())->validate($data, $snapshot);
        $writer = new SyncWriter($this->pdo, $this->events);
        $revision = $snapshot
            ? $writer->applySnapshot((int) $event['id'], $payload)
            : $writer->applyDelta((int) $event['id'], $payload);

        Log::write('info', ($snapshot ? 'snapshot' : 'delta') . " ok rev=$revision bytes=" . strlen($req->body), $slug);
        return Response::json(['ok' => true, 'revision' => $revision]);
    }

    /**
     * Admin is allowed when the web server authenticated the user (Apache basic auth,
     * REMOTE_USER), or with the password whose hash is `admin_password_hash` in config.php,
     * sent as HTTP Basic auth by the admin page. No WWW-Authenticate header is sent,
     * so browsers show the page's own login form instead of their dialog.
     */
    private function requireAdmin(Request $req): void
    {
        if ($req->remoteUser !== '') {
            return;
        }
        $hash = (string) ($this->config['admin_password_hash'] ?? '');
        if ($hash === '') {
            throw new HttpError(403, 'admin_disabled', 'Admin is off: run php bin/admin-password.php and put the hash in config.php');
        }
        if (preg_match('/^Basic\s+(\S+)$/i', $req->header('authorization') ?? '', $mm)) {
            $decoded = base64_decode($mm[1], true);
            $password = $decoded === false ? '' : (explode(':', $decoded, 2)[1] ?? '');
            if ($password !== '' && password_verify($password, $hash)) {
                return;
            }
            Log::write('warn', "bad admin password from {$req->clientIp}");
            $delay = (int) ($this->config['bad_token_delay'] ?? 0);
            if ($delay > 0) {
                sleep($delay);
            }
        }
        throw new HttpError(401, 'admin_auth', 'Admin password required');
    }

    private function admin(Request $req, string $path): Response
    {
        $m = $req->method;
        if ($path === '/events') {
            if ($m === 'GET') {
                return Response::json(['events' => $this->events->listAll()]);
            }
            if ($m === 'POST') {
                $body = self::jsonBody($req);
                $created = $this->events->create(self::eventName($body), self::eventDate($body));
                Log::write('info', "admin created event", $created['slug']);
                return Response::json($created, 201);
            }
            throw new HttpError(405, 'method_not_allowed', "$m not allowed here");
        }
        if (!preg_match('#^/events/([a-z0-9-]{1,64})(/token)?$#', $path, $mm)) {
            throw new HttpError(404, 'not_found', 'No such endpoint');
        }
        $event = $this->requireEvent($mm[1]);
        $slug = $event['slug'];
        if (($mm[2] ?? '') === '/token') {
            if ($m !== 'POST') {
                throw new HttpError(405, 'method_not_allowed', "$m not allowed here");
            }
            Log::write('info', 'admin rotated token', $slug);
            return Response::json(['slug' => $slug, 'token' => $this->events->rotateToken($slug)]);
        }
        if ($m !== 'PATCH') {
            throw new HttpError(405, 'method_not_allowed', "$m not allowed here");
        }
        $body = self::jsonBody($req);
        if (array_key_exists('name', $body) || array_key_exists('date', $body)) {
            $name = array_key_exists('name', $body) ? self::eventName($body) : $event['name'];
            $date = array_key_exists('date', $body) ? self::eventDate($body) : $event['event_date'];
            $this->events->update($slug, $name, $date);
        }
        if (array_key_exists('status', $body)) {
            if (!in_array($body['status'], EventRepo::STATUSES, true)) {
                throw new HttpError(422, 'invalid', 'status must be one of ' . implode(', ', EventRepo::STATUSES));
            }
            $this->events->setStatus($slug, $body['status']);
        }
        Log::write('info', 'admin updated event ' . json_encode($body), $slug);
        foreach ($this->events->listAll() as $row) {
            if ($row['slug'] === $slug) {
                return Response::json($row);
            }
        }
        throw new HttpError(404, 'not_found', 'Unknown event');
    }

    private static function jsonBody(Request $req): array
    {
        try {
            $data = json_decode($req->body === '' ? '{}' : $req->body, true, 8, JSON_THROW_ON_ERROR);
        } catch (\JsonException $e) {
            throw new HttpError(400, 'bad_json', $e->getMessage());
        }
        if (!is_array($data)) {
            throw new HttpError(400, 'bad_json', 'Expected a JSON object');
        }
        return $data;
    }

    private static function eventName(array $body): string
    {
        $name = is_string($body['name'] ?? null) ? trim($body['name']) : '';
        if ($name === '' || preg_match_all('/./su', $name) > 120) {
            throw new HttpError(422, 'invalid', 'name: 1 to 120 characters');
        }
        return $name;
    }

    private static function eventDate(array $body): ?string
    {
        $date = $body['date'] ?? null;
        if ($date === null || $date === '') {
            return null;
        }
        if (!is_string($date) || !preg_match('/^\d{4}-\d{2}-\d{2}$/', $date) || !checkdate((int) substr($date, 5, 2), (int) substr($date, 8, 2), (int) substr($date, 0, 4))) {
            throw new HttpError(422, 'invalid', 'date: YYYY-MM-DD');
        }
        return $date;
    }

    private function requireEvent(string $slug): array
    {
        $event = $this->events->findBySlug($slug);
        if ($event === null) {
            throw new HttpError(404, 'not_found', 'Unknown event');
        }
        return $event;
    }
}
