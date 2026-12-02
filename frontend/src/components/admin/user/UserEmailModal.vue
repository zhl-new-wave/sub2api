<template>
  <BaseDialog
    :show="true"
    :title="actionLabel"
    :show-close-button="!sending"
    :close-on-escape="!sending"
    @close="emit('close')"
  >
    <form id="user-email-form" class="space-y-4" @submit.prevent="send">
      <div v-if="bulk" class="space-y-2 text-sm">
        <p>{{ t('admin.users.notificationEmail.separate', { count: recipients.length }) }}</p>
        <ul class="max-h-40 space-y-1 overflow-y-auto">
          <li v-for="row in deliveries" :key="row.id" :data-user-id="row.id" :data-status="row.status">
            <span class="break-all">{{ row.email || '#' + row.id }}</span>
            <template v-if="started">
              · {{ t(statusLabels[row.status]) }}<span v-if="row.error"> — {{ row.error }}</span>
            </template>
          </li>
        </ul>
        <p v-if="started" role="status">{{ t('admin.users.notificationEmail.summary', counts) }}</p>
      </div>
      <p v-else class="text-sm">
        <span class="input-label">{{ t('admin.users.notificationEmail.recipient') }}</span>
        {{ recipients[0].email || '#' + recipients[0].id }}
      </p>
      <div>
        <label for="user-email-subject" class="input-label">{{ t('admin.users.notificationEmail.subject') }}</label>
        <input id="user-email-subject" v-model="subject" class="input" :disabled="draftLocked" required />
      </div>
      <div>
        <label for="user-email-body" class="input-label">{{ t('admin.users.notificationEmail.body') }}</label>
        <textarea id="user-email-body" v-model="body" rows="8" class="input" :disabled="draftLocked" required></textarea>
      </div>
    </form>
    <template #footer>
      <div class="flex justify-end gap-3">
        <button class="btn btn-secondary" :disabled="sending" @click="emit('close')">
          {{ started && bulk ? t('common.close') : t('common.cancel') }}
        </button>
        <button v-if="eligible.length || sending" type="submit" form="user-email-form" class="btn btn-primary" :disabled="!canSend">
          {{ sending ? t('common.sending') : submitLabel }}
        </button>
      </div>
    </template>
  </BaseDialog>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { adminAPI } from '@/api/admin'
import BaseDialog from '@/components/common/BaseDialog.vue'
import { useAppStore } from '@/stores/app'
import type { AdminUser } from '@/types'
import { extractApiErrorCode, extractApiErrorMessage } from '@/utils/apiError'

type Recipient = Pick<AdminUser, 'id' | 'email'>
type Status = 'pending' | 'accepted' | 'failed' | 'unknown'
type Delivery = Recipient & { status: Status; key?: string; error?: string }

const props = defineProps<{ recipients: Recipient[]; bulk: boolean }>()
const emit = defineEmits<{ close: []; processed: [id: number] }>()
const { t } = useI18n()
const appStore = useAppStore()
const subject = ref('')
const body = ref('')
const sending = ref(false)
const deliveries = ref<Delivery[]>(props.recipients.map(row => ({ ...row, status: 'pending' })))
const bulk = props.bulk
const started = computed(() => deliveries.value.some(row => row.status !== 'pending'))
const counts = computed(() => {
  const tally = { total: deliveries.value.length, pending: 0, accepted: 0, failed: 0, unknown: 0 }
  for (const row of deliveries.value) tally[row.status]++
  return tally
})
const statusLabels: Record<Status, string> = {
  pending: 'admin.users.notificationEmail.pending',
  accepted: 'admin.users.notificationEmail.success',
  failed: 'admin.users.notificationEmail.failed',
  unknown: 'admin.users.notificationEmail.unknown'
}
const actionLabel = computed(() => bulk
  ? t('admin.users.notificationEmail.bulkAction', { count: deliveries.value.length })
  : t('admin.users.notificationEmail.action'))
const eligible = computed(() => deliveries.value.filter(row => !bulk || row.status === 'pending' || row.status === 'failed'))
const submitLabel = computed(() => bulk && started.value
  ? t('admin.users.notificationEmail.retryRemaining', { count: eligible.value.length })
  : actionLabel.value)
const canSend = computed(() => !sending.value && eligible.value.length > 0 && !!subject.value.trim() && !!body.value.trim())
const draftLocked = computed(() => sending.value || (bulk && counts.value.accepted + counts.value.unknown > 0))
watch([subject, body], () => {
  for (const row of deliveries.value) row.key = undefined
})
let closed = false
onBeforeUnmount(() => { closed = true })

async function send() {
  if (!canSend.value) return
  sending.value = true
  try {
    for (const row of eligible.value) {
      if (closed) break
      row.key ??= globalThis.crypto?.randomUUID?.() ?? `${Date.now()}-${row.id}-${Math.random().toString(36).slice(2)}`
      try {
        await adminAPI.users.sendEmail(row.id, subject.value.trim(), body.value, row.key)
        if (closed) break
        row.status = 'accepted'
        row.error = undefined
        if (bulk) emit('processed', row.id)
        else {
          appStore.showSuccess(t('admin.users.notificationEmail.accepted'))
          emit('close')
        }
      } catch (error) {
        if (closed) break
        const reason = extractApiErrorCode(error)
        const status = (error as { status?: number } | null)?.status
        const uncertain = reason !== 'EMAIL_NOT_CONFIGURED' &&
          (!status || status === 408 || status >= 500 || reason === 'IDEMPOTENCY_IN_PROGRESS' ||
            (reason === 'IDEMPOTENCY_RETRY_BACKOFF' && row.status !== 'failed'))
        row.status = uncertain ? 'unknown' : 'failed'
        row.error = uncertain
          ? t('admin.users.notificationEmail.unconfirmed')
          : extractApiErrorMessage(error, t('common.error'), {
              EMAIL_NOT_CONFIGURED: t('admin.users.notificationEmail.smtpMissing'),
              USER_EMAIL_UNAVAILABLE: t('admin.users.notificationEmail.noAddress'),
              INVALID_EMAIL_SUBJECT: t('admin.users.notificationEmail.invalidSubject'),
              INVALID_EMAIL_BODY: t('admin.users.notificationEmail.invalidBody')
            })
        if (!bulk) appStore.showError(row.error)
        if (bulk && uncertain) emit('processed', row.id)
        // These failures apply only to this recipient. Stop on transport, auth or shared configuration errors.
        if (reason !== 'USER_EMAIL_UNAVAILABLE' && reason !== 'USER_NOT_FOUND') break
      }
    }
  } finally {
    sending.value = false
  }
}
</script>
