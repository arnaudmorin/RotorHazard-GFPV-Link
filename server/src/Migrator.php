<?php
declare(strict_types=1);

namespace GfpvLink;

use PDO;

/** Applies migrations/<driver>/*.sql in name order, tracked in schema_migrations. */
final class Migrator
{
    /** @return string[] names of the migrations applied by this call */
    public static function run(PDO $pdo): array
    {
        $pdo->exec('CREATE TABLE IF NOT EXISTS schema_migrations (name VARCHAR(190) NOT NULL PRIMARY KEY, applied_at VARCHAR(32) NOT NULL)');
        $done = $pdo->query('SELECT name FROM schema_migrations')->fetchAll(PDO::FETCH_COLUMN);

        $files = glob(dirname(__DIR__) . '/migrations/' . Db::driver($pdo) . '/*.sql') ?: [];
        sort($files);
        $applied = [];
        foreach ($files as $file) {
            $name = basename($file);
            if (in_array($name, $done, true)) {
                continue;
            }
            // Statements end with ";" at end of line; migrations contain no procedures.
            $sql = (string) preg_replace('/^\s*--.*$/m', '', (string) file_get_contents($file));
            foreach (preg_split('/;\s*$/m', $sql) ?: [] as $statement) {
                if (trim($statement) !== '') {
                    $pdo->exec($statement);
                }
            }
            $pdo->prepare('INSERT INTO schema_migrations (name, applied_at) VALUES (?, ?)')->execute([$name, Db::now()]);
            $applied[] = $name;
        }
        return $applied;
    }
}
