
set -eu
ip link show gre_probe >/dev/null 2>&1 && exit 91
[ -z "$(ip route show 111.111.111.111/32)" ] || exit 92
for dev in enp8s0f0nc1pf0 eth0; do
 if tc qdisc show dev "$dev" | grep -q ingress; then exit 93; fi
done
cleanup() { ip link del gre_probe 2>/dev/null || true; ip route del 111.111.111.111/32 dev p0 2>/dev/null || true; }
trap cleanup EXIT
ip route add 111.111.111.111/32 dev p0
ip link add gre_probe type gretap external
for dev in enp8s0f0nc1pf0 eth0; do
 echo "REPRESENTOR=$dev PORT=$(cat /sys/class/net/$dev/phys_port_name)"
 tc qdisc add dev "$dev" ingress
 set +e
 tc filter add dev "$dev" ingress protocol ip prio 1 flower skip_sw action drop
 echo "DROP_EXIT=$?"
 tc filter del dev "$dev" ingress protocol ip prio 1
 tc filter add dev "$dev" ingress protocol ip prio 2 flower skip_sw action tunnel_key set src_ip 0.0.0.0 dst_ip 111.111.111.111 id 999 ttl 64 nocsum action mirred egress redirect dev gre_probe
 echo "GRE_EXIT=$?"
 tc -s -d filter show dev "$dev" ingress
 tc qdisc del dev "$dev" ingress
 set -e
done
