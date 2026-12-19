// Package types defines the data that cake-stats collects and serves.
package types

import "time"

//go:generate easyjson -all

// CakeTier holds the statistics of one CAKE tin.
type CakeTier struct {
	Name     string `json:"name"`
	Thresh   string `json:"thresh"`
	Target   string `json:"target"`
	Interval string `json:"interval"`
	PkDelay  string `json:"pk_delay"`
	AvDelay  string `json:"av_delay"`
	SpDelay  string `json:"sp_delay"`
	Backlog  string `json:"backlog"`
	Pkts     uint64 `json:"pkts"`
	Bytes    uint64 `json:"bytes"`
	WayInds  uint64 `json:"way_inds"`
	WayMiss  uint64 `json:"way_miss"`
	WayCols  uint64 `json:"way_cols"`
	Drops    uint64 `json:"drops"`
	Marks    uint64 `json:"marks"`
	AckDrop  uint64 `json:"ack_drop"`
	SpFlows  uint64 `json:"sp_flows"`
	BkFlows  uint64 `json:"bk_flows"`
	UnFlows  uint64 `json:"un_flows"`
	MaxLen   uint64 `json:"max_len"`
	Quantum  uint64 `json:"quantum"`
}

// CakeStats holds the configuration and statistics of one CAKE instance.
type CakeStats struct {
	// ID identifies the instance across polls. It is the interface name for a
	// root qdisc. For a child qdisc the class ID of its parent follows, after a
	// space, as several instances can share one interface.
	ID        string `json:"id"`
	Interface string `json:"interface"`
	Handle    string `json:"handle"`
	// Parent is the class ID of the parent, such as "1:10", or empty for a
	// root qdisc.
	Parent       string `json:"parent"`
	Direction    string `json:"direction"`
	Bandwidth    string `json:"bandwidth"`
	DiffservMode string `json:"diffserv_mode"`
	RTT          string `json:"rtt"`
	Overhead     string `json:"overhead"`
	DualMode     string `json:"dual_mode"`
	FwmarkMask   string `json:"fwmark_mask"`
	NATEnabled   bool   `json:"nat_enabled"`
	// ATMMode is the framing compensation: "atm", "ptm" or "noatm".
	ATMMode string `json:"atm_mode"`
	// MPU is the minimum packet unit, or empty if none is configured.
	MPU         string `json:"mpu"`
	WashEnabled bool   `json:"wash_enabled"`
	MemLimit    string `json:"memlimit"`
	RawHeader   string `json:"raw_header"`

	SentBytes  uint64 `json:"sent_bytes"`
	SentPkts   uint64 `json:"sent_pkts"`
	Dropped    uint64 `json:"dropped"`
	Overlimits uint64 `json:"overlimits"`
	Requeues   uint64 `json:"requeues"`

	BacklogBytes string `json:"backlog_bytes"`
	BacklogPkts  uint64 `json:"backlog_pkts"`

	MemoryUsed  string `json:"memory_used"`
	MemoryTotal string `json:"memory_total"`
	CapacityEst string `json:"capacity_estimate"`

	MinNetSize   string `json:"min_net_size"`
	MaxNetSize   string `json:"max_net_size"`
	MinAdjSize   string `json:"min_adj_size"`
	MaxAdjSize   string `json:"max_adj_size"`
	AvgHdrOffset string `json:"avg_hdr_offset"`

	Tiers     []CakeTier `json:"tiers"`
	UpdatedAt time.Time  `json:"updated_at"`

	// The fields below are computed by history.Store. The rates are zero on the
	// first poll, as there is no earlier sample to compare with.
	TxBytesPerS  float64 `json:"tx_bytes_per_s"`
	DropsPerS    float64 `json:"drops_per_s"`
	MaxAvDelayMs float64 `json:"max_av_delay_ms"`
	MaxPkDelayMs float64 `json:"max_pk_delay_ms"`
}

// HistorySample is one point of the history of a CAKE instance.
type HistorySample struct {
	T  float64 `json:"t"`  // Unix time in seconds, with millisecond precision
	Tx float64 `json:"tx"` // Throughput in bytes per second
	Av float64 `json:"av"` // Highest average delay of any tin, in milliseconds
	Pk float64 `json:"pk"` // Highest peak delay of any tin, in milliseconds
	Dr float64 `json:"dr"` // Dropped packets per second
}

// StatsResponse is the message sent to clients on every poll.
type StatsResponse struct {
	Interfaces []CakeStats `json:"interfaces"`
	// UpdatedAt is the Unix time of the last successful poll, in the form used
	// by HistorySample. It is zero if no poll has succeeded.
	UpdatedAt float64 `json:"updated_at"`
	// IntervalMs is the time between polls, in milliseconds.
	IntervalMs int64 `json:"interval_ms"`
	// HistoryCapacity is the number of samples kept per instance.
	HistoryCapacity int `json:"history_capacity"`
	// Error explains why the latest poll failed. It is empty if the poll
	// succeeded.
	Error string `json:"error"`
}

// HistoryResponse maps the ID of each CAKE instance to its samples, oldest
// first.
type HistoryResponse map[string][]HistorySample
