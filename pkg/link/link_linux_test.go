package link

import (
	"encoding/binary"
	"errors"
	"testing"
)

func TestKernelClassifier_UsesKindNotName(t *testing.T) {
	c := &KernelClassifier{load: func() (map[string]string, error) {
		return map[string]string{"wan-down": "ifb", "ifbridge": "bridge", "eth0": ""}, nil
	}}
	for name, want := range map[string]bool{
		"wan-down": true, "ifbridge": false, "eth0": false,
		"ifb-gone": true, "gone": false, // Not listed: decided by name.
	} {
		if got := c.IsIFB(name); got != want {
			t.Errorf("IsIFB(%q) = %v, want %v", name, got, want)
		}
	}
}

func TestKernelClassifier_FallsBackOnError(t *testing.T) {
	c := &KernelClassifier{load: func() (map[string]string, error) { return nil, errors.New("denied") }}
	if !c.IsIFB("ifb4pppoe-wan") || c.IsIFB("pppoe-wan") {
		t.Error("the name must decide when the kernel cannot be asked")
	}
}

func TestLoadKinds_ListsLoopback(t *testing.T) {
	kinds, err := loadKinds()
	if err != nil {
		t.Skipf("netlink is unavailable: %v", err)
	}
	if kind, ok := kinds["lo"]; !ok || kind != "" {
		t.Errorf("lo: kind %q, listed %v", kind, ok)
	}
}

func TestInfoKind(t *testing.T) {
	attr := func(kind uint16, value string) []byte {
		b := binary.NativeEndian.AppendUint16(nil, uint16(attrHeaderLen+len(value)))
		b = append(binary.NativeEndian.AppendUint16(b, kind), value...)
		for len(b)%attrHeaderLen != 0 {
			b = append(b, 0)
		}
		return b
	}
	if got := infoKind(append(attr(4, "x"), attr(iflaInfoKind, "ifb\x00")...)); got != "ifb" {
		t.Errorf("got %q, want ifb", got)
	}
	for _, malformed := range [][]byte{nil, {1}, {0, 0, 0, 0}, {255, 255, 1, 0}, attr(4, "x")} {
		if got := infoKind(malformed); got != "" {
			t.Errorf("infoKind(%v) = %q, want empty", malformed, got)
		}
	}
}
