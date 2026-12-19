package link

import (
	"encoding/binary"
	"strings"
	"syscall"
	"time"
)

const (
	// maxAge bounds how long the kind of a known interface is trusted, since
	// an interface can be replaced by one of another kind with the same name.
	maxAge = 5 * time.Second

	// Attributes from linux/if_link.h that the syscall package lacks.
	iflaLinkInfo  = 18
	iflaInfoKind  = 1
	attrTypeMask  = 0x3fff
	attrHeaderLen = 4 // Also the alignment of attributes.
)

// KernelClassifier asks the kernel for the kind of each interface, so an IFB
// is recognised whatever it is called. It falls back on the embedded
// NameClassifier for an interface that the kernel does not list. It is not
// safe for concurrent use.
type KernelClassifier struct {
	NameClassifier
	load     func() (map[string]string, error)
	kinds    map[string]string
	loadedAt time.Time
}

// NewClassifier returns the best classifier available on this platform.
func NewClassifier() Classifier {
	return &KernelClassifier{load: loadKinds}
}

// IsIFB implements Classifier.
func (c *KernelClassifier) IsIFB(name string) bool {
	kind, known := c.kinds[name]
	if !known || time.Since(c.loadedAt) > maxAge {
		c.refresh()
		kind, known = c.kinds[name]
	}
	if !known {
		return c.NameClassifier.IsIFB(name)
	}
	return kind == "ifb"
}

func (c *KernelClassifier) refresh() {
	kinds, err := c.load()
	if err != nil {
		kinds = nil
	}
	c.kinds, c.loadedAt = kinds, time.Now()
}

// loadKinds maps the name of every interface to its kind. The kind is empty
// for an interface without one, such as a physical device.
func loadKinds() (map[string]string, error) {
	table, err := syscall.NetlinkRIB(syscall.RTM_GETLINK, syscall.AF_UNSPEC)
	if err != nil {
		return nil, err
	}
	messages, err := syscall.ParseNetlinkMessage(table)
	if err != nil {
		return nil, err
	}
	kinds := make(map[string]string, len(messages))
	for i := range messages {
		if messages[i].Header.Type != syscall.RTM_NEWLINK {
			continue
		}
		attrs, err := syscall.ParseNetlinkRouteAttr(&messages[i])
		if err != nil {
			return nil, err
		}
		var name, kind string
		for _, attr := range attrs {
			switch attr.Attr.Type & attrTypeMask {
			case syscall.IFLA_IFNAME:
				name = cString(attr.Value)
			case iflaLinkInfo:
				kind = infoKind(attr.Value)
			}
		}
		kinds[name] = kind
	}
	return kinds, nil
}

// infoKind extracts IFLA_INFO_KIND from the nested attributes of
// IFLA_LINKINFO.
func infoKind(nested []byte) string {
	for len(nested) >= attrHeaderLen {
		size := int(binary.NativeEndian.Uint16(nested))
		if size < attrHeaderLen || size > len(nested) {
			return ""
		}
		if binary.NativeEndian.Uint16(nested[2:])&attrTypeMask == iflaInfoKind {
			return cString(nested[attrHeaderLen:size])
		}
		aligned := (size + attrHeaderLen - 1) &^ (attrHeaderLen - 1)
		nested = nested[min(aligned, len(nested)):]
	}
	return ""
}

func cString(b []byte) string {
	s, _, _ := strings.Cut(string(b), "\x00")
	return s
}
