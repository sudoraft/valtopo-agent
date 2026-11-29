// Inventory export: everything on the machine as JSON (full records) or CSV (one row per item), saved in the browser.
// Nothing is uploaded anywhere; the file is built from data already in the page.
import type { MapNode } from './model'
import type { Host, Package } from './types'

function save(name: string, type: string, content: string) {
  const url = URL.createObjectURL(new Blob([content], { type }))
  const link = document.createElement('a')
  link.href = url
  link.download = name
  document.body.append(link)
  link.click()
  link.remove()
  setTimeout(() => URL.revokeObjectURL(url), 1000)
}

/** The hostname is reduced to characters that are safe in a file name on every platform. */
function fileName(host: string, extension: string) {
  const stamp = new Date().toISOString().slice(0, 19).replace(/[:T]/g, '-')
  const safe = host.replace(/[^\w.-]+/g, '_').replace(/^[.-]+/, '').slice(0, 64)
  return `${safe || 'machine'}-inventory-${stamp}.${extension}`
}

export function exportJSON(host: Host | null, hostname: string, nodes: MapNode[], packages: Package[]) {
  const items = nodes.map(node => ({ kind: node.kind, name: node.name, health: node.health, data: node.record }))
  save(fileName(hostname, 'json'), 'application/json', JSON.stringify({ exportedAt: new Date().toISOString(), host, items, packages }, null, 2))
}

/**
 * CSV with a fixed set of columns; values are quoted so names with commas or quotes stay intact. Names come from the
 * machine (containers, processes, packages), so a value a spreadsheet would run as a formula (leading = + - @, tab
 * or carriage return) gets a leading apostrophe and is read as text.
 */
export function exportCSV(hostname: string, nodes: MapNode[], packages: Package[], detail: (node: MapNode) => string) {
  const quote = (value: string) => `"${(/^[=+\-@\t\r]/.test(value) ? `'${value}` : value).replace(/"/g, '""')}"`
  const lines = [['kind', 'name', 'health', 'detail'].join(',')]
  for (const node of nodes) lines.push([node.kind, node.name, node.health, detail(node)].map(quote).join(','))
  for (const item of packages) lines.push(['package', item.name, 'installed', item.version ?? ''].map(quote).join(','))
  save(fileName(hostname, 'csv'), 'text/csv', `﻿${lines.join('\r\n')}\r\n`)
}
