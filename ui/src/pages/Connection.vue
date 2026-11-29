<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import DeliveryStats from '@/components/DeliveryStats.vue'
import DisplayNameForm from '@/components/DisplayNameForm.vue'
import IpDeniedNotice from '@/components/IpDeniedNotice.vue'
import OutgoingData from '@/components/OutgoingData.vue'
import PageHeader from '@/components/PageHeader.vue'
import RefreshControl from '@/components/RefreshControl.vue'
import UiBadge, { type Tone } from '@/components/ui/Badge.vue'
import UiButton from '@/components/ui/Button.vue'
import UiDialog from '@/components/ui/Dialog.vue'
import UiInput from '@/components/ui/Input.vue'
import UiPanel from '@/components/ui/Panel.vue'
import { busy, connectWith, disconnect, failureText, setPaused } from '@/lib/connection'
import { bytes, dateTime, relative } from '@/lib/format'
import { snapshot } from '@/lib/state'
import { connectionMode } from '@/lib/types'
import IconCheck from '~icons/lucide/check'
import IconCloud from '~icons/lucide/cloud'
import IconEye from '~icons/lucide/eye'
import IconEyeOff from '~icons/lucide/eye-off'
import IconHardDrive from '~icons/lucide/hard-drive'
import IconLoader from '~icons/lucide/loader-circle'
import IconPause from '~icons/lucide/pause'
import IconPlay from '~icons/lucide/play'
import IconPlugZap from '~icons/lucide/plug-zap'
import IconShieldOff from '~icons/lucide/shield-off'
import IconUnplug from '~icons/lucide/unplug'
import IconX from '~icons/lucide/x'

// Connection to Valtopo. It is optional: the agent is complete on its own (collection, local UI, topology and
// inventory). Connecting sends the data to the Valtopo panel; pausing and disconnecting are always possible here.
const { t, locale } = useI18n()

const status = computed(() => snapshot.value?.status)
const mode = computed(() => connectionMode(status.value))
const tones: Record<string, Tone> = { standalone: 'neutral', connected: 'ok', waiting: 'warn', problem: 'bad', paused: 'warn', revoked: 'bad', disconnecting: 'warn' }

// The enrollment token comes in two parts. The secret field is masked like a password (pasting works) and can be
// revealed to check what was pasted; neither part is kept after connecting.
const tokenId = ref('')
const tokenSecret = ref('')
const showSecret = ref(false)
const feedback = ref<{ tone: 'ok' | 'bad', text: string } | null>(null)
const confirmDisconnect = ref(false)

function failure(result: { key: string, detail?: string }) {
  feedback.value = { tone: 'bad', text: failureText(t, result) }
}

async function connect() {
  feedback.value = null
  const result = await connectWith(tokenId.value, tokenSecret.value)
  if (result) return failure(result)
  tokenId.value = ''
  tokenSecret.value = ''
  showSecret.value = false
  feedback.value = { tone: 'ok', text: t('connection.connected', { environment: status.value?.environmentName ?? '' }) }
}

async function togglePause(paused: boolean) {
  feedback.value = null
  const result = await setPaused(paused)
  if (result) failure(result)
}

async function runDisconnect() {
  confirmDisconnect.value = false
  feedback.value = null
  const result = await disconnect()
  if (result) failure(result)
  else feedback.value = { tone: 'ok', text: t('connection.disconnected') }
}

const sent = ['metrics', 'host', 'packages', 'states'] as const
const never = ['arguments', 'environment', 'files', 'commands'] as const
</script>

<template>
  <div v-if="status">
    <PageHeader :title="t('connection.title')" :description="t('connection.description')">
      <RefreshControl />
    </PageHeader>

    <div class="grid gap-4 lg:grid-cols-[1fr_380px]">
      <div class="space-y-4">
        <!-- Current mode -->
        <section class="rounded-panel border border-line bg-surface p-5 shadow-panel">
          <div class="flex items-start gap-4">
            <span
              class="flex size-11 shrink-0 items-center justify-center rounded-panel"
              :class="mode === 'standalone' ? 'bg-ink-faint/14 text-ink-soft' : mode === 'connected' ? 'bg-accent-wash text-accent' : 'bg-warn/12 text-warn'"
            >
              <IconLoader v-if="mode === 'disconnecting'" class="size-5 animate-spin" />
              <IconHardDrive v-else-if="mode === 'standalone'" class="size-5" />
              <IconPause v-else-if="mode === 'paused'" class="size-5" />
              <IconCloud v-else class="size-5" />
            </span>
            <div class="min-w-0 flex-1">
              <p class="flex flex-wrap items-center gap-2">
                <span class="text-base font-semibold text-ink">{{ t(`connection.mode.${mode}`) }}</span>
                <UiBadge :tone="tones[mode]" dot>{{ t(`connection.badge.${mode}`) }}</UiBadge>
              </p>
              <p class="mt-1 text-sm text-ink-soft">{{ t(`connection.explain.${mode}`) }}</p>
            </div>
          </div>

          <dl v-if="status.enrolled" class="mt-5 grid gap-x-6 gap-y-2 border-t border-line pt-4 text-sm sm:grid-cols-2">
            <div><dt class="text-xs text-ink-faint">{{ t('overview.environment') }}</dt><dd class="text-ink">{{ status.environmentName || '—' }}</dd></div>
            <div><dt class="text-xs text-ink-faint">{{ t('overview.server') }}</dt><dd class="truncate font-mono text-xs leading-5 text-ink">{{ status.server }}</dd></div>
            <div><dt class="text-xs text-ink-faint">{{ t('overview.agentId') }}</dt><dd class="truncate font-mono text-xs leading-5 text-ink">{{ status.agentId }}</dd></div>
            <div><dt class="text-xs text-ink-faint">{{ t('connection.enrolledAt') }}</dt><dd class="text-ink">{{ dateTime(status.enrolledAt, locale) }}</dd></div>
            <div><dt class="text-xs text-ink-faint">{{ t('overview.lastDelivery') }}</dt><dd class="text-ink" :title="dateTime(status.lastSuccessAt, locale)">{{ relative(status.lastSuccessAt, locale) }}</dd></div>
            <div><dt class="text-xs text-ink-faint">{{ t('overview.queue') }}</dt><dd class="text-ink">{{ t('overview.queueValue', { count: status.queueCount, size: bytes(status.queueBytes, locale) }) }}</dd></div>
          </dl>
          <IpDeniedNotice v-if="status.ipDenied && mode !== 'standalone'" class="mt-4" :ip="status.deniedIp" :at="status.lastErrorAt" />
          <p v-else-if="status.lastError && mode !== 'standalone'" class="mt-4 rounded-control border border-bad/30 bg-bad/8 px-3 py-2 text-[13px] text-bad">
            {{ status.lastError }} · {{ relative(status.lastErrorAt, locale) }}
          </p>

          <div v-if="status.enrolled && mode !== 'disconnecting'" class="mt-5 flex flex-wrap gap-2">
            <UiButton v-if="mode === 'paused'" variant="primary" :icon="IconPlay" :loading="busy" @click="togglePause(false)">{{ t('connection.resume') }}</UiButton>
            <UiButton v-else-if="mode !== 'revoked'" :icon="IconPause" :loading="busy" @click="togglePause(true)">{{ t('connection.pause') }}</UiButton>
            <UiButton id="disconnect" variant="danger" :icon="IconUnplug" @click="confirmDisconnect = true">{{ t('connection.disconnect') }}</UiButton>
          </div>
          <p v-if="feedback" class="mt-3 text-[13px]" :class="feedback.tone === 'ok' ? 'text-ok' : 'text-bad'">{{ feedback.text }}</p>
        </section>

        <!-- Connect -->
        <UiPanel v-if="!status.enrolled || status.revoked" :title="mode === 'revoked' ? t('connection.connectAgain') : t('connection.connectTitle')" :description="t('connection.connectHelp')">
          <form class="space-y-3" @submit.prevent="connect">
            <UiInput v-model="tokenId" :label="t('connection.tokenId')" placeholder="vt_id_…" autocomplete="off" autocapitalize="off" spellcheck="false" maxlength="40" required />
            <div class="flex items-end gap-2">
              <UiInput
                v-model="tokenSecret"
                class="flex-1"
                :type="showSecret ? 'text' : 'password'"
                :label="t('connection.tokenSecret')"
                placeholder="vt_sec_…"
                autocomplete="off"
                autocapitalize="off"
                spellcheck="false"
                maxlength="64"
                data-1p-ignore
                data-lpignore="true"
                required
              />
              <UiButton
                icon-only
                :icon="showSecret ? IconEyeOff : IconEye"
                :label="showSecret ? t('connection.hideSecret') : t('connection.showSecret')"
                :aria-pressed="showSecret"
                @click="showSecret = !showSecret"
              />
            </div>
            <UiButton type="submit" variant="primary" :icon="IconPlugZap" :loading="busy">{{ t('connection.connect') }}</UiButton>
          </form>
          <ol class="mt-5 space-y-2 text-[13px] text-ink-soft">
            <li v-for="step in 3" :key="step" class="flex gap-2.5">
              <span class="flex size-5 shrink-0 items-center justify-center rounded-full bg-accent-wash font-mono text-[11px] text-accent">{{ step }}</span>
              {{ t(`connection.steps.${step}`) }}
            </li>
          </ol>
        </UiPanel>

        <OutgoingData :snapshot="snapshot!" />
        <DeliveryStats v-if="status.enrolled" :delivery="status.delivery" />
      </div>

      <!-- What a connection means -->
      <aside class="space-y-4">
        <DisplayNameForm :current="status.displayName" :hostname="snapshot!.host?.hostname ?? status.hostname" />
        <UiPanel :title="t('connection.sentTitle')">
          <ul class="space-y-2 text-[13px] text-ink-soft">
            <li v-for="item in sent" :key="item" class="flex gap-2"><IconCheck class="mt-0.5 size-4 shrink-0 text-ok" />{{ t(`connection.sent.${item}`) }}</li>
          </ul>
          <RouterLink to="/preview" class="mt-3 inline-block text-[13px] font-medium text-accent hover:underline">{{ t('connection.seePreview') }}</RouterLink>
        </UiPanel>
        <UiPanel :title="t('connection.neverTitle')">
          <ul class="space-y-2 text-[13px] text-ink-soft">
            <li v-for="item in never" :key="item" class="flex gap-2"><IconX class="mt-0.5 size-4 shrink-0 text-bad" />{{ t(`connection.never.${item}`) }}</li>
          </ul>
        </UiPanel>
        <UiPanel :title="t('connection.controlTitle')">
          <p class="flex gap-2 text-[13px] text-ink-soft"><IconShieldOff class="mt-0.5 size-4 shrink-0 text-accent" />{{ t('connection.controlText') }}</p>
        </UiPanel>
      </aside>
    </div>

    <UiDialog :open="confirmDisconnect" :title="t('connection.disconnectTitle')" :description="t('connection.disconnectConfirm')" @close="confirmDisconnect = false">
      <template #footer>
        <UiButton @click="confirmDisconnect = false">{{ t('common.cancel') }}</UiButton>
        <UiButton variant="danger" :icon="IconUnplug" @click="runDisconnect">{{ t('connection.disconnect') }}</UiButton>
      </template>
    </UiDialog>
  </div>
</template>
