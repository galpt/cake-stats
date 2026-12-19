package parser

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/galpt/cake-stats/pkg/link"
	"github.com/galpt/cake-stats/pkg/types"
)

func parse(output string) []types.CakeStats {
	return New(link.NameClassifier{}).Parse([]byte(output), time.Unix(0, 0))
}

func parseOne(t *testing.T, output string) types.CakeStats {
	t.Helper()
	stats := parse(output)
	if len(stats) != 1 {
		t.Fatalf("got %d instances, want 1", len(stats))
	}
	return stats[0]
}

func readFixture(t testing.TB, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name+".txt"))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func assert[T comparable](t *testing.T, field string, got, want T) {
	t.Helper()
	if got != want {
		t.Errorf("%s = %v, want %v", field, got, want)
	}
}

// withHeader returns a block for one qdisc with the given first line.
func withHeader(line string) string {
	return line + ` 
 Sent 100000 bytes 300 pkt (dropped 4, overlimits 5 requeues 6) 
 backlog 150b 12p requeues 6
 memory used: 50000b of 32Mb
 capacity estimate: 100Mbit
 min/max network layer size:           28 /    1500
 min/max overhead-adjusted size:       66 /    1538
 average network hdr offset:           14

                  Tin 0
  thresh        100Mbit
  pk_delay       3.26ms
  backlog            7b
  pkts              300
  drops               4

`
}

// TestManyQdiscs covers issue 2, in which two network cards with 16 queues
// each made tc print more than 32 qdiscs.
func TestManyQdiscs(t *testing.T) {
	stats := parse(readFixture(t, "many_qdiscs"))
	if len(stats) != 2 {
		t.Fatalf("got %d instances, want 2", len(stats))
	}
	assert(t, "first interface", stats[0].Interface, "pppoe-wan")
	assert(t, "first direction", stats[0].Direction, "egress")
	assert(t, "first tins", len(stats[0].Tiers), 1)
	assert(t, "second interface", stats[1].Interface, "ifb4pppoe-wan")
	assert(t, "second direction", stats[1].Direction, "ingress")
	assert(t, "second tins", len(stats[1].Tiers), 1)
}

func TestNoLimits(t *testing.T) {
	const interfaces, queues = 100, 300
	var b strings.Builder
	for i := range interfaces {
		b.WriteString(withHeader(fmt.Sprintf("qdisc cake 80%02x: dev veth%d root refcnt 2 bandwidth 1Gbit", i, i)))
	}
	b.WriteString("qdisc cake_mq 1: dev eth0 root \n")
	for i := range queues {
		b.WriteString(withHeader(fmt.Sprintf("qdisc cake 0: dev eth0 parent 1:%x bandwidth 1Gbit", i+1)))
	}
	stats := parse(b.String())
	if len(stats) != interfaces+1 {
		t.Fatalf("got %d instances, want %d", len(stats), interfaces+1)
	}
	assert(t, "sent packets", stats[interfaces].SentPkts, queues*300)
	assert(t, "tin packets", stats[interfaces].Tiers[0].Pkts, queues*300)
}

// TestInterfaceNames uses names that the kernel accepts. See dev_valid_name in
// net/core/dev.c.
func TestInterfaceNames(t *testing.T) {
	verbatim := []string{
		"eth0", "pppoe-wan", "eth1.100", "br-lan", "wl0-ap0", "@wan", "wan+lan", "x", "fifteen-bytes-x",
		"parent", "root", "dev", "ingress", "cake", "cake_mq", "qdisc", "bandwidth", "Sent", "nat", "0",
		"__proto__", "constructor", "toString", "<b>", "&amp;", `"wan"`, "'wan'", `a\b`, "%s", "$(id)", "`id`",
		"réseau", "网络", "сеть", "🚀", "...", "-", "#", "?a=b", "\\xff",
	}
	seen := make(map[string]string)
	check := func(device, name string) {
		for _, place := range []string{"root", "parent 1:10", "parent :a"} {
			line := fmt.Sprintf("qdisc cake 8011: dev %s %s refcnt 2 bandwidth 100Mbit besteffort triple-isolate nonat nowash", device, place)
			cs := parseOne(t, withHeader(line))
			assert(t, "interface", cs.Interface, name)
			assert(t, "direction of "+name, cs.Direction, "egress")
			assert(t, "bandwidth of "+name, cs.Bandwidth, "100Mbit")
			assert(t, "NAT of "+name, cs.NATEnabled, false)
			assert(t, "packets of "+name, cs.SentPkts, 300)
			if previous, used := seen[cs.ID]; used {
				t.Errorf("ID %q is shared by %q and %q", cs.ID, previous, line)
			}
			seen[cs.ID] = line
		}
	}
	for _, name := range verbatim {
		check(name, name)
	}
	check("\xff", `\xff`)
	check("\xfe", `\xfe`)
	check("a\x01b", `a\x01b`)
	check("wan\u200b", `wan\u200b`)
	check("wan\u2003x", `wan\u2003x`)
	check("wan\u0085x", `wan\u0085x`)
}

func TestSeveralInstancesOnOneInterface(t *testing.T) {
	stats := parse("qdisc mq 0: dev eth0 root \n" +
		withHeader("qdisc cake 8001: dev eth0 parent :1 bandwidth 1Gbit") +
		withHeader("qdisc cake 8002: dev eth0 parent :2 bandwidth 1Gbit"))
	if len(stats) != 2 {
		t.Fatalf("got %d instances, want 2", len(stats))
	}
	assert(t, "first ID", stats[0].ID, "eth0 :1")
	assert(t, "second ID", stats[1].ID, "eth0 :2")
	assert(t, "parent", stats[1].Parent, ":2")
}

func TestRootHeaderAndCounters(t *testing.T) {
	stats := parse(readFixture(t, "standalone"))
	if len(stats) != 2 {
		t.Fatalf("got %d instances, want 2", len(stats))
	}
	egress, ingress := stats[0], stats[1]

	assert(t, "interface", egress.Interface, "eth1")
	assert(t, "ID", egress.ID, "eth1")
	assert(t, "handle", egress.Handle, "800d")
	assert(t, "direction", egress.Direction, "egress")
	assert(t, "bandwidth", egress.Bandwidth, "50Mbit")
	assert(t, "diffserv mode", egress.DiffservMode, "diffserv4")
	assert(t, "flow mode", egress.DualMode, "dual-srchost")
	assert(t, "RTT", egress.RTT, "100ms")
	assert(t, "framing", egress.ATMMode, "atm")
	assert(t, "overhead", egress.Overhead, "48")
	assert(t, "memory limit", egress.MemLimit, "32Mb")
	assert(t, "NAT", egress.NATEnabled, true)
	assert(t, "wash", egress.WashEnabled, false)

	assert(t, "sent bytes", egress.SentBytes, 453393887)
	assert(t, "sent packets", egress.SentPkts, 1599017)
	assert(t, "dropped", egress.Dropped, 2515)
	assert(t, "overlimits", egress.Overlimits, 2072988)
	assert(t, "requeues", egress.Requeues, 0)
	assert(t, "backlog bytes", egress.BacklogBytes, "0b")
	assert(t, "memory used", egress.MemoryUsed, "238656b")
	assert(t, "memory total", egress.MemoryTotal, "32Mb")
	assert(t, "capacity estimate", egress.CapacityEst, "50Mbit")
	assert(t, "smallest packet", egress.MinNetSize, "28")
	assert(t, "largest packet", egress.MaxNetSize, "1500")
	assert(t, "smallest adjusted packet", egress.MinAdjSize, "106")
	assert(t, "largest adjusted packet", egress.MaxAdjSize, "1749")
	assert(t, "header offset", egress.AvgHdrOffset, "14")

	assert(t, "ingress interface", ingress.Interface, "ifb4eth1")
	assert(t, "ingress direction", ingress.Direction, "ingress")
	assert(t, "ingress average delay", ingress.Tiers[2].AvDelay, "1.49ms")
}

// TestEveryTinRow checks that each row of the table ends up in its own field.
func TestEveryTinRow(t *testing.T) {
	const names = "thresh target interval pk_delay av_delay sp_delay backlog pkts bytes way_inds way_miss " +
		"way_cols drops marks ack_drop sp_flows bk_flows un_flows max_len quantum"
	output := "qdisc cake 1: dev eth0 root \n\n   Tin 0 Tin 1\n"
	for i, name := range strings.Fields(names) {
		output += fmt.Sprintf("  %s %d %d\n", name, i+1, i+101)
	}
	want := types.CakeTier{
		Name: "Tin 1", Thresh: "101", Target: "102", Interval: "103", PkDelay: "104", AvDelay: "105", SpDelay: "106",
		Backlog: "107", Pkts: 108, Bytes: 109, WayInds: 110, WayMiss: 111, WayCols: 112, Drops: 113, Marks: 114,
		AckDrop: 115, SpFlows: 116, BkFlows: 117, UnFlows: 118, MaxLen: 119, Quantum: 120,
	}
	assert(t, "second tin", parseOne(t, output).Tiers[1], want)
}

func TestTinNames(t *testing.T) {
	for heading, want := range map[string][]string{
		"Tin 0":                        {"Tin 0"},
		"Tin 0  Tin 1  Tin 2":          {"Tin 0", "Tin 1", "Tin 2"},
		"Bulk Best Effort Voice":       {"Bulk", "Best Effort", "Voice"},
		"Bulk Best Effort Video Voice": {"Bulk", "Best Effort", "Video", "Voice"},
		"Alpha":                        {"Alpha", ""},
	} {
		output := "qdisc cake 1: dev eth0 root\n\n  " + heading + "\n  thresh" + strings.Repeat(" 1Mbit", len(want)) + "\n"
		var got []string
		for _, tin := range parseOne(t, output).Tiers {
			got = append(got, tin.Name)
		}
		if !slices.Equal(got, want) {
			t.Errorf("%q: got %q, want %q", heading, got, want)
		}
	}
}

func TestOptions(t *testing.T) {
	get := func(options string) types.CakeStats {
		return parseOne(t, "qdisc cake 1: dev eth0 root refcnt 2 "+options+"\n")
	}
	for _, mode := range []string{"diffserv3", "diffserv4", "diffserv8", "besteffort", "precedence"} {
		assert(t, mode, get(mode).DiffservMode, mode)
	}
	for _, mode := range []string{"flowblind", "srchost", "dsthost", "hosts", "flows", "dual-srchost", "dual-dsthost", "triple-isolate"} {
		assert(t, mode, get(mode).DualMode, mode)
	}
	for option, want := range map[string]string{"atm": "atm", "ptm": "ptm", "noatm": "noatm", "raw": "noatm"} {
		assert(t, option, get(option).ATMMode, want)
	}
	assert(t, "mpu", get("mpu 84").MPU, "84")
	assert(t, "fwmark", get("fwmark 0xff").FwmarkMask, "0xff")
	assert(t, "negative overhead", get("overhead -8").Overhead, "-8")
	assert(t, "nat", get("nat").NATEnabled, true)
	assert(t, "nonat", get("nonat").NATEnabled, false)
	assert(t, "wash", get("wash").WashEnabled, true)
	assert(t, "nowash", get("nowash").WashEnabled, false)
	assert(t, "ingress", get("ingress").Direction, "ingress")
	assert(t, "autorate-ingress", get("bandwidth 1Mbit autorate-ingress").Bandwidth, "autorate-ingress")
	assert(t, "unlimited", get("bandwidth unlimited").Bandwidth, "unlimited")
	assert(t, "unknown option", get("new-option 5 rtt 1ms").RTT, "1ms")
	assert(t, "missing value", get("rtt").RTT, "")
}

func TestBodyVariants(t *testing.T) {
	const header = "qdisc cake 1: dev eth0 root \n"
	cs := parseOne(t, header+
		" Sent 100 bytes 3 pkt (dropped 0, overlimits 0 requeues 0) \n"+
		" Sent software 40 bytes 1 pkt\n Sent hardware 60 bytes 2 pkt\n"+
		" rate 8bit 1pps backlog 1Kb 2p requeues 0\n"+
		" memory used: 0b of 4Mb\n capacity estimate: 0bit\n"+
		" min/max network layer size:        65535 /       0\n"+
		" active queues:                         1\n")
	assert(t, "sent bytes", cs.SentBytes, 100)
	assert(t, "backlog", cs.BacklogBytes, "1Kb")
	assert(t, "backlog packets", cs.BacklogPkts, 2)
	assert(t, "capacity estimate of zero", cs.CapacityEst, "")
	assert(t, "size of an idle queue", cs.MinNetSize+cs.MaxNetSize, "")
	if cs.Tiers == nil {
		t.Error("tiers must not be nil, as JSON would show null")
	}

	cs = parseOne(t, withHeader("qdisc cake 1: dev eth0 root"))
	assert(t, "backlog beside a tin table", cs.BacklogBytes, "150b")
	assert(t, "backlog packets beside a tin table", cs.BacklogPkts, 12)
	assert(t, "backlog of the tin", cs.Tiers[0].Backlog, "7b")
}

func TestMultiQueue(t *testing.T) {
	cs := parseOne(t, readFixture(t, "cake_mq"))
	assert(t, "interface", cs.Interface, "eth0")
	assert(t, "ID", cs.ID, "eth0")
	assert(t, "handle", cs.Handle, "1")
	assert(t, "parent", cs.Parent, "")
	assert(t, "direction", cs.Direction, "egress")
	assert(t, "bandwidth", cs.Bandwidth, "100Mbit")
	assert(t, "sent bytes", cs.SentBytes, 450000000)
	assert(t, "sent packets", cs.SentPkts, 1600000)
	assert(t, "dropped", cs.Dropped, 250)
	assert(t, "overlimits", cs.Overlimits, 2200000)
	assert(t, "requeues", cs.Requeues, 5)
	assert(t, "backlog", cs.BacklogBytes, "0b")
	assert(t, "memory used", cs.MemoryUsed, "220000b")
	assert(t, "memory total", cs.MemoryTotal, "64Mb")
	assert(t, "capacity estimate", cs.CapacityEst, "100Mbit")

	assert(t, "tins", len(cs.Tiers), 4)
	bestEffort := cs.Tiers[1]
	assert(t, "name", bestEffort.Name, "Best Effort")
	assert(t, "threshold", bestEffort.Thresh, "100Mbit")
	assert(t, "quantum", bestEffort.Quantum, 1514)
	assert(t, "packets", bestEffort.Pkts, 1594000)
	assert(t, "bytes", bestEffort.Bytes, 452000000)
	assert(t, "drops", bestEffort.Drops, 250)
	assert(t, "indirect hits", bestEffort.WayInds, 25000)
	assert(t, "misses", bestEffort.WayMiss, 18000)
	assert(t, "peak delay", bestEffort.PkDelay, "600us")
	assert(t, "average delay", bestEffort.AvDelay, "50us")
	assert(t, "sparse delay", bestEffort.SpDelay, "5us")
	assert(t, "largest packet", bestEffort.MaxLen, 24000)
	assert(t, "peak delay of voice", cs.Tiers[3].PkDelay, "700us")
}

func TestMultiQueueDirection(t *testing.T) {
	assert(t, "from the option", parseOne(t, readFixture(t, "cake_mq_ingress")).Direction, "ingress")

	cs := parseOne(t, readFixture(t, "cake_mq_ifb"))
	assert(t, "from the device", cs.Direction, "ingress")
	assert(t, "sent bytes", cs.SentBytes, 2556898768)
	assert(t, "peak delay", cs.Tiers[2].PkDelay, "234us")
	assert(t, "capacity estimate", cs.CapacityEst, "")
}

// TestMultiQueueWithZeroHandle covers a cake_mq set as the default qdisc. The
// kernel gives it the handle zero, which tc omits from the parent of a queue.
func TestMultiQueueWithZeroHandle(t *testing.T) {
	cs := parseOne(t, "qdisc cake_mq 0: dev eth0 root \n"+
		withHeader("qdisc cake 0: dev eth0 parent :2 bandwidth unlimited")+
		withHeader("qdisc cake 0: dev eth0 parent :1 bandwidth unlimited"))
	assert(t, "sent packets", cs.SentPkts, 600)
	assert(t, "ID", cs.ID, "eth0")
}

// TestMultiQueueIdleQueue checks that a queue without traffic does not affect
// the packet sizes.
func TestMultiQueueIdleQueue(t *testing.T) {
	idle := strings.Replace(withHeader("qdisc cake 0: dev eth0 parent 1:1"), "28 /    1500", "65535 /       0", 1)
	cs := parseOne(t, "qdisc cake_mq 1: dev eth0 root \n"+idle+withHeader("qdisc cake 0: dev eth0 parent 1:2"))
	assert(t, "smallest packet", cs.MinNetSize, "28")
	assert(t, "largest packet", cs.MaxNetSize, "1500")
}

func TestMultiQueuesOnTwoInterfaces(t *testing.T) {
	stats := parse("qdisc cake_mq 1: dev a root \nqdisc cake_mq 1: dev b root \n" +
		withHeader("qdisc cake 0: dev a parent 1:1") + withHeader("qdisc cake 0: dev b parent 1:1") +
		withHeader("qdisc cake 0: dev b parent 1:2"))
	if len(stats) != 2 {
		t.Fatalf("got %d instances, want 2", len(stats))
	}
	assert(t, "packets on a", stats[0].SentPkts, 300)
	assert(t, "packets on b", stats[1].SentPkts, 600)
}

func TestNoInstances(t *testing.T) {
	for _, output := range []string{
		"", "\n\n", "qdisc", "qdisc ", "qdisc cake", "qdisc cake 1:", "qdisc cake 1: dev", "Sent 1 bytes",
		"qdisc noqueue 0: dev cake root refcnt 2 \n Sent 0 bytes 0 pkt (dropped 0, overlimits 0 requeues 0) \n",
		"qdisc fq_codel 0: dev eth0 parent :1 limit 10240p\n",
	} {
		if stats := parse(output); stats == nil || len(stats) != 0 {
			t.Errorf("%q: got %v, want an empty slice", output, stats)
		}
	}
}

// FuzzParse checks that no input can make the parser panic or return an
// incomplete instance.
func FuzzParse(f *testing.F) {
	for _, name := range []string{"standalone", "besteffort", "cake_mq", "many_qdiscs"} {
		f.Add(readFixture(f, name))
	}
	f.Fuzz(func(t *testing.T, output string) {
		for _, cs := range parse(output) {
			if cs.Tiers == nil || cs.ID == "" {
				t.Errorf("incomplete instance: %+v", cs)
			}
		}
	})
}

func BenchmarkParse(b *testing.B) {
	p := New(link.NameClassifier{})
	for _, name := range []string{"standalone", "cake_mq", "many_qdiscs"} {
		output := []byte(readFixture(b, name))
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				p.Parse(output, time.Time{})
			}
		})
	}
}
