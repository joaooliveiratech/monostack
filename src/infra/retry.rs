use std::future::Future;
use std::time::Duration;

use rand::Rng;

/// Configuration for exponential backoff retry loops.
#[derive(Debug, Clone, Copy)]
pub struct RetryConfig {
    pub max_attempts: usize,
    pub initial_wait: Duration,
    pub max_wait: Duration,
    pub multiplier: f64,
}

impl Default for RetryConfig {
    fn default() -> Self {
        Self {
            max_attempts: 3,
            initial_wait: Duration::from_millis(500),
            max_wait: Duration::from_secs(5),
            multiplier: 2.0,
        }
    }
}

/// Executes an async operation with exponential backoff and ±10% jitter
/// whenever the returned error is classified as transient/retryable.
pub async fn retry_async<F, Fut, T, E>(cfg: RetryConfig, mut op: F) -> Result<T, E>
where
    F: FnMut() -> Fut,
    Fut: Future<Output = Result<T, E>>,
    E: std::fmt::Display,
{
    let max_attempts = cfg.max_attempts.max(1);
    let mut wait = if cfg.initial_wait.is_zero() {
        Duration::from_millis(500)
    } else {
        cfg.initial_wait
    };
    let max_wait = if cfg.max_wait.is_zero() {
        Duration::from_secs(5)
    } else {
        cfg.max_wait
    };
    let multiplier = if cfg.multiplier <= 0.0 {
        2.0
    } else {
        cfg.multiplier
    };

    let mut attempt = 0;
    loop {
        match op().await {
            Ok(val) => return Ok(val),
            Err(err) => {
                attempt += 1;
                if attempt >= max_attempts || !is_retryable_message(&err.to_string()) {
                    return Err(err);
                }

                let jitter_factor = rand::thread_rng().gen_range(0.9..=1.1);
                let sleep_duration = wait.mul_f64(jitter_factor);
                tokio::time::sleep(sleep_duration).await;

                let next = wait.mul_f64(multiplier);
                wait = next.min(max_wait);
            }
        }
    }
}

pub fn is_retryable_message(msg: &str) -> bool {
    let lower = msg.to_ascii_lowercase();
    if lower.contains("canceled") || lower.contains("cancelled") {
        return false;
    }

    // Timeouts
    if lower.contains("timeout")
        || lower.contains("timed out")
        || lower.contains("deadline")
        // Connection resets / refused / DNS
        || lower.contains("connection refused")
        || lower.contains("no such host")
        || lower.contains("connection reset")
        || lower.contains("broken pipe")
        // AWS throttling
        || lower.contains("throttl")
        || lower.contains("requestlimitexceeded")
        || lower.contains("toomanyrequestsexception")
        || lower.contains("provisionedthroughputexceeded")
        || lower.contains("slowdown")
        || lower.contains("priorrequestnotcomplete")
        // Transient server errors
        || lower.contains("internalerror")
        || lower.contains("internalfailure")
        || lower.contains("serviceunavailable")
        || lower.contains("503")
        || lower.contains("502")
        || lower.contains("504")
    {
        return true;
    }

    false
}

#[cfg(test)]
mod tests {
    use std::sync::Arc;
    use std::sync::atomic::{AtomicUsize, Ordering};

    use super::*;

    #[tokio::test]
    async fn retries_transient_errors_and_succeeds() {
        let attempts = Arc::new(AtomicUsize::new(0));
        let counter = Arc::clone(&attempts);
        let cfg = RetryConfig {
            max_attempts: 3,
            initial_wait: Duration::from_millis(5),
            max_wait: Duration::from_millis(20),
            multiplier: 2.0,
        };

        let result: Result<&str, &str> = retry_async(cfg, move || {
            let c = Arc::clone(&counter);
            async move {
                let n = c.fetch_add(1, Ordering::SeqCst);
                if n < 2 {
                    Err("ServiceUnavailable 503")
                } else {
                    Ok("ok")
                }
            }
        })
        .await;

        assert_eq!(result, Ok("ok"));
        assert_eq!(attempts.load(Ordering::SeqCst), 3);
    }

    #[tokio::test]
    async fn does_not_retry_non_retryable_errors() {
        let attempts = Arc::new(AtomicUsize::new(0));
        let counter = Arc::clone(&attempts);
        let cfg = RetryConfig {
            max_attempts: 3,
            initial_wait: Duration::from_millis(5),
            max_wait: Duration::from_millis(20),
            multiplier: 2.0,
        };

        let result: Result<(), &str> = retry_async(cfg, move || {
            let c = Arc::clone(&counter);
            async move {
                c.fetch_add(1, Ordering::SeqCst);
                Err("AccessDeniedException")
            }
        })
        .await;

        assert!(result.is_err());
        assert_eq!(attempts.load(Ordering::SeqCst), 1);
    }

    #[test]
    fn classifies_retryable_messages() {
        assert!(is_retryable_message("connection refused"));
        assert!(is_retryable_message("ThrottlingException"));
        assert!(is_retryable_message("HTTP 503 ServiceUnavailable"));
        assert!(!is_retryable_message("NoSuchBucket"));
        assert!(!is_retryable_message("context canceled"));
    }
}
