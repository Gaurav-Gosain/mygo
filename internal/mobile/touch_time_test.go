package mobile

import (
	"testing"

	"github.com/Gaurav-Gosain/mygo/v2/internal/mobile/wire"
	"github.com/Gaurav-Gosain/mygo/v2/internal/platform"
)

func TestMobilePointerEventsCarryHostTimestamps(t *testing.T) {
	handler := &surfaceEvents{}
	s := newSurface(&window{h: handler})
	phases := [...]string{"down", "move", "up"}
	timestamps := [...]float64{12.5, 12.55, 12.6}
	for i := range phases {
		s.touch(&wire.TouchEvent{Pointer: 1, Phase: phases[i], Kind: "touch", Time: timestamps[i]})
	}
	var pointer []platform.SurfaceEvent
	for i, event := range handler.events {
		switch event.Kind {
		case platform.TouchDown, platform.TouchMove, platform.TouchUp:
			if event.Time == 0 {
				t.Fatalf("touch %d lost native event time: %+v", i, event)
			}
		default:
			pointer = append(pointer, event)
		}
	}
	if len(pointer) != 5 {
		t.Fatalf("unexpected touch events: %+v", handler.events)
	}
	kinds := [...]platform.SurfaceEventKind{platform.PointerDown, platform.PointerMove, platform.PointerUp}
	for i, event := range pointer[1:4] {
		if event.Kind != kinds[i] || event.TouchTime != timestamps[i] || event.Time != timestamps[i]*1000 {
			t.Fatalf("%s lost native event time: %+v", phases[i], event)
		}
	}
}
