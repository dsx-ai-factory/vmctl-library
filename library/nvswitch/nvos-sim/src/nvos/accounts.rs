// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

//! NVOS user accounts.
//!
//! NVUE Basic auth and SSH logins check the same accounts. A factory-fresh
//! NVOS has `admin` with password `admin`, expired: every NVUE request is
//! refused until the password is changed over an SSH login.

use std::collections::BTreeMap;

use serde::{Deserialize, Serialize};

/// The account every NVOS has.
pub const ADMIN: &str = "admin";

/// One NVOS user.
#[derive(Clone, Debug, Deserialize, Serialize, PartialEq, Eq)]
#[serde(deny_unknown_fields)]
pub struct Account {
    pub password: String,
    /// The password must be changed before the account can use NVUE.
    #[serde(default)]
    pub expired: bool,
}

/// Why credentials were not accepted.
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum Refusal {
    /// Unknown user or wrong password.
    Invalid,
    /// Right password, but it has expired.
    Expired,
}

/// A password change NVOS refuses.
#[derive(Debug, PartialEq, Eq, thiserror::Error)]
pub enum PasswordError {
    #[error("user {0} does not exist")]
    UnknownUser(String),
    #[error("password must not be empty")]
    Empty,
}

/// Every NVOS user by name.
#[derive(Clone, Debug, Deserialize, Serialize, PartialEq, Eq)]
#[serde(transparent)]
pub struct Accounts(BTreeMap<String, Account>);

impl Accounts {
    /// Factory accounts: `admin`/`admin`, expired.
    pub fn factory() -> Self {
        Self::with_admin(ADMIN, true)
    }

    /// `admin` with `password`, expired or not.
    pub fn with_admin(password: &str, expired: bool) -> Self {
        Self(BTreeMap::from([(
            ADMIN.to_string(),
            Account {
                password: password.to_string(),
                expired,
            },
        )]))
    }

    /// Checks credentials as NVUE and SSH password authentication do.
    pub fn check(&self, user: &str, password: &str) -> Result<(), Refusal> {
        match self.0.get(user) {
            Some(account) if account.password == password => {
                if account.expired {
                    Err(Refusal::Expired)
                } else {
                    Ok(())
                }
            }
            _ => Err(Refusal::Invalid),
        }
    }

    /// Sets `user`'s password and clears its expiry.
    pub fn set_password(&mut self, user: &str, password: &str) -> Result<(), PasswordError> {
        if password.is_empty() {
            return Err(PasswordError::Empty);
        }
        let account = self
            .0
            .get_mut(user)
            .ok_or_else(|| PasswordError::UnknownUser(user.to_string()))?;
        account.password = password.to_string();
        account.expired = false;
        Ok(())
    }

    /// Whether `user` exists.
    pub fn contains(&self, user: &str) -> bool {
        self.0.contains_key(user)
    }

    /// Whether `user` must change its password before using NVUE.
    pub fn is_expired(&self, user: &str) -> bool {
        self.0.get(user).is_some_and(|account| account.expired)
    }

    /// Every user and password, for the system password database.
    pub fn credentials(&self) -> impl Iterator<Item = (&str, &str)> {
        self.0
            .iter()
            .map(|(user, account)| (user.as_str(), account.password.as_str()))
    }

    /// User names, for `nv show system aaa user`.
    pub fn names(&self) -> impl Iterator<Item = &str> {
        self.0.keys().map(String::as_str)
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn factory_admin_is_expired_until_changed() {
        let mut accounts = Accounts::factory();
        assert_eq!(accounts.check(ADMIN, "admin"), Err(Refusal::Expired));
        assert_eq!(accounts.check(ADMIN, "wrong"), Err(Refusal::Invalid));
        accounts.set_password(ADMIN, "N3w").unwrap();
        assert_eq!(accounts.check(ADMIN, "N3w"), Ok(()));
        assert_eq!(accounts.check(ADMIN, "admin"), Err(Refusal::Invalid));
    }

    #[test]
    fn unknown_users_and_empty_passwords_are_refused() {
        let mut accounts = Accounts::with_admin("pw", false);
        assert_eq!(accounts.check("nobody", "pw"), Err(Refusal::Invalid));
        assert_eq!(
            accounts.set_password("nobody", "x"),
            Err(PasswordError::UnknownUser("nobody".into()))
        );
        assert_eq!(accounts.set_password(ADMIN, ""), Err(PasswordError::Empty));
        assert_eq!(accounts.check(ADMIN, "pw"), Ok(()));
    }
}
