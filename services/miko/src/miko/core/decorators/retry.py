from functools import wraps
import asyncio
import random
import math


class APIError(Exception):
    def __init__(self, status_code: int) -> None:
        self.status_code = status_code
        super().__init__(f"HTTP: {status_code}")


def retry_delay(
    attempt: int,
    delay: float = 0.5,
    max_delay: float = 1.5,
) -> float:
    capped = min(max_delay, delay * (2**attempt))
    return random.uniform(0, capped)


def retry_on_api_errors(
    max_attempts: int = 3,
    delay: float = 0.5,
    max_delay: float = 1.5,
):
    if max_attempts < 1:
        raise ValueError("max_attempts must be at least 1")

    if delay < 0:
        raise ValueError("delay must be non-negative")

    if max_delay < 0:
        raise ValueError("max_delay must be non-negative")

    if max_delay < delay:
        raise ValueError("max_delay must be greater than or equal to delay")

    if not math.isfinite(delay):
        raise ValueError("delay must be finite")

    if not math.isfinite(max_delay):
        raise ValueError("max_delay must be finite")

    def decorator(func):
        @wraps(func)
        async def wrapper(*args, **kwargs):
            for attempt in range(1, max_attempts + 1):
                try:
                    return await func(*args, **kwargs)
                except APIError as err:
                    is_retryable = (
                        err.status_code == 429 or 500 <= err.status_code < 600
                    )
                    if not is_retryable or attempt == max_attempts:
                        raise
                    await asyncio.sleep(retry_delay(attempt - 1, delay, max_delay))

        return wrapper

    return decorator
