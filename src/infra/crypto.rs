use std::process::Command;
use std::sync::OnceLock;

use aes_gcm::aead::{Aead, KeyInit};
use aes_gcm::{Aes256Gcm, Nonce};
use base64::Engine;
use base64::engine::general_purpose::STANDARD;
use rand::RngCore;
use sha2::{Digest, Sha256};

use crate::domain::error::{DomainError, DomainResult};

static MACHINE_KEY: OnceLock<[u8; 32]> = OnceLock::new();

fn machine_key() -> &'static [u8; 32] {
    MACHINE_KEY.get_or_init(compute_machine_key)
}

/// Computes a deterministic 32-byte machine key compatible with the Go implementation.
fn compute_machine_key() -> [u8; 32] {
    #[cfg(target_os = "macos")]
    {
        if let Ok(output) = Command::new("ioreg")
            .args(["-rd1", "-c", "IOPlatformExpertDevice"])
            .output()
            && output.status.success()
            && output.stdout.len() > 32
        {
            return Sha256::digest(&output.stdout).into();
        }
    }

    #[cfg(target_os = "linux")]
    {
        if let Ok(data) = std::fs::read("/etc/machine-id")
            && data.len() > 16
        {
            return Sha256::digest(&data).into();
        }
    }

    let host = std::env::var("HOSTNAME")
        .or_else(|_| std::env::var("HOST"))
        .unwrap_or_default();
    let mut hasher = Sha256::new();
    hasher.update(host.as_bytes());
    hasher.update(b"monostack-salt-v1");
    hasher.finalize().into()
}

/// Encrypts `plaintext` with AES-256-GCM using the machine-derived key and
/// returns base64(nonce || ciphertext || tag).
pub fn encrypt(plaintext: &[u8]) -> DomainResult<String> {
    let cipher = Aes256Gcm::new_from_slice(machine_key())
        .map_err(|e| DomainError::operation(format!("failed to create cipher: {e}")))?;

    let mut nonce_bytes = [0u8; 12];
    rand::thread_rng().fill_bytes(&mut nonce_bytes);
    let nonce = Nonce::from_slice(&nonce_bytes);

    let ciphertext = cipher
        .encrypt(nonce, plaintext)
        .map_err(|e| DomainError::operation(format!("failed to encrypt: {e}")))?;

    let mut combined = Vec::with_capacity(nonce_bytes.len() + ciphertext.len());
    combined.extend_from_slice(&nonce_bytes);
    combined.extend_from_slice(&ciphertext);

    Ok(STANDARD.encode(combined))
}

/// Decrypts a base64-encoded AES-256-GCM payload created by `encrypt`.
pub fn decrypt(encoded: &str) -> DomainResult<Vec<u8>> {
    let raw = STANDARD
        .decode(encoded)
        .map_err(|e| DomainError::operation(format!("failed to decode ciphertext: {e}")))?;

    if raw.len() < 12 {
        return Err(DomainError::operation("ciphertext too short"));
    }

    let (nonce_bytes, ciphertext) = raw.split_at(12);
    let cipher = Aes256Gcm::new_from_slice(machine_key())
        .map_err(|e| DomainError::operation(format!("failed to create cipher: {e}")))?;
    let nonce = Nonce::from_slice(nonce_bytes);

    cipher
        .decrypt(nonce, ciphertext)
        .map_err(|e| DomainError::operation(format!("failed to decrypt: {e}")))
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn round_trip_encrypt_decrypt() {
        let secret = b"AKIAIOSFODNN7EXAMPLE";
        let enc = encrypt(secret).expect("encrypt should succeed");
        assert_ne!(enc.as_bytes(), secret);

        let dec = decrypt(&enc).expect("decrypt should succeed");
        assert_eq!(dec, secret);
    }

    #[test]
    fn encrypt_uses_random_nonce() {
        let a = encrypt(b"same-secret").unwrap();
        let b = encrypt(b"same-secret").unwrap();
        assert_ne!(a, b);
    }

    #[test]
    fn decrypt_rejects_invalid_data() {
        assert!(decrypt("not-base64!!!").is_err());
        assert!(decrypt(&STANDARD.encode(b"short")).is_err());
    }
}
