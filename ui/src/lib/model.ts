// Turns the agent's snapshot into the machine's topology: the host in the middle and everything the collectors
// found around it, grouped in layers like the Valtopo panel's map (network, workloads, storage, software).
// The topology map and the inventory table are two views of this same model.
import type { CollectorId, CollectorView, Container, Disk, DiskHealth, NetworkInterface, Process, Service, Snapshot } from './types'

export type Health = 'healthy' | 'warning' | 'critical' | 'offline' | 'unknown'

export type NodeKind = 'host' | 'interface' | 'disk' | 'smart' | 'container' | 'service' | 'process' | 'packages'

export type LayerId = 'network' | 'workloads' | 'storage' | 'software'

/** One item on the map / one row in the inventory. */
export interface MapNode {
  id: string
  kind: NodeKind
  name: string
  health: Health
  /** Short secondary text (image, state, mount usage …), already human readable. */
  subtitle?: string
  /** Original record from the snapshot, shown in the detail panel. */
  record: unknown
}

/** A group of nodes inside a layer, filled by one collector. */
export interface NodeGroup {
  id: NodeKind
  collector: CollectorId
  nodes: MapNode[]
  /** Collector state when it produced nothing useful (disabled, denied, unsupported, not run yet). */
  state: CollectorView | undefined
}

export interface Layer {
  id: LayerId
  /** CSS color of the layer frame (panel layer palette). */
  color: string
  groups: NodeGroup[]
}

const LAYER_COLORS: Record<LayerId, string> = {
  network: 'var(--layer-blue)',
  workloads: 'var(--layer-teal)',
  storage: 'var(--layer-amber)',
  software: 'var(--layer-slate)',
}

export function diskHealth(disk: Disk): Health {
  if (disk.usedPct >= 90 || disk.inodesUsedPct >= 90) return 'critical'
  if (disk.usedPct >= 80 || disk.inodesUsedPct >= 80) return 'warning'
  return 'healthy'
}

function interfaceHealth(item: NetworkInterface): Health {
  return item.errorsIn + item.errorsOut > 0 ? 'warning' : 'healthy'
}

export function containerHealth(item: Container): Health {
  if (item.state === 'running' && item.health === 'unhealthy') return 'critical'
  if (item.state === 'running' && item.health === 'starting') return 'warning'
  switch (item.state) {
    case 'running': return 'healthy'
    case 'restarting':
    case 'paused': return 'warning'
    case 'dead': return 'critical'
    case 'exited':
    case 'created': return 'offline'
    default: return 'unknown'
  }
}

function serviceHealth(item: Service): Health {
  switch (item.state) {
    case 'running':
    case 'exited':
    case 'listening':
    case 'active': return 'healthy'
    case 'failed': return 'critical'
    case 'stopped':
    case 'dead': return 'offline'
    default: return 'warning'
  }
}

function smartHealth(item: DiskHealth): Health {
  return item.healthy ? 'healthy' : 'critical'
}

/** Overall health of the machine. Only resource exhaustion (CPU, memory, a full disk) and failing disks make the
 * machine critical; a failed service or a stopped container is a warning, because many systems carry a few of those
 * on purpose. */
export function hostHealth(snapshot: Snapshot, layers: Layer[]): Health {
  const sample = snapshot.latest.sample
  const load = Math.max(sample.cpu?.usage ?? 0, sample.memory?.usedPct ?? 0)
  let health: Health = load >= 95 ? 'critical' : load >= 85 ? 'warning' : 'healthy'
  for (const node of allNodes(layers)) {
    const hard = node.kind === 'disk' || node.kind === 'smart'
    if (node.health === 'critical' && hard) health = 'critical'
    else if ((node.health === 'critical' || node.health === 'warning') && health === 'healthy') health = 'warning'
  }
  return health
}

const HEALTH_RANK: Record<Health, number> = { critical: 0, warning: 1, unknown: 2, offline: 3, healthy: 4 }

/** Problems first, then alphabetical: what needs attention is always at the top of a group. */
function sortNodes(nodes: MapNode[]): MapNode[] {
  return nodes.sort((a, b) => HEALTH_RANK[a.health] - HEALTH_RANK[b.health] || a.name.localeCompare(b.name))
}

/** Builds the layers around the host from a snapshot. */
export function buildLayers(snapshot: Snapshot): Layer[] {
  const sample = snapshot.latest.sample
  const collector = (id: CollectorId) => snapshot.collectors.find(item => item.id === id)
  const group = (id: NodeKind, collectorId: CollectorId, nodes: MapNode[]): NodeGroup => ({
    id, collector: collectorId, nodes: sortNodes(nodes), state: collector(collectorId),
  })

  const interfaces = (sample.network ?? []).map<MapNode>(item => ({
    id: `interface:${item.iface}`, kind: 'interface', name: item.iface, health: interfaceHealth(item), record: item,
  }))
  const containers = (sample.containers ?? []).map<MapNode>(item => ({
    id: `container:${item.name}`, kind: 'container', name: item.name, health: containerHealth(item), subtitle: item.image, record: item,
  }))
  const services = (sample.services ?? []).map<MapNode>(item => ({
    id: `service:${item.name}`, kind: 'service', name: item.name, health: serviceHealth(item), subtitle: item.state, record: item,
  }))
  const processes = (sample.processes ?? []).map<MapNode>((item: Process, index) => ({
    id: `process:${index}:${item.name}`, kind: 'process', name: item.name, health: 'healthy', record: item,
  }))
  const disks = (sample.disks ?? []).map<MapNode>(item => ({
    id: `disk:${item.mount}`, kind: 'disk', name: item.mount, health: diskHealth(item), record: item,
  }))
  const smart = (sample.diskHealth ?? []).map<MapNode>(item => ({
    id: `smart:${item.device}`, kind: 'smart', name: item.device, health: smartHealth(item), record: item,
  }))
  const packages: MapNode[] = snapshot.packages.count > 0
    ? [{ id: 'packages', kind: 'packages', name: snapshot.packages.manager, health: 'healthy', record: snapshot.packages }]
    : []

  return [
    { id: 'network', color: LAYER_COLORS.network, groups: [group('interface', 'network', interfaces)] },
    {
      id: 'workloads',
      color: LAYER_COLORS.workloads,
      groups: [group('container', 'containers', containers), group('service', 'services', services), group('process', 'processes', processes)],
    },
    { id: 'storage', color: LAYER_COLORS.storage, groups: [group('disk', 'disk', disks), group('smart', 'diskHealth', smart)] },
    { id: 'software', color: LAYER_COLORS.software, groups: [group('packages', 'packages', packages)] },
  ]
}

/** Every node of every layer, flattened (search, inventory, counts). */
export function allNodes(layers: Layer[]): MapNode[] {
  return layers.flatMap(layer => layer.groups.flatMap(group => group.nodes))
}

/** Case-insensitive match on name and subtitle. */
export function matches(node: MapNode, query: string): boolean {
  if (!query) return true
  const needle = query.toLocaleLowerCase()
  return node.name.toLocaleLowerCase().includes(needle) || (node.subtitle ?? '').toLocaleLowerCase().includes(needle)
}
