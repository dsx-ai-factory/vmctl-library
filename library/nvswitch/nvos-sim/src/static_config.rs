// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

//! NMX-C static configuration.
//!
//! The controller keeps its configuration as `key=value` files such as
//! `fm_config`. Clients read and write either individual keys or whole files;
//! both forms address the same entries.

use std::collections::BTreeMap;

use libnmxc::nmxc_model as nmx;

/// Static configuration by file name, then key.
pub type ConfigFiles = BTreeMap<String, BTreeMap<String, String>>;

/// A static configuration write the controller rejects.
#[derive(Debug, PartialEq, Eq, thiserror::Error)]
pub enum StaticConfigError {
    #[error("static configuration request names no configuration")]
    Empty,
    #[error("static configuration entry has no file name")]
    MissingFileName,
    #[error("static configuration entry in {file} has no key")]
    MissingKey { file: String },
    #[error("static configuration file {file} line {line} is not key=value")]
    MalformedLine { file: String, line: usize },
}

impl StaticConfigError {
    pub fn return_code(&self) -> nmx::StReturnCode {
        match self {
            Self::MalformedLine { .. } => nmx::StReturnCode::NmxStNmxControllerInvalidConfigFile,
            Self::Empty | Self::MissingFileName | Self::MissingKey { .. } => {
                nmx::StReturnCode::NmxStBadparam
            }
        }
    }
}

/// The requested keys that are set, each with its value.
pub fn key_values(files: &ConfigFiles, keys: &[nmx::ConfigKey]) -> nmx::ConfigKeyVals {
    nmx::ConfigKeyVals {
        config_key_val: keys
            .iter()
            .filter_map(|requested| {
                let value = files
                    .get(&requested.config_file_name)?
                    .get(&requested.key)?;
                Some(nmx::ConfigKeyVal {
                    config_file_name: requested.config_file_name.clone(),
                    key: requested.key.clone(),
                    value: value.clone(),
                })
            })
            .collect(),
    }
}

/// The requested files rendered as `key=value` lines; a file with no entries
/// is empty.
pub fn file_contents(files: &ConfigFiles, names: &[nmx::ConfigFile]) -> nmx::ConfigFileContents {
    nmx::ConfigFileContents {
        config_file_content: names
            .iter()
            .map(|requested| nmx::ConfigFileContent {
                config_file_name: requested.config_file_name.clone(),
                config_file_content: files
                    .get(&requested.config_file_name)
                    .map(render)
                    .unwrap_or_default(),
            })
            .collect(),
    }
}

/// Applies a write: listed keys are set individually; a file's contents
/// replace the whole file.
pub fn apply(files: &mut ConfigFiles, config: &nmx::StaticConfig) -> Result<(), StaticConfigError> {
    let mut next = files.clone();
    match &config.config {
        None => return Err(StaticConfigError::Empty),
        Some(nmx::static_config::Config::ConfigKeyVals(values)) => {
            if values.config_key_val.is_empty() {
                return Err(StaticConfigError::Empty);
            }
            for entry in &values.config_key_val {
                if entry.config_file_name.is_empty() {
                    return Err(StaticConfigError::MissingFileName);
                }
                if entry.key.is_empty() {
                    return Err(StaticConfigError::MissingKey {
                        file: entry.config_file_name.clone(),
                    });
                }
                next.entry(entry.config_file_name.clone())
                    .or_default()
                    .insert(entry.key.clone(), entry.value.clone());
            }
        }
        Some(nmx::static_config::Config::ConfigFileContents(contents)) => {
            if contents.config_file_content.is_empty() {
                return Err(StaticConfigError::Empty);
            }
            for file in &contents.config_file_content {
                if file.config_file_name.is_empty() {
                    return Err(StaticConfigError::MissingFileName);
                }
                let entries = parse(&file.config_file_name, &file.config_file_content)?;
                next.insert(file.config_file_name.clone(), entries);
            }
        }
    }
    *files = next;
    Ok(())
}

fn render(entries: &BTreeMap<String, String>) -> String {
    entries
        .iter()
        .map(|(key, value)| format!("{key}={value}\n"))
        .collect()
}

fn parse(file: &str, content: &str) -> Result<BTreeMap<String, String>, StaticConfigError> {
    let mut entries = BTreeMap::new();
    for (index, line) in content.lines().enumerate() {
        let line = line.trim();
        if line.is_empty() || line.starts_with('#') {
            continue;
        }
        let malformed = || StaticConfigError::MalformedLine {
            file: file.to_string(),
            line: index + 1,
        };
        let (key, value) = line.split_once('=').ok_or_else(malformed)?;
        let key = key.trim();
        if key.is_empty() {
            return Err(malformed());
        }
        entries.insert(key.to_string(), value.trim().to_string());
    }
    Ok(entries)
}

#[cfg(test)]
mod tests {
    use super::*;

    fn key_vals(entries: &[(&str, &str, &str)]) -> nmx::StaticConfig {
        nmx::StaticConfig {
            context: None,
            config: Some(nmx::static_config::Config::ConfigKeyVals(
                nmx::ConfigKeyVals {
                    config_key_val: entries
                        .iter()
                        .map(|(file, key, value)| nmx::ConfigKeyVal {
                            config_file_name: file.to_string(),
                            key: key.to_string(),
                            value: value.to_string(),
                        })
                        .collect(),
                },
            )),
        }
    }

    fn file(name: &str, content: &str) -> nmx::StaticConfig {
        nmx::StaticConfig {
            context: None,
            config: Some(nmx::static_config::Config::ConfigFileContents(
                nmx::ConfigFileContents {
                    config_file_content: vec![nmx::ConfigFileContent {
                        config_file_name: name.to_string(),
                        config_file_content: content.to_string(),
                    }],
                },
            )),
        }
    }

    fn key(file: &str, key: &str) -> nmx::ConfigKey {
        nmx::ConfigKey {
            config_file_name: file.to_string(),
            key: key.to_string(),
        }
    }

    #[test]
    fn keys_written_individually_read_back_as_a_file() {
        let mut files = ConfigFiles::new();
        apply(
            &mut files,
            &key_vals(&[("fm_config", "MNNVL_TOPOLOGY", "gb200_nvl72r1_c2g4_topology")]),
        )
        .unwrap();
        let contents = file_contents(
            &files,
            &[
                nmx::ConfigFile {
                    config_file_name: "fm_config".into(),
                },
                nmx::ConfigFile {
                    config_file_name: "sm_config".into(),
                },
            ],
        );
        let rendered: Vec<(&str, &str)> = contents
            .config_file_content
            .iter()
            .map(|file| {
                (
                    file.config_file_name.as_str(),
                    file.config_file_content.as_str(),
                )
            })
            .collect();
        assert_eq!(
            rendered,
            vec![
                ("fm_config", "MNNVL_TOPOLOGY=gb200_nvl72r1_c2g4_topology\n"),
                ("sm_config", "")
            ]
        );
    }

    #[test]
    fn a_file_write_replaces_the_file_and_reads_back_by_key() {
        let mut files = ConfigFiles::new();
        apply(&mut files, &key_vals(&[("fm_config", "STALE", "1")])).unwrap();
        apply(
            &mut files,
            &file("fm_config", "# comment\nMNNVL_TOPOLOGY = t1\n\nA=b=c\n"),
        )
        .unwrap();
        let values = key_values(
            &files,
            &[
                key("fm_config", "MNNVL_TOPOLOGY"),
                key("fm_config", "A"),
                key("fm_config", "STALE"),
            ],
        );
        let found: Vec<(&str, &str)> = values
            .config_key_val
            .iter()
            .map(|entry| (entry.key.as_str(), entry.value.as_str()))
            .collect();
        assert_eq!(found, vec![("MNNVL_TOPOLOGY", "t1"), ("A", "b=c")]);
    }

    #[test]
    fn rejected_writes_change_nothing() {
        let mut files = ConfigFiles::new();
        apply(&mut files, &key_vals(&[("fm_config", "KEEP", "1")])).unwrap();
        let before = files.clone();
        assert_eq!(
            apply(&mut files, &file("fm_config", "GOOD=1\nnot a pair\n")),
            Err(StaticConfigError::MalformedLine {
                file: "fm_config".into(),
                line: 2
            })
        );
        assert_eq!(
            apply(
                &mut files,
                &key_vals(&[("fm_config", "A", "1"), ("", "B", "2")])
            ),
            Err(StaticConfigError::MissingFileName)
        );
        assert_eq!(
            apply(&mut files, &key_vals(&[("fm_config", "", "1")])),
            Err(StaticConfigError::MissingKey {
                file: "fm_config".into()
            })
        );
        assert_eq!(
            apply(
                &mut files,
                &nmx::StaticConfig {
                    context: None,
                    config: None
                }
            ),
            Err(StaticConfigError::Empty)
        );
        assert_eq!(files, before);
    }
}
