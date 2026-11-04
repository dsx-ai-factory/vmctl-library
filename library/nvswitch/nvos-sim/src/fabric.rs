// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: MIT

//! Fabric state for the GPUs: what each GPU learns from the fabric.
//!
//! On real hardware the fabric manager programs every GPU over its NVLinks,
//! and NVML reports the GPU's fabric state, NVLink domain and clique. Here
//! the switch sends each GPU a state frame over the GPU's own link whenever
//! NMX-C partitions change, in answer to the GPU's hello, and periodically.
//! The frame format is `devices/nvidia_gpu/FABRIC.md` in vmctl-library.

use std::collections::BTreeMap;
use std::ffi::CString;
use std::io;
use std::os::fd::{AsRawFd, FromRawFd, OwnedFd};
use std::time::Duration;

use tokio::io::unix::AsyncFd;
use tokio::sync::{mpsc, watch};
use uuid::Uuid;

use crate::site::GpuLink;
use crate::store::PartitionRecord;

/// The IEEE local experimental EtherType the link protocol uses.
pub const ETHERTYPE: u16 = 0x88B5;
const MAGIC: &[u8; 4] = b"NVFB";
const VERSION: u8 = 1;
const KIND_HELLO: u8 = 1;
const KIND_STATE: u8 = 2;
/// Every payload is the Ethernet minimum.
const PAYLOAD: usize = 46;
const HEADER: usize = 14;
const BROADCAST: [u8; 6] = [0xff; 6];

/// How often every GPU is re-sent its state without a change.
const REFRESH: Duration = Duration::from_secs(10);
/// How long to wait for a GPU link interface the data path has not named yet.
const LINK_RETRY: Duration = Duration::from_secs(2);

/// A GPU's fabric state, numbered as NVML numbers `nvmlGpuFabricState_t`.
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
#[repr(u8)]
pub enum FabricState {
    NotStarted = 1,
    InProgress = 2,
    Completed = 3,
}

/// What one GPU should report about the fabric.
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub struct GpuFabric {
    pub state: FabricState,
    pub clique_id: u32,
    pub cluster_uuid: Uuid,
}

impl GpuFabric {
    const DETACHED: Self = Self {
        state: FabricState::NotStarted,
        clique_id: 0,
        cluster_uuid: Uuid::nil(),
    };
}

/// Each cabled GPU's fabric state for `partitions`: completed in the NVLink
/// domain with its partition's ID as clique, or not started outside every
/// partition.
pub fn fabric_states(
    partitions: &[PartitionRecord],
    links: &[GpuLink],
    domain: Uuid,
) -> BTreeMap<u64, GpuFabric> {
    let mut states: BTreeMap<u64, GpuFabric> = links
        .iter()
        .map(|link| (link.uid, GpuFabric::DETACHED))
        .collect();
    for partition in partitions {
        for uid in &partition.gpu_uids {
            if let Some(state) = states.get_mut(uid) {
                *state = GpuFabric {
                    state: FabricState::Completed,
                    clique_id: partition.id,
                    cluster_uuid: domain,
                };
            }
        }
    }
    states
}

/// A complete state frame, from `source` to every station on the link.
pub fn state_frame(source: [u8; 6], uid: u64, sequence: u32, fabric: GpuFabric) -> Vec<u8> {
    let mut frame = Vec::with_capacity(HEADER + PAYLOAD);
    frame.extend_from_slice(&BROADCAST);
    frame.extend_from_slice(&source);
    frame.extend_from_slice(&ETHERTYPE.to_be_bytes());
    frame.extend_from_slice(MAGIC);
    frame.extend_from_slice(&[VERSION, KIND_STATE, 0, 0]);
    frame.extend_from_slice(&uid.to_be_bytes());
    frame.extend_from_slice(&sequence.to_be_bytes());
    frame.extend_from_slice(&[fabric.state as u8, 0, 0, 0]);
    frame.extend_from_slice(&fabric.clique_id.to_be_bytes());
    frame.extend_from_slice(fabric.cluster_uuid.as_bytes());
    frame.resize(HEADER + PAYLOAD, 0);
    frame
}

/// The fabric GUID of a hello frame, or `None` for any other frame.
pub fn parse_hello(frame: &[u8]) -> Option<u64> {
    if frame.len() < HEADER + 16 || frame[12..14] != ETHERTYPE.to_be_bytes() {
        return None;
    }
    let payload = &frame[HEADER..];
    if &payload[0..4] != MAGIC || payload[4] != VERSION || payload[5] != KIND_HELLO {
        return None;
    }
    Some(u64::from_be_bytes(payload[8..16].try_into().ok()?))
}

/// A failure on a GPU link.
#[derive(Debug, thiserror::Error)]
pub enum FabricError {
    #[error(
        "GPU link interface is not available yet\n  interface: {interface}\n  hint: the data path names it once the GPU's NVLink NIC is cabled"
    )]
    LinkMissing { interface: String },
    #[error(
        "cannot open a packet socket on a GPU link\n  interface: {interface}\n  system error: {source}"
    )]
    Open {
        interface: String,
        #[source]
        source: io::Error,
    },
    #[error(
        "cannot send fabric state on a GPU link\n  interface: {interface}\n  system error: {source}"
    )]
    Send {
        interface: String,
        #[source]
        source: io::Error,
    },
    #[error("cannot receive on a GPU link\n  interface: {interface}\n  system error: {source}")]
    Receive {
        interface: String,
        #[source]
        source: io::Error,
    },
}

/// A packet socket on one GPU's link interface.
struct LinkSocket {
    interface: String,
    mac: [u8; 6],
    fd: AsyncFd<OwnedFd>,
}

impl LinkSocket {
    /// Opens a socket that sees every frame on `link`'s interface. The
    /// interface may be a partition bridge's port, so the socket takes all
    /// protocols: a bridge consumes frames before protocol-specific sockets.
    fn open(link: &GpuLink) -> Result<Self, FabricError> {
        let interface = link.interface();
        let name = CString::new(interface.clone()).map_err(|error| FabricError::Open {
            interface: interface.clone(),
            source: io::Error::new(io::ErrorKind::InvalidInput, error),
        })?;
        // SAFETY: name is a valid NUL-terminated string.
        let index = unsafe { libc::if_nametoindex(name.as_ptr()) };
        if index == 0 {
            return Err(FabricError::LinkMissing { interface });
        }
        let open_error = |source| FabricError::Open {
            interface: interface.clone(),
            source,
        };
        let protocol = (libc::ETH_P_ALL as u16).to_be();
        // SAFETY: plain socket(2) call; the result is checked below.
        let raw = unsafe {
            libc::socket(
                libc::AF_PACKET,
                libc::SOCK_RAW | libc::SOCK_NONBLOCK | libc::SOCK_CLOEXEC,
                i32::from(protocol),
            )
        };
        if raw < 0 {
            return Err(open_error(io::Error::last_os_error()));
        }
        // SAFETY: raw is a new, owned file descriptor.
        let fd = unsafe { OwnedFd::from_raw_fd(raw) };
        // SAFETY: sockaddr_ll is plain data; zero is a valid starting value.
        let mut address: libc::sockaddr_ll = unsafe { std::mem::zeroed() };
        address.sll_family = libc::AF_PACKET as u16;
        address.sll_protocol = protocol;
        address.sll_ifindex = index as i32;
        // SAFETY: address is a valid sockaddr_ll of the length passed.
        let bound = unsafe {
            libc::bind(
                fd.as_raw_fd(),
                std::ptr::from_ref(&address).cast(),
                std::mem::size_of::<libc::sockaddr_ll>() as libc::socklen_t,
            )
        };
        if bound < 0 {
            return Err(open_error(io::Error::last_os_error()));
        }
        let mac = parse_mac(&link.mac).ok_or_else(|| {
            open_error(io::Error::new(
                io::ErrorKind::InvalidInput,
                format!("invalid link MAC {}", link.mac),
            ))
        })?;
        // SAFETY: AsyncFd owns this OwnedFd, keeping its descriptor stable and open.
        let fd = unsafe { AsyncFd::register(fd) }.map_err(|error| open_error(error.into()))?;
        Ok(Self { interface, mac, fd })
    }

    fn send(&self, frame: &[u8]) -> Result<(), FabricError> {
        // SAFETY: frame is a valid buffer of the length passed.
        let sent = unsafe {
            libc::send(
                self.fd.get_ref().as_raw_fd(),
                frame.as_ptr().cast(),
                frame.len(),
                0,
            )
        };
        if sent < 0 {
            return Err(FabricError::Send {
                interface: self.interface.clone(),
                source: io::Error::last_os_error(),
            });
        }
        Ok(())
    }

    /// The next frame that arrived on the link; frames the link sent, which
    /// the socket also sees, are skipped.
    async fn receive(&self, buffer: &mut [u8]) -> Result<usize, FabricError> {
        loop {
            let mut guard = self
                .fd
                .readable()
                .await
                .map_err(|source| FabricError::Receive {
                    interface: self.interface.clone(),
                    source,
                })?;
            // SAFETY: sockaddr_ll is plain data; zero is a valid starting value.
            let mut from: libc::sockaddr_ll = unsafe { std::mem::zeroed() };
            let mut length = std::mem::size_of::<libc::sockaddr_ll>() as libc::socklen_t;
            // SAFETY: buffer and from are valid for the lengths passed.
            let received = unsafe {
                libc::recvfrom(
                    self.fd.get_ref().as_raw_fd(),
                    buffer.as_mut_ptr().cast(),
                    buffer.len(),
                    0,
                    std::ptr::from_mut(&mut from).cast(),
                    &mut length,
                )
            };
            if received < 0 {
                let error = io::Error::last_os_error();
                if error.kind() == io::ErrorKind::WouldBlock {
                    guard.clear_ready();
                    continue;
                }
                return Err(FabricError::Receive {
                    interface: self.interface.clone(),
                    source: error,
                });
            }
            if from.sll_pkttype == libc::PACKET_OUTGOING {
                continue;
            }
            return Ok(received as usize);
        }
    }
}

fn parse_mac(text: &str) -> Option<[u8; 6]> {
    let octets: Vec<u8> = text
        .split(':')
        .map(|octet| u8::from_str_radix(octet, 16).ok())
        .collect::<Option<_>>()?;
    octets.try_into().ok()
}

/// Opens `link`'s socket once the data path has named its interface.
async fn open_when_named(link: &GpuLink) -> LinkSocket {
    let mut warned = false;
    loop {
        match LinkSocket::open(link) {
            Ok(socket) => return socket,
            Err(error) => {
                if !warned {
                    tracing::warn!(%error, "GPU fabric link not ready; retrying");
                    warned = true;
                }
                tokio::time::sleep(LINK_RETRY).await;
            }
        }
    }
}

/// Keeps every cabled GPU's fabric state current until the controller stops.
pub async fn run(
    links: Vec<GpuLink>,
    domain: Uuid,
    mut partitions: watch::Receiver<Vec<PartitionRecord>>,
) {
    if links.is_empty() {
        return;
    }
    let mut sockets = Vec::with_capacity(links.len());
    for link in &links {
        sockets.push(std::sync::Arc::new(open_when_named(link).await));
    }
    let (hellos, mut hello_received) = mpsc::channel::<(usize, u64)>(64);
    for (index, socket) in sockets.iter().enumerate() {
        let socket = std::sync::Arc::clone(socket);
        let hellos = hellos.clone();
        tokio::spawn(async move {
            let mut buffer = [0u8; 2048];
            loop {
                match socket.receive(&mut buffer).await {
                    Ok(length) => {
                        if let Some(uid) = parse_hello(&buffer[..length])
                            && hellos.send((index, uid)).await.is_err()
                        {
                            return;
                        }
                    }
                    Err(error) => {
                        tracing::warn!(%error, "GPU fabric link receive failed; retrying");
                        tokio::time::sleep(LINK_RETRY).await;
                    }
                }
            }
        });
    }
    drop(hellos);
    let mut sequence: u32 = 0;
    let mut refresh = tokio::time::interval(REFRESH);
    loop {
        let states = fabric_states(&partitions.borrow_and_update(), &links, domain);
        let send = |index: usize, sequence: &mut u32| {
            let link = &links[index];
            let socket = &sockets[index];
            *sequence = sequence.wrapping_add(1);
            let frame = state_frame(socket.mac, link.uid, *sequence, states[&link.uid]);
            if let Err(error) = socket.send(&frame) {
                tracing::warn!(%error, "GPU fabric state not sent; the next update retries");
            }
        };
        tokio::select! {
            changed = partitions.changed() => {
                if changed.is_err() {
                    return;
                }
                continue;
            }
            hello = hello_received.recv() => {
                let Some((index, uid)) = hello else { return };
                if uid == links[index].uid {
                    send(index, &mut sequence);
                } else {
                    tracing::warn!(
                        interface = %links[index].interface(),
                        expected = format_args!("{:#018x}", links[index].uid),
                        received = format_args!("{uid:#018x}"),
                        "GPU hello names another GPU; check the NVLink cabling"
                    );
                }
                continue;
            }
            _ = refresh.tick() => {}
        }
        for index in 0..links.len() {
            send(index, &mut sequence);
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    fn link(uid: u64, module_id: u32) -> GpuLink {
        GpuLink {
            tray_index: 0,
            module_id,
            uid,
            mac: format!("02:aa:00:00:00:0{module_id}"),
        }
    }

    fn partition(id: u32, gpus: &[u64]) -> PartitionRecord {
        PartitionRecord {
            id,
            name: format!("p{id}"),
            gpu_uids: gpus.to_vec(),
        }
    }

    #[test]
    fn partitions_set_each_gpus_clique() {
        let domain = Uuid::from_u128(0x1234);
        let states = fabric_states(
            &[partition(7, &[1, 99]), partition(8, &[2])],
            &[link(1, 1), link(2, 2), link(3, 3)],
            domain,
        );
        assert_eq!(
            states,
            BTreeMap::from([
                (
                    1,
                    GpuFabric {
                        state: FabricState::Completed,
                        clique_id: 7,
                        cluster_uuid: domain
                    }
                ),
                (
                    2,
                    GpuFabric {
                        state: FabricState::Completed,
                        clique_id: 8,
                        cluster_uuid: domain
                    }
                ),
                (3, GpuFabric::DETACHED),
            ]),
            "GPU 99 is not cabled; GPU 3 is in no partition"
        );
    }

    #[test]
    fn state_frames_follow_the_link_protocol() {
        let frame = state_frame(
            [2, 0xaa, 0, 0, 0, 1],
            0x0a00_0000_0000_0001,
            0x0102_0304,
            GpuFabric {
                state: FabricState::Completed,
                clique_id: 32766,
                cluster_uuid: Uuid::from_u128(0x0011_2233_4455_6677_8899_aabb_ccdd_eeff),
            },
        );
        assert_eq!(frame.len(), 60);
        assert_eq!(&frame[0..6], &[0xff; 6]);
        assert_eq!(&frame[6..12], &[2, 0xaa, 0, 0, 0, 1]);
        assert_eq!(&frame[12..14], &[0x88, 0xb5]);
        let payload = &frame[14..];
        assert_eq!(&payload[0..8], b"NVFB\x01\x02\x00\x00");
        assert_eq!(&payload[8..16], &[0x0a, 0, 0, 0, 0, 0, 0, 1]);
        assert_eq!(&payload[16..20], &[1, 2, 3, 4]);
        assert_eq!(&payload[20..24], &[3, 0, 0, 0]);
        assert_eq!(&payload[24..28], &32766u32.to_be_bytes());
        assert_eq!(
            &payload[28..44],
            &[
                0x00, 0x11, 0x22, 0x33, 0x44, 0x55, 0x66, 0x77, 0x88, 0x99, 0xaa, 0xbb, 0xcc, 0xdd,
                0xee, 0xff
            ]
        );
        assert_eq!(&payload[44..46], &[0, 0]);
    }

    #[test]
    fn hellos_are_recognized_and_everything_else_ignored() {
        let mut hello = vec![0xff; 6];
        hello.extend_from_slice(&[2, 0, 0, 0, 0, 2]);
        hello.extend_from_slice(&[0x88, 0xb5]);
        hello.extend_from_slice(b"NVFB\x01\x01\x00\x00");
        hello.extend_from_slice(&0x0a00_0000_0000_0002u64.to_be_bytes());
        hello.resize(60, 0);
        assert_eq!(parse_hello(&hello), Some(0x0a00_0000_0000_0002));

        let state = state_frame([2, 0, 0, 0, 0, 1], 2, 1, GpuFabric::DETACHED);
        assert_eq!(parse_hello(&state), None, "a state is not a hello");
        let mut other_type = hello.clone();
        other_type[12] = 0x08;
        other_type[13] = 0x00;
        assert_eq!(parse_hello(&other_type), None, "IPv4 is not a hello");
        let mut other_version = hello.clone();
        other_version[18] = 2;
        assert_eq!(
            parse_hello(&other_version),
            None,
            "unknown versions are ignored"
        );
        assert_eq!(parse_hello(&hello[..20]), None, "short frames are ignored");
    }

    #[test]
    fn link_macs_parse_as_octets() {
        assert_eq!(
            parse_mac("02:aa:00:00:01:ff"),
            Some([2, 0xaa, 0, 0, 1, 0xff])
        );
        assert_eq!(parse_mac("02:aa:00"), None);
    }
}
