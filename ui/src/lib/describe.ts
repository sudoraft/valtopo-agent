// Human-readable facts about a topology node, shared by the map's detail panel and the inventory table.
import type { MapNode } from './model'
import { bytes, number, percent, rate } from './format'
import type { Container, Disk, DiskHealth, NetworkInterface, Process, Service } from './types'

// vue-i18n's t(): the second argument is either named values or a default message.
type Translate = (key: string, arg?: any) => string

export interface Fact {
  label: string
  value: string
  mono?: boolean
}

/** One-line summary shown under the name (tiles) and in the "detail" column (inventory). */
export function summary(node: MapNode, t: Translate, locale: string): string {
  switch (node.kind) {
    case 'interface': {
      const item = node.record as NetworkInterface
      return `↓ ${rate(item.rxBps, locale)} · ↑ ${rate(item.txBps, locale)}`
    }
    case 'disk': {
      const item = node.record as Disk
      return t('describe.diskUsage', { used: percent(item.usedPct, locale), total: bytes(item.totalBytes, locale) })
    }
    case 'smart': {
      const item = node.record as DiskHealth
      return `${item.healthy ? t('describe.smartPassed') : t('describe.smartFailed')}${item.tempC ? ` · ${item.tempC} °C` : ''}`
    }
    case 'container': {
      const item = node.record as Container
      if (item.state !== 'running') return item.image
      return `CPU ${percent(item.cpuPct, locale)} · RAM ${bytes(item.memBytes, locale)}`
    }
    case 'service':
      return t(`describe.serviceState.${(node.record as Service).state}`, (node.record as Service).state)
    case 'process': {
      const item = node.record as Process
      return `CPU ${percent(item.cpuPct, locale)} · RAM ${percent(item.memPct, locale)}`
    }
    case 'packages': {
      const item = node.record as { manager: string, count: number }
      return t('describe.packageCount', { count: number(item.count, locale) })
    }
    default:
      return node.subtitle ?? ''
  }
}

/** Key/value facts for the detail panel. */
export function facts(node: MapNode, t: Translate, locale: string): Fact[] {
  switch (node.kind) {
    case 'interface': {
      const item = node.record as NetworkInterface
      return [
        { label: t('describe.received'), value: rate(item.rxBps, locale), mono: true },
        { label: t('describe.sent'), value: rate(item.txBps, locale), mono: true },
        { label: t('describe.errorsIn'), value: number(item.errorsIn, locale), mono: true },
        { label: t('describe.errorsOut'), value: number(item.errorsOut, locale), mono: true },
      ]
    }
    case 'disk': {
      const item = node.record as Disk
      return [
        { label: t('describe.mount'), value: item.mount, mono: true },
        { label: t('describe.used'), value: percent(item.usedPct, locale), mono: true },
        { label: t('describe.size'), value: bytes(item.totalBytes, locale), mono: true },
        { label: t('describe.inodes'), value: percent(item.inodesUsedPct, locale), mono: true },
        { label: t('describe.read'), value: rate(item.readBps, locale), mono: true },
        { label: t('describe.write'), value: rate(item.writeBps, locale), mono: true },
      ]
    }
    case 'smart': {
      const item = node.record as DiskHealth
      return [
        { label: t('describe.device'), value: item.device, mono: true },
        { label: t('describe.smart'), value: item.healthy ? t('describe.smartPassed') : t('describe.smartFailed') },
        { label: t('describe.temperature'), value: item.tempC ? `${item.tempC} °C` : '—', mono: true },
      ]
    }
    case 'container': {
      const item = node.record as Container
      const list: Fact[] = [
        { label: t('describe.image'), value: item.image, mono: true },
        { label: t('describe.state'), value: t(`describe.containerState.${item.state}`, item.state) },
        { label: t('describe.status'), value: item.status },
      ]
      if (item.health) list.push({ label: t('describe.healthCheck'), value: t(`describe.healthState.${item.health}`) })
      if (item.project) list.push({ label: t('describe.project'), value: item.service ? `${item.project} / ${item.service}` : item.project, mono: true })
      if (item.state === 'running') {
        list.push(
          { label: 'CPU', value: percent(item.cpuPct, locale), mono: true },
          { label: t('describe.memory'), value: item.memLimit ? `${bytes(item.memBytes, locale)} / ${bytes(item.memLimit, locale)}` : bytes(item.memBytes, locale), mono: true },
          { label: t('describe.network'), value: `↓ ${rate(item.netRxBps, locale)} · ↑ ${rate(item.netTxBps, locale)}`, mono: true },
          { label: t('describe.diskIo'), value: `R ${rate(item.blockReadBps, locale)} · W ${rate(item.blockWriteBps, locale)}`, mono: true },
          { label: t('describe.pids'), value: number(item.pids, locale), mono: true },
        )
      }
      if (item.ports?.length) list.push({ label: t('describe.ports'), value: item.ports.join(', '), mono: true })
      if (item.networks?.length) list.push({ label: t('describe.networks'), value: item.networks.join(', '), mono: true })
      return list
    }
    case 'service': {
      const item = node.record as Service
      return [{ label: t('describe.state'), value: t(`describe.serviceState.${item.state}`, item.state) }]
    }
    case 'process': {
      const item = node.record as Process
      return [
        { label: 'CPU', value: percent(item.cpuPct, locale), mono: true },
        { label: t('describe.memory'), value: percent(item.memPct, locale), mono: true },
      ]
    }
    case 'packages': {
      const item = node.record as { manager: string, count: number }
      return [
        { label: t('describe.manager'), value: item.manager, mono: true },
        { label: t('describe.installed'), value: number(item.count, locale), mono: true },
      ]
    }
    default:
      return []
  }
}
