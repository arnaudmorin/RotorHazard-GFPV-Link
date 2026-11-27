<?php
declare(strict_types=1);

namespace GfpvLink;

final class Log
{
    private static ?string $file = null;

    public static function setFile(?string $file): void
    {
        self::$file = $file;
    }

    public static function write(string $level, string $message, string $event = '-'): void
    {
        if (self::$file === null) {
            return;
        }
        $line = sprintf("[%s] %s [%s] %s\n", gmdate('Y-m-d H:i:s'), strtoupper($level), $event, $message);
        @file_put_contents(self::$file, $line, FILE_APPEND | LOCK_EX);
    }
}
