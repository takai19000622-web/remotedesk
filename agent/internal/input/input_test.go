package input

import (
	"testing"

	"github.com/remotedesk/remotedesk/pkg/protocol"
)

func TestNormalizedToVirtualDesktopMultiMonitor(t *testing.T) {
	// Two 1920x1080 monitors side-by-side: primary [0,0..1920,1080], secondary [1920,0..3840,1080]
	primary := protocol.MonitorInfo{Index: 0, Width: 1920, Height: 1080, OffsetX: 0, OffsetY: 0, Primary: true}
	secondary := protocol.MonitorInfo{Index: 1, Width: 1920, Height: 1080, OffsetX: 1920, OffsetY: 0}

	// Top-left of primary -> (0, 0)
	ax, ay := NormalizedToVirtualDesktop(primary, 0, 0, 0, 0, 3840, 1080)
	if ax != 0 || ay != 0 {
		t.Fatalf("expected (0,0), got (%d,%d)", ax, ay)
	}

	// Bottom-right of secondary -> (65535, 65535)
	ax, ay = NormalizedToVirtualDesktop(secondary, 1, 1, 0, 0, 3840, 1080)
	if ax != 65535 || ay != 65535 {
		t.Fatalf("expected (65535,65535), got (%d,%d)", ax, ay)
	}

	// Center of secondary -> ~75% of virtual width (~49151), 50% of height (~32768)
	ax, ay = NormalizedToVirtualDesktop(secondary, 0.5, 0.5, 0, 0, 3840, 1080)
	if ax < 48500 || ax > 49800 || ay < 32500 || ay > 33000 {
		t.Fatalf("unexpected center of secondary: (%d,%d)", ax, ay)
	}
}

func TestKeymapLookupAndShortcuts(t *testing.T) {
	cases := []struct {
		code     string
		extended bool
	}{
		{"KeyA", false},
		{"Enter", false},
		{"ArrowUp", true},
		{"MetaLeft", true},
		{"Delete", true},
		{"ControlRight", true},
	}
	for _, tc := range cases {
		km, ok := LookupKeyCode(tc.code)
		if !ok {
			t.Fatalf("expected mapping for %s", tc.code)
		}
		if km.Extended != tc.extended {
			t.Fatalf("%s: expected extended=%v, got %v", tc.code, tc.extended, km.Extended)
		}
	}

	if seq := ShortcutSequence("task_manager"); len(seq) != 3 {
		t.Fatalf("expected 3 keys for task_manager, got %v", seq)
	}
}
