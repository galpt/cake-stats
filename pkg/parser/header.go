package parser

import (
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/galpt/cake-stats/pkg/types"
)

const (
	kindCake   = "cake"
	kindCakeMQ = "cake_mq"

	directionEgress  = "egress"
	directionIngress = "ingress"
)

// header is the first line of a block:
//
//	qdisc KIND HANDLE: dev NAME { root | parent CLASSID } [ OPTION... ]
//
// The kernel allows any byte in NAME except "/", ":" and white space. A name
// can therefore equal a keyword such as "parent", so the fields before the
// options are identified by position alone.
type header struct {
	raw     string
	kind    string
	handle  string // Major number of the qdisc, without the colon
	device  string
	parent  string // Class ID of the parent, or empty for a root qdisc
	options []string
}

func parseHeader(line string) header {
	fs := appendFields(nil, line)
	if len(fs) < 5 || fs[3] != "dev" {
		return header{}
	}
	h := header{
		raw:     line,
		kind:    fs[1],
		handle:  strings.TrimSuffix(fs[2], ":"),
		device:  fs[4],
		options: fs[5:],
	}
	if len(h.options) >= 2 && h.options[0] == "parent" {
		h.parent, h.options = h.options[1], h.options[2:]
	}
	return h
}

func (h header) isCake() bool {
	return h.kind == kindCake || h.kind == kindCakeMQ
}

// label returns the name of the device in a printable form, and an ID that is
// unique to the device. Names with invalid UTF-8 or invisible characters are
// escaped, as JSON cannot carry the former and a reader cannot see the latter.
// The space in an escaped ID keeps it apart from every verbatim name.
func (h header) label() (name, id string) {
	if utf8.ValidString(h.device) && !strings.ContainsFunc(h.device, isInvisible) {
		return h.device, h.device
	}
	quoted := strconv.Quote(h.device)
	name = quoted[1 : len(quoted)-1]
	return name, " " + name
}

func isInvisible(r rune) bool {
	return !unicode.IsPrint(r)
}

// flagOptions lists the options without a value, and how each one is stored.
var flagOptions = map[string]func(cs *types.CakeStats, option string){
	"diffserv3":        setDiffserv,
	"diffserv4":        setDiffserv,
	"diffserv8":        setDiffserv,
	"besteffort":       setDiffserv,
	"precedence":       setDiffserv,
	"flowblind":        setFlowMode,
	"srchost":          setFlowMode,
	"dsthost":          setFlowMode,
	"hosts":            setFlowMode,
	"flows":            setFlowMode,
	"dual-srchost":     setFlowMode,
	"dual-dsthost":     setFlowMode,
	"triple-isolate":   setFlowMode,
	"atm":              setATM,
	"ptm":              setATM,
	"noatm":            setATM,
	"raw":              func(cs *types.CakeStats, _ string) { cs.ATMMode = "noatm" },
	"nat":              func(cs *types.CakeStats, _ string) { cs.NATEnabled = true },
	"wash":             func(cs *types.CakeStats, _ string) { cs.WashEnabled = true },
	"ingress":          func(cs *types.CakeStats, _ string) { cs.Direction = directionIngress },
	"autorate-ingress": func(cs *types.CakeStats, option string) { cs.Bandwidth = option },
}

// valueOptions lists the options followed by a value, and where it is stored.
var valueOptions = map[string]func(cs *types.CakeStats) *string{
	"bandwidth": func(cs *types.CakeStats) *string { return &cs.Bandwidth },
	"rtt":       func(cs *types.CakeStats) *string { return &cs.RTT },
	"overhead":  func(cs *types.CakeStats) *string { return &cs.Overhead },
	"mpu":       func(cs *types.CakeStats) *string { return &cs.MPU },
	"memlimit":  func(cs *types.CakeStats) *string { return &cs.MemLimit },
	"fwmark":    func(cs *types.CakeStats) *string { return &cs.FwmarkMask },
}

func setDiffserv(cs *types.CakeStats, option string) { cs.DiffservMode = option }
func setFlowMode(cs *types.CakeStats, option string) { cs.DualMode = option }
func setATM(cs *types.CakeStats, option string)      { cs.ATMMode = option }

// apply stores the header in cs. Unknown options are skipped, as newer
// versions of tc can add some.
func (h header) apply(cs *types.CakeStats) {
	cs.Interface, cs.ID = h.label()
	if h.parent != "" {
		cs.ID += " " + h.parent
	}
	cs.Handle, cs.Parent, cs.RawHeader = h.handle, h.parent, h.raw
	cs.Direction = directionEgress

	for i := 0; i < len(h.options); i++ {
		option := h.options[i]
		if set, ok := flagOptions[option]; ok {
			set(cs, option)
		} else if target, ok := valueOptions[option]; ok && i+1 < len(h.options) {
			i++
			*target(cs) = h.options[i]
		}
	}
}

// appendFields splits s at ASCII white space and appends the parts to dst.
// Unlike strings.Fields, it keeps an interface name with other Unicode spaces
// whole, since the kernel allows them.
func appendFields(dst []string, s string) []string {
	start := -1
	for i := 0; i < len(s); i++ {
		space := s[i] == ' ' || '\t' <= s[i] && s[i] <= '\r'
		if space && start >= 0 {
			dst = append(dst, s[start:i])
			start = -1
		} else if !space && start < 0 {
			start = i
		}
	}
	if start >= 0 {
		dst = append(dst, s[start:])
	}
	return dst
}
