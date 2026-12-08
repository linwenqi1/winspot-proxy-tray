package tray

import (
	"encoding/binary"
	"testing"
)

func TestBuildHotspotICOFormat(t *testing.T) {
	for _, kind := range []IconKind{IconStopped, IconStarting, IconRunning, IconWarning, IconError} {
		data := IconBytes(kind)
		if len(data) < 6+16*2 {
			t.Fatalf("icon %s too small: %d bytes", kind, len(data))
		}
		if binary.LittleEndian.Uint16(data[0:2]) != 0 || binary.LittleEndian.Uint16(data[2:4]) != 1 {
			t.Fatalf("icon %s has invalid ICO header", kind)
		}
		if count := binary.LittleEndian.Uint16(data[4:6]); count != 2 {
			t.Fatalf("icon %s expected 2 resolutions, got %d", kind, count)
		}
	}

	appIco := AppIconICO()
	if count := binary.LittleEndian.Uint16(appIco[4:6]); count != 5 {
		t.Fatalf("AppIconICO expected 5 resolutions, got %d", count)
	}
}
