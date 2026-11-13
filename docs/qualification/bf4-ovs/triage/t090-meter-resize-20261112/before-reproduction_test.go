// SPDX-License-Identifier: MIT
package model
import ("testing"; "time")
func TestT090BeforeWireBurst(t *testing.T) {
 m, _, host, wire := managedFixture(t)
 m.eswitchManager = true
 m.port.admin, m.port.uplinkAdmin = 1, 2
 link := m.PhysicalPacketLink(wire).(*physicalLink)
 now := time.Unix(1,0)
 link.now = func() time.Time { return now }
 m.SetManagedLinks(host,link)
 host.rx = append(host.rx,ethernetFrame(),ethernetFrame())
 m.ForwardManaged()
 now = m.wireSchedule.Next()
 m.ForwardManaged()
 if len(wire.tx)!=2 { t.Fatalf("serialization lost a burst frame: got%d, want2",len(wire.tx)) }
}
