use aws_config::{BehaviorVersion, Region, SdkConfig};
use aws_credential_types::Credentials;
use url::Url;

use crate::domain::config::AwsConfig;
use crate::domain::error::{DomainError, DomainResult};

/// Normalizes an endpoint URL: trims whitespace and trailing slashes, auto-prefixes
/// `http://` for bare loopback addresses (`localhost:4566`, `127.0.0.1:4566`, `[::1]:4566`),
/// and validates `http`/`https` with a non-empty host.
pub fn normalize_endpoint_url(raw: &str) -> DomainResult<String> {
    let trimmed = raw.trim();
    if trimmed.is_empty() {
        return Ok(String::new());
    }

    let candidate = if !trimmed.contains("://") {
        let lower = trimmed.to_ascii_lowercase();
        if lower.starts_with("localhost")
            || lower.starts_with("127.0.0.1")
            || lower.starts_with("[::1]")
        {
            format!("http://{trimmed}")
        } else {
            return Err(DomainError::InvalidConfig(format!(
                "invalid endpoint URL {raw:?}: missing http:// or https:// scheme"
            )));
        }
    } else {
        trimmed.to_string()
    };

    let parsed = Url::parse(&candidate).map_err(|_| {
        DomainError::InvalidConfig(format!(
            "invalid endpoint URL {raw:?}: must be a valid http(s) URL"
        ))
    })?;

    if (parsed.scheme() != "http" && parsed.scheme() != "https") || parsed.host_str().is_none() {
        return Err(DomainError::InvalidConfig(format!(
            "invalid endpoint URL {raw:?}: must be a valid http(s) URL"
        )));
    }

    Ok(parsed.as_str().trim_end_matches('/').to_string())
}

/// Returns `true` when the endpoint points to localhost / loopback.
pub fn is_local_endpoint(raw: &str) -> bool {
    let Ok(normalized) = normalize_endpoint_url(raw) else {
        return false;
    };
    if normalized.is_empty() {
        return false;
    }
    let Ok(parsed) = Url::parse(&normalized) else {
        return false;
    };
    let Some(host) = parsed.host_str() else {
        return false;
    };
    let lower = host.to_ascii_lowercase();
    lower == "localhost"
        || lower == "127.0.0.1"
        || lower == "::1"
        || lower == "[::1]"
        || lower.ends_with(".localhost")
}

/// Builds an AWS SDK `SdkConfig` honoring custom endpoints (LocalStack/MiniStack),
/// shared AWS profiles, and static credentials.
pub async fn build_sdk_config(cfg: &AwsConfig) -> DomainResult<SdkConfig> {
    let endpoint_url = normalize_endpoint_url(&cfg.endpoint_url)?;

    let mut loader = aws_config::defaults(BehaviorVersion::latest());

    let mut region = cfg.region.trim().to_string();
    if region.is_empty() && !endpoint_url.is_empty() {
        region = "us-east-1".to_string();
    }
    if !region.is_empty() {
        loader = loader.region(Region::new(region));
    }

    let aws_profile = cfg.aws_profile.trim();
    if !aws_profile.is_empty() {
        loader = loader.profile_name(aws_profile);
    }

    let mut key_id = cfg.access_key_id.trim().to_string();
    let mut secret_key = cfg.secret_access_key.trim().to_string();
    let session_token = cfg.session_token.trim().to_string();

    if !endpoint_url.is_empty() {
        loader = loader.endpoint_url(endpoint_url);
        if key_id.is_empty() && secret_key.is_empty() && aws_profile.is_empty() {
            key_id = "test".to_string();
            secret_key = "test".to_string();
        }
    }

    if !key_id.is_empty() && !secret_key.is_empty() {
        let token = if session_token.is_empty() {
            None
        } else {
            Some(session_token)
        };
        let creds = Credentials::new(key_id, secret_key, token, None, "monostack");
        loader = loader.credentials_provider(creds);
    }

    Ok(loader.load().await)
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn normalizes_loopback_and_strips_trailing_slash() {
        assert_eq!(
            normalize_endpoint_url("localhost:4566/").unwrap(),
            "http://localhost:4566"
        );
        assert_eq!(
            normalize_endpoint_url("https://s3.custom.dev///").unwrap(),
            "https://s3.custom.dev"
        );
        assert_eq!(normalize_endpoint_url("   ").unwrap(), "");
        assert!(normalize_endpoint_url("example.com:4566").is_err());
    }

    #[test]
    fn detects_local_endpoints() {
        assert!(is_local_endpoint("localhost:4566"));
        assert!(is_local_endpoint("http://127.0.0.1:4566"));
        assert!(is_local_endpoint("http://s3.localhost:4566"));
        assert!(!is_local_endpoint("https://s3.amazonaws.com"));
        assert!(!is_local_endpoint(""));
    }
}
