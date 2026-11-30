// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

//! Certificate material NVOS imports.
//!
//! Clients upload PEM files over SFTP and then import them by `file://` URI.
//! NVOS reports each certificate's subject, issuer and validity.

use std::path::{Path, PathBuf};

use chrono::{DateTime, SecondsFormat, Utc};
use rustls::pki_types::pem::PemObject;
use rustls::pki_types::{PrivateKeyDer, pem};
use x509_parser::pem::Pem;

/// What NVOS reports about a certificate.
#[derive(Clone, Debug, PartialEq, Eq)]
pub struct CertificateInfo {
    pub subject: String,
    pub issuer: String,
    /// RFC 3339, as RMS requires.
    pub valid_from: String,
    /// RFC 3339, as RMS requires.
    pub valid_to: String,
}

/// An import NVOS refuses.
#[derive(Debug, thiserror::Error)]
pub enum CertificateError {
    #[error("unsupported certificate uri {0}; only file:// is supported")]
    UnsupportedUri(String),
    #[error("cannot read {path}: {source}")]
    Read {
        path: PathBuf,
        #[source]
        source: std::io::Error,
    },
    #[error("{0} contains no PEM certificate")]
    NoCertificate(String),
    #[error("{what} is not a valid certificate: {detail}")]
    Invalid { what: String, detail: String },
    #[error("{0} contains no PEM private key")]
    NoPrivateKey(String),
}

/// Reads the file a `file://` URI names.
pub fn read_uri(uri: &str) -> Result<String, CertificateError> {
    let path = uri
        .strip_prefix("file://")
        .filter(|path| path.starts_with('/'))
        .ok_or_else(|| CertificateError::UnsupportedUri(uri.to_string()))?;
    std::fs::read_to_string(Path::new(path)).map_err(|source| CertificateError::Read {
        path: PathBuf::from(path),
        source,
    })
}

/// Describes the first certificate of a PEM chain.
pub fn inspect(pem: &str, what: &str) -> Result<CertificateInfo, CertificateError> {
    let block = Pem::iter_from_buffer(pem.as_bytes())
        .find_map(|block| block.ok().filter(|block| block.label == "CERTIFICATE"))
        .ok_or_else(|| CertificateError::NoCertificate(what.to_string()))?;
    let invalid = |detail: String| CertificateError::Invalid {
        what: what.to_string(),
        detail,
    };
    let certificate = block
        .parse_x509()
        .map_err(|error| invalid(error.to_string()))?;
    let validity = certificate.validity();
    Ok(CertificateInfo {
        subject: certificate.subject().to_string(),
        issuer: certificate.issuer().to_string(),
        valid_from: rfc3339(validity.not_before.timestamp()).map_err(invalid)?,
        valid_to: rfc3339(validity.not_after.timestamp()).map_err(invalid)?,
    })
}

/// Checks that `pem` holds a private key.
pub fn check_private_key(pem: &str, what: &str) -> Result<(), CertificateError> {
    match PrivateKeyDer::from_pem_slice(pem.as_bytes()) {
        Ok(_) => Ok(()),
        Err(pem::Error::NoItemsFound) => Err(CertificateError::NoPrivateKey(what.to_string())),
        Err(error) => Err(CertificateError::Invalid {
            what: what.to_string(),
            detail: error.to_string(),
        }),
    }
}

fn rfc3339(seconds: i64) -> Result<String, String> {
    DateTime::<Utc>::from_timestamp(seconds, 0)
        .map(|time| time.to_rfc3339_opts(SecondsFormat::Secs, true))
        .ok_or_else(|| format!("validity time {seconds} is out of range"))
}

#[cfg(test)]
mod tests {
    use super::*;

    fn self_signed() -> (String, String) {
        let rcgen::CertifiedKey { cert, signing_key } =
            rcgen::generate_simple_self_signed(vec!["switch-1.nvl.example".to_string()]).unwrap();
        (cert.pem(), signing_key.serialize_pem())
    }

    #[test]
    fn reports_rfc3339_validity() {
        let (cert, key) = self_signed();
        let info = inspect(&cert, "client.pem").unwrap();
        assert!(info.valid_to.ends_with('Z'), "{}", info.valid_to);
        assert!(DateTime::parse_from_rfc3339(&info.valid_to).is_ok());
        assert!(info.subject.contains("CN="), "{}", info.subject);
        check_private_key(&key, "client.key").unwrap();
    }

    #[test]
    fn rejects_non_file_uris_and_missing_material() {
        assert!(matches!(
            read_uri("https://example/ca.pem"),
            Err(CertificateError::UnsupportedUri(_))
        ));
        assert!(matches!(
            read_uri("file://relative/ca.pem"),
            Err(CertificateError::UnsupportedUri(_))
        ));
        assert!(matches!(
            read_uri("file:///nonexistent/ca.pem"),
            Err(CertificateError::Read { .. })
        ));
        assert!(matches!(
            inspect("not pem", "ca.pem"),
            Err(CertificateError::NoCertificate(_))
        ));
        let (cert, _) = self_signed();
        assert!(matches!(
            check_private_key(&cert, "client.key"),
            Err(CertificateError::NoPrivateKey(_))
        ));
    }

    #[test]
    fn rejects_malformed_private_key_pem() {
        let malformed = "-----BEGIN PRIVATE KEY-----\n%%%\n-----END PRIVATE KEY-----\n";
        assert!(matches!(
            check_private_key(malformed, "client.key"),
            Err(CertificateError::Invalid { .. })
        ));
    }
}
