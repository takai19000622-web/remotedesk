package capture

import (
	"bytes"
	"context"
	"testing"
	"time"
)

func TestStreamAnnexBNALUsSplitsAccessUnits(t *testing.T) {
	// Construct synthetic Annex-B stream:
	// AU 1: SPS (type 7) + PPS (type 8) + IDR (type 5)
	// AU 2: non-IDR slice (type 1)
	var stream bytes.Buffer
	stream.Write([]byte{0x00, 0x00, 0x00, 0x01, 0x67, 0x42, 0x00, 0x1E}) // SPS
	stream.Write([]byte{0x00, 0x00, 0x00, 0x01, 0x68, 0xCE, 0x3C, 0x80}) // PPS
	stream.Write([]byte{0x00, 0x00, 0x01, 0x65, 0x88, 0x84, 0x21})       // IDR
	stream.Write([]byte{0x00, 0x00, 0x00, 0x01, 0x41, 0x9A, 0x22, 0x33}) // P-slice

	var aus [][]byte
	err := StreamAnnexBNALUs(context.Background(), &stream, 33*time.Millisecond, func(au []byte, _ time.Duration) {
		aus = append(aus, au)
	})
	if err != nil && err.Error() != "EOF" {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(aus) != 2 {
		t.Fatalf("expected 2 access units, got %d", len(aus))
	}
	// First AU should contain SPS + PPS + IDR
	if !bytes.Contains(aus[0], []byte{0x67, 0x42}) || !bytes.Contains(aus[0], []byte{0x68, 0xCE}) || !bytes.Contains(aus[0], []byte{0x65, 0x88}) {
		t.Fatalf("first AU missing SPS/PPS/IDR: %x", aus[0])
	}
	// Second AU should contain P-slice
	if !bytes.Contains(aus[1], []byte{0x41, 0x9A}) {
		t.Fatalf("second AU missing P-slice: %x", aus[1])
	}
}
