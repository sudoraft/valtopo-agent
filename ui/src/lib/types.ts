// Shapes of the agent's local API (internal/localui/api.go). Field names match the Go JSON tags.

export type CollectorId =
  | 'cpu' | 'memory' | 'disk' | 'network' | 'host' | 'packages' | 'services' | 'containers' | 'processes' | 'diskHealth' | 'connections'

export type CollectorState = 'ok' | 'denied' | 'disabled' | 'unsupported' | ''

export interface Session {
  authenticated: boolean
  csrf: string
  user: string
  version: string
  hostname: string
  lockedSeconds: number
}

export interface Status {
  enrolled: boolean
  revoked: boolean
  agentId: string
  environmentId: string
  environmentName: string
  server: string
  enrolledAt: string
  lastSuccessAt: string
  lastRequestAt: string
  lastError?: string
  lastErrorAt: string
  /** The last delivery failed because the server does not accept this machine's IP address. */
  ipDenied?: boolean
  /** The address the server saw, when it sent one; it goes on the token's allowed IP list in the panel. */
  deniedIp?: string
  queueCount: number
  queueBytes: number
  pendingInventory: boolean
  paused: boolean
  disconnecting: boolean
  delivery: Delivery
  /** Panel name suggested on this machine; a name set in the panel wins. */
  displayName: string
  version: string
  platform: string
  hostname: string
}

/** Totals of what this enrollment sent; no log of past deliveries is kept. */
export interface Delivery {
  since: string
  requests: number
  succeeded: number
  failed: number
  deferred: number
  reports: number
  inventories: number
  samples: number
  bytes: number
  lastBytes: number
  lastKind: '' | 'report' | 'inventory'
  lastAt: string
  lastOutcome: '' | 'ok' | 'deferred' | 'failed'
}

export interface Host {
  hostname: string
  os: string
  osVersion: string
  kernel: string
  arch: string
  uptimeSec: number
  cpuModel: string
  ips: string[]
}

export interface Disk {
  mount: string
  usedPct: number
  inodesUsedPct: number
  totalBytes: number
  readBps: number
  writeBps: number
}

export interface NetworkInterface {
  iface: string
  rxBps: number
  txBps: number
  errorsIn: number
  errorsOut: number
}

export interface Service {
  name: string
  state: string
}

export interface Container {
  id?: string
  name: string
  image: string
  state: string
  status: string
  health?: 'healthy' | 'unhealthy' | 'starting'
  project?: string
  service?: string
  ports?: string[]
  networks?: string[]
  createdAt?: number
  cpuPct: number
  memBytes: number
  memLimit: number
  netRxBps: number
  netTxBps: number
  blockReadBps: number
  blockWriteBps: number
  pids: number
}

export interface Process {
  name: string
  cpuPct: number
  memPct: number
}

export interface DiskHealth {
  device: string
  healthy: boolean
  tempC: number
}

export interface Sample {
  at: string
  cpu?: { usage: number, load1: number, cores: number }
  memory?: { usedPct: number, totalBytes: number, swapUsedPct: number }
  disks?: Disk[]
  network?: NetworkInterface[]
  services?: Service[]
  containers?: Container[]
  processes?: Process[]
  diskHealth?: DiskHealth[]
}

export interface CollectorView {
  id: CollectorId
  /** local: the data stays on this machine (the connection map); it is never sent to Valtopo. */
  kind: 'metric' | 'inventory' | 'local'
  enabled: boolean
  intervalSec: number
  minSec: number
  state: CollectorState
  reason?: string
  hint?: string
  checkedAt: string
}

export interface HostPoint {
  at: string
  cpu: number
  memory: number
  disk: number
  rxBps: number
  txBps: number
  running: number
}

export interface ContainerPoint {
  at: string
  cpu: number
  memBytes: number
  rxBps: number
  txBps: number
}

export interface Snapshot {
  status: Status
  host: Host | null
  latest: { sample: Sample, sockets?: Sockets, collectedAt: Partial<Record<CollectorId, string>> }
  packages: { manager: string, count: number }
  collectors: CollectorView[]
  /** Short in-memory history kept by the agent for charts (two hours for the machine, one hour per container). */
  history: { host: HostPoint[], containers: Record<string, ContainerPoint[]> }
  monitor: MonitorSummary
}

// ── Connections (local only) ───────────────────────────────────────────────

export type ListenerScope = 'loopback' | 'all' | 'address'
export type PeerScope = 'loopback' | 'private' | 'public'

/** A port this machine accepts connections (TCP) or datagrams (UDP) on. */
export interface Listener {
  proto: 'tcp' | 'udp'
  address: string
  port: number
  process?: string
  pid?: number
  scope: ListenerScope
}

/** Established TCP connections between one local process and one remote address. */
export interface Peer {
  direction: 'in' | 'out'
  process?: string
  pid?: number
  /** in: the listener the remote side connected to. */
  localPort?: number
  remoteIp: string
  /** out: the port we connected to. */
  remotePort?: number
  scope: PeerScope
  count: number
}

export interface Sockets {
  listeners: Listener[]
  peers: Peer[]
  /** Sockets whose owning process could not be read (other users' processes without privileges). */
  hidden: number
  total: number
}

// ── Monitoring (local only) ────────────────────────────────────────────────

export type Severity = 'info' | 'warning' | 'critical'

export interface AgentEvent {
  id: number
  at: string
  severity: Severity
  /** Machine-readable kind, e.g. container.stopped, port.opened, check.down. */
  kind: string
  subject: string
  /** Already in the interface language. */
  message: string
}

export interface MonitorSummary {
  events: AgentEvent[]
  eventCounts24h: Partial<Record<Severity, number>>
}

/** How this agent relates to Valtopo; the connection is optional. */
export type ConnectionMode = 'standalone' | 'connected' | 'paused' | 'revoked' | 'disconnecting' | 'problem' | 'waiting'

export function connectionMode(status: Status | undefined): ConnectionMode {
  if (!status) return 'waiting'
  if (status.disconnecting) return 'disconnecting'
  if (!status.enrolled) return 'standalone'
  if (status.revoked) return 'revoked'
  if (status.paused) return 'paused'
  if (status.lastError) return 'problem'
  const fresh = status.lastSuccessAt && Date.now() - new Date(status.lastSuccessAt).getTime() < 3 * 60_000
  return fresh ? 'connected' : 'waiting'
}

export interface Package {
  name: string
  version: string
}

export interface Privacy {
  mounts: string[]
  interfaces: string[]
  packages: string[]
}

export interface AuditEntry {
  at: string
  actor: string
  action: string
  detail: string
}

/** How the local UI is exposed (config.yaml, read-only in the UI). */
export interface Access {
  host: string
  port: number
  scheme: 'http' | 'https'
  /** Listens on loopback only. */
  local: boolean
  /** Addresses or CIDR ranges allowed from other machines; this machine is always allowed. */
  allowedIps: string[]
  customCertificate: boolean
  configPath: string
  sessionIdleSec: number
  sessionLifetimeSec: number
}
