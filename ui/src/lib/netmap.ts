// The connection map model: who talks to this machine, on which port, which program answers, and where those
// programs connect to. It is built from the connections collector (local only). Layout is left to the page: programs
// are cards with their ports inside, inbound clients on the left, outbound destinations on the right.
import type { Container, Host, Listener, ListenerScope, Peer, PeerScope, Sockets } from './types'

export interface MapPort {
  id: string
  proto: 'tcp' | 'udp'
  port: number
  /** Every address the port is bound to (0.0.0.0, ::, 127.0.0.1 …). */
  addresses: string[]
  /** The most exposed binding: all > address > loopback. */
  scope: ListenerScope
  ownerId: string
  /** Inbound connections from other machines. */
  inbound: number
  /** Calls from programs on this machine. */
  internal: number
  /** Container port behind a published port ("80/tcp"), when Docker publishes it. */
  containerPort?: string
}

export interface MapOwner {
  id: string
  name: string
  kind: 'process' | 'container' | 'unknown'
  pids: number[]
  container?: Container
  ports: string[]
  /** At least one port is reachable from other machines. */
  exposed: boolean
  outbound: number
}

export interface MapRemote {
  id: string
  kind: 'client' | 'dest'
  ip: string
  /** dest only: the port connected to. */
  port?: number
  scope: PeerScope
  count: number
  /** Ports (client) or owners (dest) it is linked to. */
  links: string[]
}

export interface MapEdge {
  id: string
  from: string
  to: string
  kind: 'inbound' | 'outbound' | 'internal'
  count: number
  scope?: PeerScope
}

export interface NetMap {
  ports: MapPort[]
  /** Programs that listen on a port, exposed ones first. */
  services: MapOwner[]
  /** Programs that only connect out. */
  others: MapOwner[]
  clients: MapRemote[]
  dests: MapRemote[]
  edges: MapEdge[]
}

export interface MapOptions {
  udp: boolean
  /** Show connections to loopback addresses that do not match a listener (and inbound loopback clients). */
  loopback: boolean
}

const SCOPE_RANK: Record<ListenerScope, number> = { loopback: 0, address: 1, all: 2 }

/** Strips a CIDR suffix and an IPv6 zone. */
function plainIp(value: string): string {
  return value.split('/')[0]!.split('%')[0]!
}

/** Parses Docker's published port text ("*:8080→80/tcp", "127.0.0.1:5432→5432/tcp"). */
function publishedPorts(container: Container): { hostPort: number, proto: string, target: string }[] {
  const result: { hostPort: number, proto: string, target: string }[] = []
  for (const text of container.ports ?? []) {
    const match = /:(\d+)→(\d+)\/(\w+)$/.exec(text)
    if (match) result.push({ hostPort: Number(match[1]), proto: match[3]!, target: `${match[2]}/${match[3]}` })
  }
  return result
}

/** Builds the map model. */
export function buildNetMap(sockets: Sockets, containers: Container[], host: Host | null, options: MapOptions): NetMap {
  const own = new Set<string>(['127.0.0.1', '::1', ...(host?.ips ?? []).map(plainIp)])
  const isLocal = (ip: string) => own.has(ip) || ip.startsWith('127.')

  const ports = new Map<string, MapPort>()
  const owners = new Map<string, MapOwner>()
  const ensureOwner = (id: string, init: () => MapOwner) => {
    let owner = owners.get(id)
    if (!owner) {
      owner = init()
      owners.set(id, owner)
    }
    return owner
  }
  const processOwner = (name: string | undefined, pid?: number) => {
    const id = name ? `proc:${name}` : 'proc:?'
    const owner = ensureOwner(id, () => ({ id, name: name || '?', kind: name ? 'process' : 'unknown', pids: [], ports: [], exposed: false, outbound: 0 }))
    if (pid && !owner.pids.includes(pid)) owner.pids.push(pid)
    return owner
  }

  // Published container ports: the container, not docker-proxy, answers them.
  const published = new Map<string, { container: Container, target: string }>()
  for (const container of containers) {
    if (container.state !== 'running') continue
    for (const item of publishedPorts(container)) published.set(`${item.proto}:${item.hostPort}`, { container, target: item.target })
  }

  for (const listener of sockets.listeners as Listener[]) {
    if (listener.proto === 'udp' && !options.udp) continue
    const id = `${listener.proto}:${listener.port}`
    let port = ports.get(id)
    if (!port) {
      port = { id, proto: listener.proto, port: listener.port, addresses: [], scope: listener.scope, ownerId: '', inbound: 0, internal: 0 }
      ports.set(id, port)
    }
    if (!port.addresses.includes(listener.address)) port.addresses.push(listener.address)
    if (SCOPE_RANK[listener.scope] > SCOPE_RANK[port.scope]) port.scope = listener.scope
    if (port.ownerId && port.ownerId !== 'proc:?') continue
    const container = published.get(id)
    let owner: MapOwner
    if (container) {
      const name = container.container.name
      owner = ensureOwner(`ctr:${name}`, () => ({ id: `ctr:${name}`, name, kind: 'container', pids: [], ports: [], exposed: false, outbound: 0, container: container.container }))
      port.containerPort = container.target
    }
    else {
      owner = processOwner(listener.process, listener.pid)
    }
    if (port.ownerId) {
      const previous = owners.get(port.ownerId)
      if (previous) previous.ports = previous.ports.filter(item => item !== id)
    }
    port.ownerId = owner.id
    owner.ports.push(id)
  }

  const clients = new Map<string, MapRemote>()
  const dests = new Map<string, MapRemote>()
  const edges = new Map<string, MapEdge>()
  const addEdge = (from: string, to: string, kind: MapEdge['kind'], count: number, scope?: PeerScope) => {
    const id = `${kind}|${from}|${to}`
    const edge = edges.get(id)
    if (edge) edge.count += count
    else edges.set(id, { id, from, to, kind, count, scope })
  }

  for (const peer of sockets.peers as Peer[]) {
    const local = isLocal(peer.remoteIp)
    if (peer.direction === 'out') {
      const target = `tcp:${peer.remotePort}`
      const owner = processOwner(peer.process, peer.pid)
      if (local && ports.has(target)) {
        // A program calling a service on this machine.
        if (ports.get(target)!.ownerId === owner.id) continue
        addEdge(owner.id, target, 'internal', peer.count)
        ports.get(target)!.internal += peer.count
        continue
      }
      if (peer.scope === 'loopback' && !options.loopback) continue
      const id = `dest:${peer.remoteIp}:${peer.remotePort}`
      const dest = dests.get(id) ?? { id, kind: 'dest' as const, ip: peer.remoteIp, port: peer.remotePort, scope: peer.scope, count: 0, links: [] }
      dest.count += peer.count
      if (!dest.links.includes(owner.id)) dest.links.push(owner.id)
      dests.set(id, dest)
      owner.outbound += peer.count
      addEdge(owner.id, id, 'outbound', peer.count, peer.scope)
    }
    else {
      const target = `tcp:${peer.localPort}`
      if (!ports.has(target)) continue
      // The other end of an internal call is drawn from the caller's side.
      if (local && (!options.loopback || ports.get(target)!.internal > 0)) continue
      const id = `client:${peer.remoteIp}`
      const client = clients.get(id) ?? { id, kind: 'client' as const, ip: peer.remoteIp, scope: peer.scope, count: 0, links: [] }
      client.count += peer.count
      if (!client.links.includes(target)) client.links.push(target)
      clients.set(id, client)
      ports.get(target)!.inbound += peer.count
      addEdge(id, target, 'inbound', peer.count, peer.scope)
    }
  }

  const all = [...owners.values()]
  for (const owner of all) owner.exposed = owner.ports.some(id => ports.get(id)!.scope !== 'loopback')
  const callers = new Set([...edges.values()].filter(edge => edge.kind === 'internal').map(edge => edge.from))
  const lowest = (owner: MapOwner) => Math.min(...owner.ports.map(id => ports.get(id)!.port))
  const services = all.filter(owner => owner.ports.length).sort((a, b) => Number(b.exposed) - Number(a.exposed) || lowest(a) - lowest(b))
  for (const owner of services) owner.ports.sort((a, b) => ports.get(a)!.port - ports.get(b)!.port)
  // Programs without ports are kept when they connect somewhere; unknown ones without anything are noise.
  const others = all
    .filter(owner => !owner.ports.length && (owner.outbound > 0 || callers.has(owner.id)))
    .sort((a, b) => b.outbound - a.outbound || a.name.localeCompare(b.name))
  const byCount = (a: MapRemote, b: MapRemote) => b.count - a.count || a.ip.localeCompare(b.ip)

  return {
    ports: [...ports.values()], services, others,
    clients: [...clients.values()].sort(byCount), dests: [...dests.values()].sort(byCount), edges: [...edges.values()],
  }
}

/** Every owner of the map. */
export function allOwners(map: NetMap): MapOwner[] {
  return [...map.services, ...map.others]
}

/** Ids of everything directly linked to an item (for highlighting). A card and its ports light up together. */
export function neighbours(map: NetMap, id: string): Set<string> {
  const result = new Set([id])
  const owner = allOwners(map).find(item => item.id === id)
  const port = map.ports.find(item => item.id === id)
  const group = new Set([id, ...(owner?.ports ?? []), ...(port ? [port.ownerId] : [])])
  for (const item of group) result.add(item)
  for (const edge of map.edges) {
    if (group.has(edge.from)) result.add(edge.to)
    if (group.has(edge.to)) result.add(edge.from)
  }
  // A port's callers and clients also light up their own cards.
  for (const item of [...result]) {
    const linkedPort = map.ports.find(p => p.id === item)
    if (linkedPort) result.add(linkedPort.ownerId)
  }
  return result
}
