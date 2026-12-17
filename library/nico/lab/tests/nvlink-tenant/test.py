#!/usr/bin/env python3
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT
"""Host-safe regression for a tenant VPC with a default NVLink partition."""
import json
import os
from pathlib import Path
import subprocess
import tempfile
import unittest

NICO = Path(__file__).resolve().parents[3]
# A NICo REST API for configure-vpc.sh, up to VPC creation, which it records
# and refuses so the run stops there.
CURL = r'''#!/usr/bin/env python3
import json, os, pathlib, sys
root = pathlib.Path(os.environ['FIXTURE'])
args = sys.argv[1:]
method = args[args.index('--request') + 1]
body = json.loads(args[args.index('--data') + 1]) if '--data' in args else None
path = args[-1].split('/nico', 1)[1]
with (root / 'requests.jsonl').open('a') as log:
    log.write(json.dumps([method, path.split('?')[0], body]) + '\n')
site = json.loads((root / 'site.json').read_text())
def reply(value):
    print(json.dumps(value))
    sys.exit(0)
route = (method, path.split('?')[0])
if route == ('GET', '/service-account/current'):
    reply({'enabled': True})
if route == ('GET', '/tenant/current'):
    reply({'id': 'tenant', 'capabilities': {}})
if route == ('GET', '/expected-machine'):
    reply([{'name': f'lab-host-{n}', 'chassisSerialNumber': f'02000000{n}0004', 'machineId': f'host{n}'}
           for n in (1, 2)])
if route == ('GET', '/machine'):
    reply([])
if method == 'GET' and path.startswith('/machine/host'):
    reply({'id': path.split('/')[2].split('?')[0], 'siteId': 'site'})
if route == ('GET', '/ipblock'):
    reply([{'id': 'block', 'tenantId': None, 'name': 'lab-site', 'prefix': '10.123.0.0', 'prefixLength': 24}])
if route == ('GET', '/allocation'):
    reply([{'id': 'allocation', 'name': 'lab-allocation', 'allocationConstraints': [
        {'resourceType': 'IPBlock', 'resourceTypeId': 'block', 'constraintValue': 29,
         'derivedResourceId': 'tenant-block'}]}])
if route == ('GET', '/ipblock/tenant-block'):
    reply({'tenantId': 'tenant', 'status': 'Ready', 'prefix': '10.123.0.0', 'prefixLength': 29})
if route == ('GET', '/site/site'):
    reply(site)
if route == ('PATCH', '/site/site'):
    site['capabilities'].update(body['capabilities'])
    (root / 'site.json').write_text(json.dumps(site))
    reply(site)
if route == ('GET', '/nvlink-logical-partition'):
    reply([])
if route == ('POST', '/nvlink-logical-partition'):
    if not site['capabilities'].get('nvLinkPartition'):
        print(json.dumps({'message': 'Site must have NVLink Logical Partition enabled'}))
        sys.exit(22)
    reply({'id': 'partition'})
if route == ('GET', '/nvlink-logical-partition/partition'):
    reply({'id': 'partition', 'status': 'Ready'})
if route == ('GET', '/vpc'):
    reply([])
if route == ('POST', '/vpc'):
    sys.exit(22)
sys.exit('unexpected request: ' + repr(route))
'''


class NVLinkTenantTest(unittest.TestCase):
    def run_vpc(self, capabilities):
        root = Path(self.enterContext(tempfile.TemporaryDirectory()))
        (root / 'bin').mkdir()
        curl = root / 'bin/curl'
        curl.write_text(CURL)
        curl.chmod(0o755)
        (root / 'site.json').write_text(json.dumps({'id': 'site', 'capabilities': capabilities}))
        environment = dict(
            os.environ, FIXTURE=str(root), PATH=f"{root / 'bin'}:{os.environ['PATH']}",
            NICO_REST_TOKEN_FILE='-', NICO_LOCAL_REST_API='http://rest/v2/org/lab/nico',
            NICO_LOCAL_MACHINE_PREFIX='lab', NICO_LOCAL_VERIFY_UNALLOCATED_HOST='false',
            NICO_LOCAL_HOST1_SERIAL='020000001' '0004', NICO_LOCAL_HOST2_SERIAL='020000002' '0004',
            NICO_LOCAL_SITE_IP_BLOCK_NAME='lab-site', NICO_LOCAL_ALLOCATION_NAME='lab-allocation',
            NICO_LOCAL_VPC_NAME='lab-vpc', NICO_LOCAL_VPC_WAIT_SECONDS='5',
            NICO_LOCAL_NVLINK_LOGICAL_PARTITION_NAME='lab-nvlink')
        result = subprocess.run(['sh', str(NICO / 'lab/build/configure-vpc.sh')], input='token\n',
                                env=environment, capture_output=True, text=True, timeout=60)
        requests = [json.loads(line) for line in (root / 'requests.jsonl').read_text().splitlines()]
        return result, requests

    def test_enables_the_site_capability_then_makes_the_partition_the_vpc_default(self):
        result, requests = self.run_vpc({'imageBasedOperatingSystem': True})
        routes = [request[:2] for request in requests]
        patch = routes.index(['PATCH', '/site/site'])
        create = routes.index(['POST', '/nvlink-logical-partition'])
        self.assertLess(patch, create, result.stderr)
        self.assertEqual(requests[patch][2], {'capabilities': {'nvLinkPartition': True}})
        self.assertEqual(requests[create][2]['name'], 'lab-nvlink')
        vpc = next(body for method, path, body in requests if [method, path] == ['POST', '/vpc'])
        self.assertEqual(vpc['nvLinkLogicalPartitionId'], 'partition')

    def test_leaves_an_enabled_site_unchanged(self):
        _, requests = self.run_vpc({'nvLinkPartition': True})
        self.assertNotIn('PATCH', [request[0] for request in requests])
        self.assertIn(['POST', '/nvlink-logical-partition'], [request[:2] for request in requests])


if __name__ == '__main__':
    unittest.main()
