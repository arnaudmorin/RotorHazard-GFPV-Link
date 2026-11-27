<?php
declare(strict_types=1);

namespace GfpvLink\Sync;

use GfpvLink\Db;
use GfpvLink\Repo\EventRepo;
use PDO;
use PDOStatement;

/**
 * Applies validated payloads (see PayloadValidator) to the database.
 * Every apply runs in one transaction and bumps the event revision.
 */
final class SyncWriter
{
    private const TABLES = ['rankings', 'results', 'races', 'slots', 'heats', 'pilots', 'classes'];

    /** @var array<string,PDOStatement> */
    private array $stmts = [];

    public function __construct(private readonly PDO $pdo, private readonly EventRepo $events)
    {
    }

    /** Replace the whole event state. Returns the new revision. */
    public function applySnapshot(int $eventId, array $p): int
    {
        return Db::transaction($this->pdo, function () use ($eventId, $p) {
            foreach (self::TABLES as $table) {
                $this->pdo->prepare("DELETE FROM $table WHERE event_id = ?")->execute([$eventId]);
            }
            $this->upsertAll($eventId, $p);
            return $this->events->touch($eventId, $p['plugin_version']);
        });
    }

    /** Apply deletions then upserts. Returns the new revision. */
    public function applyDelta(int $eventId, array $p): int
    {
        return Db::transaction($this->pdo, function () use ($eventId, $p) {
            foreach ($p['deleted']['classes'] as $id) {
                $this->deleteClass($eventId, $id);
            }
            foreach ($p['deleted']['heats'] as $id) {
                $this->deleteHeat($eventId, $id);
            }
            foreach ($p['deleted']['races'] as $id) {
                $this->deleteRace($eventId, $id);
            }
            foreach ($p['deleted']['pilots'] as $id) {
                $this->exec('DELETE FROM pilots WHERE event_id = ? AND rh_id = ?', [$eventId, $id]);
            }
            $this->upsertAll($eventId, $p);
            return $this->events->touch($eventId, $p['plugin_version']);
        });
    }

    private function upsertAll(int $eventId, array $p): void
    {
        foreach ($p['classes'] ?? [] as $c) {
            $this->upsertClass($eventId, $c);
        }
        foreach ($p['pilots'] ?? [] as $pilot) {
            $this->exec('DELETE FROM pilots WHERE event_id = ? AND rh_id = ?', [$eventId, $pilot['id']]);
            $this->exec(
                'INSERT INTO pilots (event_id, rh_id, callsign, name, color) VALUES (?, ?, ?, ?, ?)',
                [$eventId, $pilot['id'], $pilot['callsign'], $pilot['name'], $pilot['color']]
            );
        }
        foreach ($p['heats'] ?? [] as $h) {
            $this->upsertHeat($eventId, $h);
        }
        foreach ($p['races'] ?? [] as $r) {
            $this->upsertRace($eventId, $r);
        }
        if ($p['live'] !== null) {
            $l = $p['live'];
            $this->events->setLive($eventId, $l['current_heat_id'], $l['state'], $l['updated_at']);
        }
    }

    private function upsertClass(int $eventId, array $c): void
    {
        $this->exec('DELETE FROM classes WHERE event_id = ? AND rh_id = ?', [$eventId, $c['id']]);
        $this->exec(
            'INSERT INTO classes (event_id, rh_id, name, kind, format, sort_order, ranking_label) VALUES (?, ?, ?, ?, ?, ?, ?)',
            [$eventId, $c['id'], $c['name'], $c['kind'], $c['format'], $c['order'], $c['ranking_label']]
        );
        if ($c['ranking'] !== null) {
            $this->exec('DELETE FROM rankings WHERE event_id = ? AND class_rh_id = ?', [$eventId, $c['id']]);
            foreach ($c['ranking'] as $r) {
                $this->exec(
                    'INSERT INTO rankings (event_id, class_rh_id, pilot_rh_id, position, metric) VALUES (?, ?, ?, ?, ?)',
                    [$eventId, $c['id'], $r['pilot_id'], $r['position'], $r['metric']]
                );
            }
        }
    }

    private function upsertHeat(int $eventId, array $h): void
    {
        $this->exec('DELETE FROM heats WHERE event_id = ? AND rh_id = ?', [$eventId, $h['id']]);
        $this->exec('DELETE FROM slots WHERE event_id = ? AND heat_rh_id = ?', [$eventId, $h['id']]);
        $this->exec(
            'INSERT INTO heats (event_id, rh_id, class_rh_id, name, sort_order, status) VALUES (?, ?, ?, ?, ?, ?)',
            [$eventId, $h['id'], $h['class_id'], $h['name'], $h['order'], $h['status']]
        );
        foreach ($h['slots'] as $s) {
            $this->exec(
                'INSERT INTO slots (event_id, heat_rh_id, node_index, pilot_rh_id, freq_label, freq_mhz, seed_type, seed_rh_id, seed_rank)
                 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)',
                [
                    $eventId, $h['id'], $s['node'], $s['pilot_id'],
                    $s['freq']['label'] ?? null, $s['freq']['mhz'] ?? null,
                    $s['seed']['type'] ?? null, $s['seed']['id'] ?? null, $s['seed']['rank'] ?? null,
                ]
            );
        }
    }

    private function upsertRace(int $eventId, array $r): void
    {
        $this->deleteRace($eventId, $r['id']);
        $this->exec(
            'INSERT INTO races (event_id, rh_id, heat_rh_id, class_rh_id, round_no, started_at) VALUES (?, ?, ?, ?, ?, ?)',
            [$eventId, $r['id'], $r['heat_id'], $r['class_id'], $r['round'], $r['started_at']]
        );
        foreach ($r['results'] as $res) {
            $this->exec(
                'INSERT INTO results (event_id, race_rh_id, pilot_rh_id, position, laps_json, total_ms, best_lap_ms) VALUES (?, ?, ?, ?, ?, ?, ?)',
                [
                    $eventId, $r['id'], $res['pilot_id'], $res['position'],
                    json_encode($res['laps'], JSON_THROW_ON_ERROR), $res['total_ms'], $res['best_lap_ms'],
                ]
            );
        }
    }

    private function deleteClass(int $eventId, int $classId): void
    {
        $stmt = $this->pdo->prepare('SELECT rh_id FROM heats WHERE event_id = ? AND class_rh_id = ?');
        $stmt->execute([$eventId, $classId]);
        foreach ($stmt->fetchAll(PDO::FETCH_COLUMN) as $heatId) {
            $this->deleteHeat($eventId, (int) $heatId);
        }
        $this->exec('DELETE FROM rankings WHERE event_id = ? AND class_rh_id = ?', [$eventId, $classId]);
        $this->exec('DELETE FROM classes WHERE event_id = ? AND rh_id = ?', [$eventId, $classId]);
    }

    private function deleteHeat(int $eventId, int $heatId): void
    {
        $this->exec(
            'DELETE FROM results WHERE event_id = ? AND race_rh_id IN (SELECT rh_id FROM races WHERE event_id = ? AND heat_rh_id = ?)',
            [$eventId, $eventId, $heatId]
        );
        $this->exec('DELETE FROM races WHERE event_id = ? AND heat_rh_id = ?', [$eventId, $heatId]);
        $this->exec('DELETE FROM slots WHERE event_id = ? AND heat_rh_id = ?', [$eventId, $heatId]);
        $this->exec('DELETE FROM heats WHERE event_id = ? AND rh_id = ?', [$eventId, $heatId]);
    }

    private function deleteRace(int $eventId, int $raceId): void
    {
        $this->exec('DELETE FROM results WHERE event_id = ? AND race_rh_id = ?', [$eventId, $raceId]);
        $this->exec('DELETE FROM races WHERE event_id = ? AND rh_id = ?', [$eventId, $raceId]);
    }

    private function exec(string $sql, array $params): void
    {
        $stmt = $this->stmts[$sql] ??= $this->pdo->prepare($sql);
        $stmt->execute($params);
    }
}
