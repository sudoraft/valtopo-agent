// Package protocol holds the data types of the v1 protocol between the agent and the Valtopo server.
// See docs/protocol.md. Field names match the server contract exactly.
package protocol

import (
	"encoding/json"
	"time"
)

// Endpoint paths.
const (
	PathEnroll     = "/v1/enroll"
	PathReport     = "/v1/report"
	PathInventory  = "/v1/inventory"
	PathDisconnect = "/v1/disconnect"
)

// Limits; the server rejects anything larger.
const (
	// MinRequestInterval is the shortest gap the server accepts between two requests of the same agent.
	MinRequestInterval = 30 * time.Second
	// MaxSamplesPerReport is the largest number of samples in one report.
	MaxSamplesPerReport = 500
	// MaxReportBytes is the largest uncompressed report size.
	MaxReportBytes = 1 << 20
)

// Envelope wraps every server response.
type Envelope[T any] struct {
	Code        int    `json:"code"`
	MessageCode string `json:"messageCode"`
	Data        T      `json:"data"`
	// Error carries extra details of an error response; its shape depends on MessageCode (see ErrorDetail).
	Error json.RawMessage `json:"error,omitempty"`
}

// ErrorDetail is the part of an error envelope's "error" object the agent understands.
type ErrorDetail struct {
	// IP is the client address the server saw; set with AGENT_IP_DENIED so the administrator can allow it.
	IP string `json:"ip"`
}

// Token formats. The Token ID is public; the Token Secret is shown once in the panel. Both are used only to enroll
// and are never stored by the agent.
const (
	TokenIDPrefix     = "vt_id_"
	TokenSecretPrefix = "vt_sec_"
	// TokenIDMaxLen and TokenSecretMaxLen are generous upper bounds (today 26 and 47 characters).
	TokenIDMaxLen     = 40
	TokenSecretMaxLen = 64
)

// EnrollRequest enrolls an agent with an enrollment token (Token ID + Token Secret).
type EnrollRequest struct {
	TokenID      string `json:"tokenId"`
	TokenSecret  string `json:"tokenSecret"`
	PublicKey    string `json:"publicKey"`
	Hostname     string `json:"hostname"`
	MachineID    string `json:"machineId"`
	Platform     string `json:"platform"`
	Arch         string `json:"arch"`
	AgentVersion string `json:"agentVersion"`
	// DisplayName is the name the machine's administrator suggests for the panel (optional; a name set in the
	// panel wins).
	DisplayName string `json:"displayName"`
}

// EnrollResponse is the result of enrolling.
type EnrollResponse struct {
	AgentID           string `json:"agentId"`
	EnvironmentID     string `json:"environmentId"`
	EnvironmentName   string `json:"environmentName"`
	ReportIntervalSec int    `json:"reportIntervalSec"`
}

// CPU is processor usage.
type CPU struct {
	Usage float64 `json:"usage"`
	Load1 float64 `json:"load1"`
	Cores int     `json:"cores"`
}

// Memory is memory and swap usage.
type Memory struct {
	UsedPct     float64 `json:"usedPct"`
	TotalBytes  uint64  `json:"totalBytes"`
	SwapUsedPct float64 `json:"swapUsedPct"`
}

// Disk is usage and IO throughput of one mount point.
type Disk struct {
	Mount         string  `json:"mount"`
	UsedPct       float64 `json:"usedPct"`
	InodesUsedPct float64 `json:"inodesUsedPct"`
	TotalBytes    uint64  `json:"totalBytes"`
	ReadBps       float64 `json:"readBps"`
	WriteBps      float64 `json:"writeBps"`
}

// Network is traffic and error counts of one interface.
type Network struct {
	Iface     string  `json:"iface"`
	RxBps     float64 `json:"rxBps"`
	TxBps     float64 `json:"txBps"`
	ErrorsIn  uint64  `json:"errorsIn"`
	ErrorsOut uint64  `json:"errorsOut"`
}

// Service is the state of a service.
type Service struct {
	Name  string `json:"name"`
	State string `json:"state"`
}

// Container is a Docker/Podman container. Resource figures are filled for running containers only; rates are per
// second since the previous collection.
type Container struct {
	ID            string   `json:"id,omitempty"`
	Name          string   `json:"name"`
	Image         string   `json:"image"`
	State         string   `json:"state"`
	Status        string   `json:"status"`
	Health        string   `json:"health,omitempty"`
	Project       string   `json:"project,omitempty"`
	Service       string   `json:"service,omitempty"`
	Ports         []string `json:"ports,omitempty"`
	Networks      []string `json:"networks,omitempty"`
	CreatedAt     int64    `json:"createdAt,omitempty"`
	CPUPct        float64  `json:"cpuPct"`
	MemBytes      uint64   `json:"memBytes"`
	MemLimit      uint64   `json:"memLimit"`
	NetRxBps      float64  `json:"netRxBps"`
	NetTxBps      float64  `json:"netTxBps"`
	BlockReadBps  float64  `json:"blockReadBps"`
	BlockWriteBps float64  `json:"blockWriteBps"`
	Pids          int      `json:"pids"`
}

// Process is one of the top resource consumers. Arguments are never sent.
type Process struct {
	Name   string  `json:"name"`
	CPUPct float64 `json:"cpuPct"`
	MemPct float64 `json:"memPct"`
}

// DiskHealth is the SMART health of a device.
type DiskHealth struct {
	Device  string `json:"device"`
	Healthy bool   `json:"healthy"`
	TempC   int    `json:"tempC"`
}

// Sample is one point in time. Fields of disabled or denied collectors stay empty.
type Sample struct {
	At         time.Time    `json:"at"`
	CPU        *CPU         `json:"cpu,omitempty"`
	Memory     *Memory      `json:"memory,omitempty"`
	Disks      []Disk       `json:"disks,omitempty"`
	Network    []Network    `json:"network,omitempty"`
	Services   []Service    `json:"services,omitempty"`
	Containers []Container  `json:"containers,omitempty"`
	Processes  []Process    `json:"processes,omitempty"`
	DiskHealth []DiskHealth `json:"diskHealth,omitempty"`
}

// CollectorState is the state of a collector.
type CollectorState struct {
	ID     string `json:"id"`
	State  string `json:"state"`
	Reason string `json:"reason,omitempty"`
}

// ReportRequest is a batch of samples.
type ReportRequest struct {
	Samples    []Sample         `json:"samples"`
	Collectors []CollectorState `json:"collectors"`
}

// ReportResponse is the result of a report.
type ReportResponse struct {
	Accepted       int `json:"accepted"`
	NextRequestSec int `json:"nextRequestSec"`
}

// Host is system information.
type Host struct {
	Hostname  string   `json:"hostname"`
	OS        string   `json:"os"`
	OSVersion string   `json:"osVersion"`
	Kernel    string   `json:"kernel"`
	Arch      string   `json:"arch"`
	UptimeSec uint64   `json:"uptimeSec"`
	CPUModel  string   `json:"cpuModel"`
	IPs       []string `json:"ips"`
	// DisplayName is the administrator's suggested panel name; an empty value clears it.
	DisplayName string `json:"displayName"`
}

// Package is an installed package and its version.
type Package struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

// PackageChange is a package whose version changed.
type PackageChange struct {
	Name string `json:"name"`
	From string `json:"from"`
	To   string `json:"to"`
}

// Packages is the package diff; when Full is true the whole list is in Added.
type Packages struct {
	Manager string          `json:"manager"`
	Hash    string          `json:"hash"`
	Full    bool            `json:"full"`
	Added   []Package       `json:"added"`
	Removed []Package       `json:"removed"`
	Changed []PackageChange `json:"changed"`
}

// InventoryRequest carries host information and the package diff.
type InventoryRequest struct {
	Host     *Host     `json:"host,omitempty"`
	Packages *Packages `json:"packages,omitempty"`
}

// InventoryResponse is the result of an inventory.
type InventoryResponse struct {
	ResyncPackages bool `json:"resyncPackages"`
	NextRequestSec int  `json:"nextRequestSec"`
}
