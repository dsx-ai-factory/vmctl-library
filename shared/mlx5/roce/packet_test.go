package roce

import (
	"bytes"
	"testing"
)

func TestWriteRoundTripAndCorruption(t *testing.T) {
	for _, n := range []int{0, 1, 3, 4, 256, 4096} {
		p := Packet{Opcode: WriteOnly, QPN: 0x123456, PSN: 0xabcdef, Address: 0x123456789abcdef0, Key: 0x87654321, Length: uint32(n), Payload: bytes.Repeat([]byte{0x5a}, n), AckRequest: true}
		b, err := Encode(p)
		if err != nil {
			t.Fatal(err)
		}
		got, err := Decode(b)
		if err != nil {
			t.Fatal(err)
		}
		if got.QPN != p.QPN || got.PSN != p.PSN || got.Key != p.Key || got.Address != p.Address || !got.AckRequest || !bytes.Equal(got.Payload, p.Payload) {
			t.Fatalf("round trip: %+v", got)
		}
		b[50] ^= 1
		if _, err := Decode(b); err == nil {
			t.Fatal("accepted corrupt BTH")
		}
	}
}
func TestInvariantTTL(t *testing.T) {
	b, err := Encode(Packet{Opcode: Ack, QPN: 1, PSN: 2})
	if err != nil {
		t.Fatal(err)
	}
	b[22]--
	b[24] = 0
	b[25] = 0
	c := checksum(b[14:34])
	b[24] = byte(c >> 8)
	b[25] = byte(c)
	if _, err := Decode(b); err != nil {
		t.Fatal(err)
	}
}
