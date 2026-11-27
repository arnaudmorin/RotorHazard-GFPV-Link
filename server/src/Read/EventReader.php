<?php
declare(strict_types=1);

namespace GfpvLink\Read;

use PDO;

/**
 * Builds the public event JSON (docs/protocol.md, "Public event") with one query per table.
 */
final class EventReader
{
    public function __construct(private readonly PDO $pdo)
    {
    }

    public function read(array $event): array
    {
        $id = (int) $event['id'];

        $rankings = [];
        foreach ($this->rows('SELECT class_rh_id, pilot_rh_id, position, metric FROM rankings WHERE event_id = ? ORDER BY class_rh_id, position', $id) as $r) {
            $rankings[(int) $r['class_rh_id']][] = [
                'pilot_id' => (int) $r['pilot_rh_id'],
                'position' => (int) $r['position'],
                'metric' => $r['metric'],
            ];
        }

        $classes = [];
        foreach ($this->rows('SELECT * FROM classes WHERE event_id = ? ORDER BY sort_order, rh_id', $id) as $c) {
            $cid = (int) $c['rh_id'];
            $classes[] = [
                'id' => $cid,
                'name' => $c['name'],
                'kind' => $c['kind'],
                'format' => $c['format'],
                'order' => (int) $c['sort_order'],
                'ranking_label' => $c['ranking_label'],
                'ranking' => $rankings[$cid] ?? [],
            ];
        }

        $pilots = [];
        foreach ($this->rows('SELECT * FROM pilots WHERE event_id = ? ORDER BY callsign', $id) as $p) {
            $pilots[] = [
                'id' => (int) $p['rh_id'],
                'callsign' => $p['callsign'],
                'name' => $p['name'],
                'color' => $p['color'],
            ];
        }

        $slots = [];
        foreach ($this->rows('SELECT * FROM slots WHERE event_id = ? ORDER BY heat_rh_id, node_index', $id) as $s) {
            $slots[(int) $s['heat_rh_id']][] = [
                'node' => (int) $s['node_index'],
                'pilot_id' => self::optInt($s['pilot_rh_id']),
                'freq' => $s['freq_label'] === null && $s['freq_mhz'] === null
                    ? null
                    : ['label' => $s['freq_label'], 'mhz' => self::optInt($s['freq_mhz'])],
                'seed' => $s['seed_type'] === null
                    ? null
                    : ['type' => $s['seed_type'], 'id' => (int) $s['seed_rh_id'], 'rank' => (int) $s['seed_rank']],
            ];
        }

        $heats = [];
        foreach ($this->rows('SELECT * FROM heats WHERE event_id = ? ORDER BY sort_order, rh_id', $id) as $h) {
            $hid = (int) $h['rh_id'];
            $heats[] = [
                'id' => $hid,
                'class_id' => self::optInt($h['class_rh_id']),
                'name' => $h['name'],
                'order' => (int) $h['sort_order'],
                'status' => $h['status'],
                'slots' => $slots[$hid] ?? [],
            ];
        }

        $results = [];
        foreach ($this->rows('SELECT * FROM results WHERE event_id = ? ORDER BY race_rh_id, position IS NULL, position, pilot_rh_id', $id) as $r) {
            $results[(int) $r['race_rh_id']][] = [
                'pilot_id' => (int) $r['pilot_rh_id'],
                'position' => self::optInt($r['position']),
                'laps' => json_decode((string) $r['laps_json'], true) ?: [],
                'total_ms' => self::optInt($r['total_ms']),
                'best_lap_ms' => self::optInt($r['best_lap_ms']),
            ];
        }

        $races = [];
        foreach ($this->rows('SELECT * FROM races WHERE event_id = ? ORDER BY rh_id', $id) as $r) {
            $rid = (int) $r['rh_id'];
            $races[] = [
                'id' => $rid,
                'heat_id' => (int) $r['heat_rh_id'],
                'class_id' => self::optInt($r['class_rh_id']),
                'round' => (int) $r['round_no'],
                'started_at' => self::optInt($r['started_at']),
                'results' => $results[$rid] ?? [],
            ];
        }

        return [
            'revision' => (int) $event['revision'],
            'event' => [
                'slug' => $event['slug'],
                'name' => $event['name'],
                'date' => $event['event_date'],
                'status' => $event['status'],
            ],
            'live' => [
                'current_heat_id' => self::optInt($event['current_heat_id']),
                'state' => $event['live_state'],
                'updated_at' => self::optInt($event['live_updated_at']),
            ],
            'classes' => $classes,
            'pilots' => $pilots,
            'heats' => $heats,
            'races' => $races,
        ];
    }

    private function rows(string $sql, int $eventId): array
    {
        $stmt = $this->pdo->prepare($sql);
        $stmt->execute([$eventId]);
        return $stmt->fetchAll();
    }

    private static function optInt(mixed $v): ?int
    {
        return $v === null ? null : (int) $v;
    }
}
