<?php
declare(strict_types=1);

namespace GfpvLink\Sync;

use GfpvLink\Http\HttpError;

/**
 * Validates and normalizes push payloads (docs/protocol.md).
 * Output arrays always contain every documented key, so writers never need isset().
 */
final class PayloadValidator
{
    private const MAX_STR = 120;
    private const LIMITS = [
        'classes' => 500, 'pilots' => 2000, 'heats' => 5000, 'races' => 10000,
        'slots' => 16, 'results' => 16, 'laps' => 500, 'ranking' => 2000, 'deleted' => 10000,
    ];
    private const KINDS = ['qualifier', 'bracket', 'other'];
    private const HEAT_STATUSES = ['planned', 'projected', 'confirmed'];
    private const LIVE_STATES = ['idle', 'staging', 'racing', 'done'];
    private const SEED_TYPES = ['heat', 'class'];

    /** @return array normalized payload */
    public function validate(mixed $payload, bool $snapshot): array
    {
        if (!is_array($payload) || array_is_list($payload)) {
            $this->fail('', 'payload must be an object');
        }
        $protocol = $payload['protocol'] ?? null;
        if ($protocol !== 2) {
            $this->fail('protocol', 'must be 2');
        }

        $out = [
            'plugin_version' => $this->optStr($payload, 'plugin_version', 'plugin_version', 32),
            'classes' => null, 'pilots' => null, 'heats' => null, 'races' => null,
            'deleted' => ['classes' => [], 'heats' => [], 'races' => [], 'pilots' => []],
            'live' => null,
        ];

        foreach (['classes', 'pilots', 'heats', 'races', 'live'] as $key) {
            if ($snapshot && !array_key_exists($key, $payload)) {
                $this->fail($key, 'required in a snapshot');
            }
        }

        if (array_key_exists('classes', $payload)) {
            $out['classes'] = $this->list($payload['classes'], 'classes', fn($c, $p) => $this->classItem($c, $p));
        }
        if (array_key_exists('pilots', $payload)) {
            $out['pilots'] = $this->list($payload['pilots'], 'pilots', fn($c, $p) => $this->pilotItem($c, $p));
        }
        if (array_key_exists('heats', $payload)) {
            $out['heats'] = $this->list($payload['heats'], 'heats', fn($c, $p) => $this->heatItem($c, $p));
        }
        if (array_key_exists('races', $payload)) {
            $out['races'] = $this->list($payload['races'], 'races', fn($c, $p) => $this->raceItem($c, $p));
        }
        if (array_key_exists('live', $payload)) {
            $out['live'] = $this->liveItem($payload['live'], 'live');
        }
        if (array_key_exists('deleted', $payload)) {
            if ($snapshot) {
                $this->fail('deleted', 'not allowed in a snapshot');
            }
            $d = $this->obj($payload['deleted'], 'deleted');
            foreach (array_keys($out['deleted']) as $key) {
                if (array_key_exists($key, $d)) {
                    $out['deleted'][$key] = $this->list($d[$key], "deleted.$key", fn($v, $p) => $this->int($v, $p), 'deleted');
                }
            }
        }

        foreach (['classes', 'pilots', 'heats', 'races'] as $key) {
            if ($out[$key] !== null) {
                $this->assertUniqueIds($out[$key], $key);
            }
        }

        return $out;
    }

    private function classItem(mixed $v, string $p): array
    {
        $o = $this->obj($v, $p);
        $c = [
            'id' => $this->int($o['id'] ?? null, "$p.id"),
            'name' => $this->str($o['name'] ?? null, "$p.name"),
            'kind' => $this->enum($o['kind'] ?? null, "$p.kind", self::KINDS),
            'format' => $this->optStr($o, 'format', "$p.format", 32),
            'order' => $this->optInt($o, 'order', "$p.order") ?? 0,
            'ranking_label' => $this->optStr($o, 'ranking_label', "$p.ranking_label"),
            'ranking' => null,
        ];
        if (array_key_exists('ranking', $o) && $o['ranking'] !== null) {
            $c['ranking'] = $this->list($o['ranking'], "$p.ranking", function ($r, $rp) {
                $r = $this->obj($r, $rp);
                return [
                    'pilot_id' => $this->int($r['pilot_id'] ?? null, "$rp.pilot_id"),
                    'position' => $this->int($r['position'] ?? null, "$rp.position"),
                    'metric' => $this->optStr($r, 'metric', "$rp.metric"),
                ];
            }, 'ranking');
            $this->assertUniqueIds($c['ranking'], "$p.ranking", 'pilot_id');
        }
        return $c;
    }

    private function pilotItem(mixed $v, string $p): array
    {
        $o = $this->obj($v, $p);
        $color = $this->optStr($o, 'color', "$p.color", 16);
        if ($color !== null && !preg_match('/^#[0-9a-fA-F]{3,8}$/', $color)) {
            $this->fail("$p.color", 'must be a #hex color');
        }
        return [
            'id' => $this->int($o['id'] ?? null, "$p.id"),
            'callsign' => $this->str($o['callsign'] ?? null, "$p.callsign"),
            'name' => $this->optStr($o, 'name', "$p.name"),
            'color' => $color,
        ];
    }

    private function heatItem(mixed $v, string $p): array
    {
        $o = $this->obj($v, $p);
        $slots = $this->list($o['slots'] ?? [], "$p.slots", function ($s, $sp) {
            $s = $this->obj($s, $sp);
            $freq = null;
            if (isset($s['freq'])) {
                $f = $this->obj($s['freq'], "$sp.freq");
                $freq = [
                    'label' => $this->optStr($f, 'label', "$sp.freq.label", 8),
                    'mhz' => $this->optInt($f, 'mhz', "$sp.freq.mhz"),
                ];
            }
            $seed = null;
            if (isset($s['seed'])) {
                $sd = $this->obj($s['seed'], "$sp.seed");
                $seed = [
                    'type' => $this->enum($sd['type'] ?? null, "$sp.seed.type", self::SEED_TYPES),
                    'id' => $this->int($sd['id'] ?? null, "$sp.seed.id"),
                    'rank' => $this->int($sd['rank'] ?? null, "$sp.seed.rank"),
                ];
            }
            return [
                'node' => $this->int($s['node'] ?? null, "$sp.node"),
                'pilot_id' => $this->optInt($s, 'pilot_id', "$sp.pilot_id"),
                'freq' => $freq,
                'seed' => $seed,
            ];
        }, 'slots');
        $this->assertUniqueIds($slots, "$p.slots", 'node');

        return [
            'id' => $this->int($o['id'] ?? null, "$p.id"),
            'class_id' => $this->optInt($o, 'class_id', "$p.class_id"),
            'name' => $this->str($o['name'] ?? null, "$p.name"),
            'order' => $this->optInt($o, 'order', "$p.order") ?? 0,
            'status' => $this->enum($o['status'] ?? 'planned', "$p.status", self::HEAT_STATUSES),
            'slots' => $slots,
        ];
    }

    private function raceItem(mixed $v, string $p): array
    {
        $o = $this->obj($v, $p);
        $results = $this->list($o['results'] ?? [], "$p.results", function ($r, $rp) {
            $r = $this->obj($r, $rp);
            return [
                'pilot_id' => $this->int($r['pilot_id'] ?? null, "$rp.pilot_id"),
                'position' => $this->optInt($r, 'position', "$rp.position"),
                'laps' => $this->list($r['laps'] ?? [], "$rp.laps", fn($l, $lp) => $this->int($l, $lp), 'laps'),
                'total_ms' => $this->optInt($r, 'total_ms', "$rp.total_ms"),
                'best_lap_ms' => $this->optInt($r, 'best_lap_ms', "$rp.best_lap_ms"),
            ];
        }, 'results');
        $this->assertUniqueIds($results, "$p.results", 'pilot_id');

        return [
            'id' => $this->int($o['id'] ?? null, "$p.id"),
            'heat_id' => $this->int($o['heat_id'] ?? null, "$p.heat_id"),
            'class_id' => $this->optInt($o, 'class_id', "$p.class_id"),
            'round' => $this->optInt($o, 'round', "$p.round") ?? 0,
            'started_at' => $this->optInt($o, 'started_at', "$p.started_at"),
            'results' => $results,
        ];
    }

    private function liveItem(mixed $v, string $p): array
    {
        $o = $this->obj($v, $p);
        return [
            'current_heat_id' => $this->optInt($o, 'current_heat_id', "$p.current_heat_id"),
            'state' => $this->enum($o['state'] ?? 'idle', "$p.state", self::LIVE_STATES),
            'updated_at' => $this->optInt($o, 'updated_at', "$p.updated_at"),
        ];
    }

    // --- primitives -------------------------------------------------------

    private function list(mixed $v, string $p, callable $item, ?string $limitKey = null): array
    {
        if (!is_array($v) || !array_is_list($v)) {
            $this->fail($p, 'must be an array');
        }
        $limit = self::LIMITS[$limitKey ?? $p] ?? 1000;
        if (count($v) > $limit) {
            $this->fail($p, "too many items (max $limit)");
        }
        $out = [];
        foreach ($v as $i => $el) {
            $out[] = $item($el, "{$p}[$i]");
        }
        return $out;
    }

    private function obj(mixed $v, string $p): array
    {
        if (!is_array($v) || ($v !== [] && array_is_list($v))) {
            $this->fail($p, 'must be an object');
        }
        return $v;
    }

    private function int(mixed $v, string $p): int
    {
        if (!is_int($v)) {
            $this->fail($p, 'must be an integer');
        }
        return $v;
    }

    private function optInt(array $o, string $key, string $p): ?int
    {
        $v = $o[$key] ?? null;
        return $v === null ? null : $this->int($v, $p);
    }

    private function str(mixed $v, string $p, int $max = self::MAX_STR): string
    {
        if (!is_string($v)) {
            $this->fail($p, 'must be a string');
        }
        $v = trim($v);
        if ($v === '') {
            $this->fail($p, 'must not be empty');
        }
        if (preg_match_all('/./su', $v) > $max) {
            $this->fail($p, "too long (max $max)");
        }
        return $v;
    }

    private function optStr(array $o, string $key, string $p, int $max = self::MAX_STR): ?string
    {
        $v = $o[$key] ?? null;
        if ($v === null || $v === '') {
            return null;
        }
        return $this->str($v, $p, $max);
    }

    private function enum(mixed $v, string $p, array $allowed): string
    {
        if (!is_string($v) || !in_array($v, $allowed, true)) {
            $this->fail($p, 'must be one of ' . implode(', ', $allowed));
        }
        return $v;
    }

    private function assertUniqueIds(array $items, string $p, string $key = 'id'): void
    {
        $seen = [];
        foreach ($items as $i => $it) {
            $id = $it[$key];
            if (isset($seen[$id])) {
                $this->fail("{$p}[$i].$key", "duplicate $key $id");
            }
            $seen[$id] = true;
        }
    }

    private function fail(string $path, string $why): never
    {
        throw new HttpError(422, 'invalid', ($path === '' ? '' : "$path: ") . $why);
    }
}
