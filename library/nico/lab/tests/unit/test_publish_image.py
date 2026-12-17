# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT

import gzip
import hashlib
import io
import json
import os
from pathlib import Path
import subprocess
import tarfile
import tempfile
import unittest


NICO = Path(__file__).resolve().parents[3]
RECIPES = ("lab", "lab-arm64")
DIGEST = "a" * 64
DISK_PATH = f"layers/{DIGEST}/disk.qcow2"
DISK = b"test layer"


def tar_bytes(files):
    data = io.BytesIO()
    with tarfile.open(fileobj=data, mode="w") as tar:
        for name, content in files.items():
            info = tarfile.TarInfo(name)
            info.size = len(content)
            tar.addfile(info, io.BytesIO(content))
    return data.getvalue()


def archive(digest=DIGEST, include_layer=True):
    files = {"manifest.json": json.dumps({"topHash": "sha256:" + digest}).encode()}
    if include_layer:
        files[DISK_PATH] = DISK
    return tar_bytes(files)


def zstd(data):
    return subprocess.check_output(["zstd", "-qc"], input=data)


class PublishImageTest(unittest.TestCase):
    def publish(self, recipe, data, stdin=False, host=None):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        root = Path(tmp.name)
        publisher = root / "append"
        publisher.write_text("""#!/bin/sh
set -eu
while [ "$1" != --layer-dir ]; do shift; done
cp -R "$2" "$OUT"
""")
        publisher.chmod(0o755)
        path = NICO / recipe / "build/publish-dpu-image.sh"
        args = ["bash", str(path)]
        if stdin:
            args.append("-")
        else:
            (root / "disk.vmi").write_bytes(data)
            args.append("disk.vmi")
        if host is not None:
            (root / "host.vmi").write_bytes(host)
            args.append("host.vmi")
        result = subprocess.run(args, cwd=root, capture_output=True,
                                input=data if stdin else b"",
                                env=dict(os.environ, NICO_LOCAL_OCI_APPEND=str(publisher),
                                         OUT=str(root / "published"),
                                         NICO_LOCAL_INSTALL_IMAGE_METADATA_ROOT=str(root / "metadata"),
                                         NICO_LOCAL_DPU_IMAGE_AS_BFB="false"))
        return result, root / "published"

    def test_publishers_match(self):
        script = "build/publish-dpu-image.sh"
        self.assertEqual((NICO / "lab" / script).read_bytes(),
                         (NICO / "lab-arm64" / script).read_bytes())

    def test_stream_and_file(self):
        raw = archive()
        for recipe in RECIPES:
            for compress in (zstd, gzip.compress):
                for stdin in (True, False):
                    with self.subTest(recipe=recipe, compression=compress.__name__, stdin=stdin):
                        result, layer = self.publish(recipe, compress(raw), stdin, zstd(raw))
                        self.assertEqual(result.returncode, 0, result.stderr)
                        for image in ("dpu-image", "host-image"):
                            directory = layer / image
                            self.assertEqual((directory / "top-hash").read_text().strip(),
                                             "sha256:" + DIGEST)
                            self.assertEqual((directory / "layer-sha256").read_text().strip(),
                                             hashlib.sha256(DISK).hexdigest())

    def test_second_archive_cannot_replace_disk(self):
        # Exceed the pipe buffer so the decoder must be drained after tar exits.
        replacement = tar_bytes({DISK_PATH: b"replacement" * 200_000})
        for compress in (zstd, gzip.compress):
            data = compress(archive()) + compress(replacement)
            for recipe in RECIPES:
                with self.subTest(recipe=recipe, compression=compress.__name__):
                    result, layer = self.publish(recipe, data, stdin=True, host=data)
                    self.assertEqual(result.returncode, 0, result.stderr)
                    for image in ("dpu-image", "host-image"):
                        with self.subTest(image=image):
                            self.assertEqual((layer / image / DISK_PATH).read_bytes(), DISK)

    def test_rejects_bad_checksum_after_first_archive(self):
        # gzip stores CRC32 before its size field. zstd ends with the checksum.
        for compress, offset in ((zstd, -1), (gzip.compress, -8)):
            frame = compress(archive())
            corrupt = bytearray(frame)
            corrupt[offset] ^= 1
            for recipe in RECIPES:
                with self.subTest(recipe=recipe, compression=compress.__name__):
                    result, layer = self.publish(recipe, frame + corrupt, stdin=True)
                    self.assertNotEqual(result.returncode, 0)
                    self.assertFalse(layer.exists())

    def test_rejects_invalid_exports_before_publish(self):
        invalid = {
            "uncompressed": b"not compressed",
            "invalid tar": zstd(b"not tar"),
            "truncated": zstd(archive())[:-1],
            "invalid digest": gzip.compress(archive("bad")),
            "missing layer": zstd(archive(include_layer=False)),
        }
        for recipe in RECIPES:
            for reason, data in invalid.items():
                with self.subTest(recipe=recipe, reason=reason):
                    result, layer = self.publish(recipe, data, stdin=True)
                    self.assertNotEqual(result.returncode, 0)
                    self.assertFalse(layer.exists())
