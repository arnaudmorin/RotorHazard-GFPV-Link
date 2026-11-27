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

    private function requireEvent(string $slug): array
    {
        $event = $this->events->findBySlug($slug);
        if ($event === null) {
            throw new HttpError(404, 'not_found', 'Unknown event');
        }
        return $event;
    }
}
