Management SSH for new NICo instances

Set NICO_LOCAL_MANAGEMENT_PUBLIC_KEY_FILE to a file containing one Ed25519
public key before invoking configure-vpc.sh. The helper validates the key,
adds minimal cloud-init userData to new allocations, and leaves allocations
unchanged when the input is absent. Existing instances are never reimaged or
given replacement userData. Private keys are not consumed by this interface.

The userData creates the vm management account, authorizes the public key for
that account and the image default account, and appends the public management
key to /etc/vm/environment for subsequent vmctl guest boots. The caller must
select the public key belonging to the management client. Example launchers
still need to pass this input explicitly; the library cannot infer it from
a controller-local environment. Verify SSH only after installed disk boot.

Run regression checks from this build directory:
python3 -m unittest -q test-configure-vpc.py test-management-user-data.py
