// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

//! A simulated NVOS for an NVLink switch tray VM.
//!
//! The simulator presents the management surfaces that NICo and the Rack
//! Management Service drive on a real tray: the NVUE REST API and the NMX
//! controller (NMX-C) gRPC service. State that NVOS keeps across reboots is
//! kept in a state directory.

pub mod cli;
pub mod control;
pub mod datapath;
pub mod fabric;
pub mod listeners;
pub mod login;
pub mod nmxc;
pub mod nmxc_client;
pub mod nvos;
pub mod nvue;
pub mod site;
pub mod static_config;
pub mod store;
pub mod system_accounts;
