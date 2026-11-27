<?php
declare(strict_types=1);

namespace GfpvLink\Http;

/** Thrown anywhere in request handling; turned into a JSON error response by App. */
final class HttpError extends \RuntimeException
{
    public function __construct(
        public readonly int $status,
        public readonly string $errorCode,
        string $message,
    ) {
        parent::__construct($message);
    }
}
