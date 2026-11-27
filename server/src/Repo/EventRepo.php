<?php
declare(strict_types=1);

namespace GfpvLink\Repo;

use GfpvLink\Db;
use PDO;

final class EventRepo
{
    public const STATUSES = ['live', 'locked', 'archived'];

    public function __construct(private readonly PDO $pdo)
    {
    }

    public function findBySlug(string $slug): ?array
    {
        $stmt = $this->pdo->prepare('SELECT * FROM events WHERE slug = ?');
        $stmt->execute([$slug]);
        $row = $stmt->fetch();
        return $row === false ? null : $row;
    }

    /** Public list: not archived, live first, then most recently updated. */
    public function listVisible(): array
    {
        $rows = $this->pdo->query(
            "SELECT slug, name, event_date, status, updated_at FROM events
             WHERE status <> 'archived'
             ORDER BY CASE status WHEN 'live' THEN 0 ELSE 1 END, updated_at DESC"
        )->fetchAll();

        return array_map(static fn(array $r) => [
            'slug' => $r['slug'],
            'name' => $r['name'],
            'date' => $r['event_date'],
            'status' => $r['status'],
            'updated_at' => $r['updated_at'],
        ], $rows);
    }

    /** Admin list: every event, newest first, with what the timer has pushed. */
    public function listAll(): array
    {
        $rows = $this->pdo->query(
            'SELECT e.slug, e.name, e.event_date, e.status, e.revision, e.plugin_version, e.live_state,
                    e.created_at, e.updated_at,
                    (SELECT COUNT(*) FROM pilots p WHERE p.event_id = e.id) AS pilots,
                    (SELECT COUNT(*) FROM heats h WHERE h.event_id = e.id) AS heats,
                    (SELECT COUNT(*) FROM races r WHERE r.event_id = e.id) AS races
             FROM events e
             ORDER BY e.created_at DESC, e.id DESC'
        )->fetchAll();

        return array_map(static fn(array $r) => [
            'slug' => $r['slug'],
            'name' => $r['name'],
            'date' => $r['event_date'],
            'status' => $r['status'],
            'revision' => (int) $r['revision'],
            'plugin_version' => $r['plugin_version'],
            'live_state' => $r['live_state'],
            'created_at' => $r['created_at'],
            'updated_at' => $r['updated_at'],
            'counts' => ['pilots' => (int) $r['pilots'], 'heats' => (int) $r['heats'], 'races' => (int) $r['races']],
        ], $rows);
    }

    /** Rename or re-date an event. */
    public function update(string $slug, string $name, ?string $date): bool
    {
        $stmt = $this->pdo->prepare('UPDATE events SET name = ?, event_date = ?, revision = revision + 1, updated_at = ? WHERE slug = ?');
        $stmt->execute([$name, $date, Db::now(), $slug]);
        return $stmt->rowCount() > 0;
    }

    /**
     * Create an event. Returns the slug and the clear-text push token, which is not stored.
     * @return array{slug:string, token:string}
     */
    public function create(string $name, ?string $date = null): array
    {
        $slug = self::makeSlug($name);
        $token = self::makeToken();
        $now = Db::now();
        $stmt = $this->pdo->prepare(
            'INSERT INTO events (slug, name, event_date, push_token_hash, status, created_at, updated_at)
             VALUES (?, ?, ?, ?, ?, ?, ?)'
        );
        $stmt->execute([$slug, $name, $date, self::hashToken($token), 'live', $now, $now]);
        return ['slug' => $slug, 'token' => $token];
    }

    public function rotateToken(string $slug): ?string
    {
        $token = self::makeToken();
        $stmt = $this->pdo->prepare('UPDATE events SET push_token_hash = ?, updated_at = ? WHERE slug = ?');
        $stmt->execute([self::hashToken($token), Db::now(), $slug]);
        return $stmt->rowCount() > 0 ? $token : null;
    }

    public function setStatus(string $slug, string $status): bool
    {
        if (!in_array($status, self::STATUSES, true)) {
            throw new \InvalidArgumentException("Unknown status $status");
        }
        // Bump the revision: the status is part of the public event, so phones must refetch.
        $stmt = $this->pdo->prepare('UPDATE events SET status = ?, revision = revision + 1, updated_at = ? WHERE slug = ?');
        $stmt->execute([$status, Db::now(), $slug]);
        return $stmt->rowCount() > 0;
    }

    /** Bump the revision (ETag source) after a push. Returns the new revision. */
    public function touch(int $eventId, ?string $pluginVersion): int
    {
        $stmt = $this->pdo->prepare(
            'UPDATE events SET revision = revision + 1, updated_at = ?, plugin_version = COALESCE(?, plugin_version) WHERE id = ?'
        );
        $stmt->execute([Db::now(), $pluginVersion, $eventId]);
        $stmt = $this->pdo->prepare('SELECT revision FROM events WHERE id = ?');
        $stmt->execute([$eventId]);
        return (int) $stmt->fetchColumn();
    }

    public function setLive(int $eventId, ?int $currentHeatId, string $state, ?int $updatedAt): void
    {
        $stmt = $this->pdo->prepare(
            'UPDATE events SET current_heat_id = ?, live_state = ?, live_updated_at = ? WHERE id = ?'
        );
        $stmt->execute([$currentHeatId, $state, $updatedAt, $eventId]);
    }

    public static function hashToken(string $token): string
    {
        return hash('sha256', $token);
    }

    public static function tokenMatches(array $event, string $token): bool
    {
        return hash_equals((string) $event['push_token_hash'], self::hashToken($token));
    }

    private static function makeToken(): string
    {
        return rtrim(strtr(base64_encode(random_bytes(24)), '+/', '-_'), '=');
    }

    private static function makeSlug(string $name): string
    {
        $base = strtolower((string) preg_replace('/[^A-Za-z0-9]+/', '-', iconv('UTF-8', 'ASCII//TRANSLIT//IGNORE', $name) ?: $name));
        $base = trim(substr(trim($base, '-'), 0, 40), '-') ?: 'event';
        $alphabet = 'abcdefghjkmnpqrstuvwxyz23456789';
        $suffix = '';
        for ($i = 0; $i < 4; $i++) {
            $suffix .= $alphabet[random_int(0, strlen($alphabet) - 1)];
        }
        return $base . '-' . $suffix;
    }
}
