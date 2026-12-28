use thiserror::Error;

/// Typed domain errors returned by adapters and use cases so the TUI layer
/// can render styled error banners without inspecting opaque strings.
#[derive(Debug, Error)]
pub enum DomainError {
    #[error("connection to {service} failed: {message}")]
    Connection { service: String, message: String },

    #[error("invalid configuration: {0}")]
    InvalidConfig(String),

    #[error("resource not found: {0}")]
    NotFound(String),

    #[error("validation error: {0}")]
    Validation(String),

    #[error("{0}")]
    Operation(String),

    #[error("io error: {0}")]
    Io(#[from] std::io::Error),
}

impl DomainError {
    pub fn connection(service: impl Into<String>, err: impl std::fmt::Display) -> Self {
        Self::Connection {
            service: service.into(),
            message: err.to_string(),
        }
    }

    pub fn operation(msg: impl Into<String>) -> Self {
        Self::Operation(msg.into())
    }
}

pub type DomainResult<T> = Result<T, DomainError>;

/// Health status of each AWS service checked in the background.
#[derive(Debug, Clone, Copy, Default, PartialEq, Eq)]
pub struct ServiceHealth {
    pub s3: bool,
    pub sqs: bool,
    pub sns: bool,
    pub secrets: bool,
    pub cloudwatch: bool,
    pub eventbridge: bool,
}

impl ServiceHealth {
    pub fn all_ok(&self) -> bool {
        self.s3 && self.sqs && self.sns && self.secrets
    }

    pub fn is_up(&self, service: &str) -> bool {
        match service.to_ascii_lowercase().as_str() {
            "s3" => self.s3,
            "sqs" => self.sqs,
            "sns" => self.sns,
            "secrets" => self.secrets,
            "cloudwatch" => self.cloudwatch,
            "eventbridge" => self.eventbridge,
            _ => false,
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn service_health_all_ok_checks_core_four() {
        let mut h = ServiceHealth::default();
        assert!(!h.all_ok());
        h.s3 = true;
        h.sqs = true;
        h.sns = true;
        h.secrets = true;
        assert!(h.all_ok());
        assert!(h.is_up("S3"));
        assert!(!h.is_up("cloudwatch"));
    }

    #[test]
    fn connection_error_formats_clearly() {
        let err = DomainError::connection("S3", "connection refused");
        assert_eq!(
            err.to_string(),
            "connection to S3 failed: connection refused"
        );
    }
}
