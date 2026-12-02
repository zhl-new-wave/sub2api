<template>
  <BaseDialog
    :show="true"
    :title="t('admin.users.notificationEmail.action')"
    :show-close-button="!sending"
    :close-on-escape="!sending"
    @close="emit('close')"
  >
    <form id="user-email-form" class="space-y-4" @submit.prevent="send">
      <p class="text-sm">
        <span class="input-label">{{ t('admin.users.notificationEmail.recipient') }}</span>
        {{ user.email }}
      </p>
      <div>
        <label for="user-email-subject" class="input-label">{{ t('admin.users.notificationEmail.subject') }}</label>
        <input id="user-email-subject" v-model="subject" class="input" :disabled="sending" required />
      </div>
      <div>
        <label for="user-email-body" class="input-label">{{ t('admin.users.notificationEmail.body') }}</label>
        <textarea id="user-email-body" v-model="body" rows="8" class="input" :disabled="sending" required></textarea>
      </div>
    </form>
    <template #footer>
      <div class="flex justify-end gap-3">
        <button class="btn btn-secondary" :disabled="sending" @click="emit('close')">
          {{ t('common.cancel') }}
        </button>
        <button type="submit" form="user-email-form" class="btn btn-primary" :disabled="!canSend">
          {{ sending ? t('common.sending') : t('admin.users.notificationEmail.action') }}
        </button>
      </div>
    </template>
  </BaseDialog>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { adminAPI } from '@/api/admin'
import BaseDialog from '@/components/common/BaseDialog.vue'
import { useAppStore } from '@/stores/app'
import type { AdminUser } from '@/types'
import { extractApiErrorMessage } from '@/utils/apiError'

const props = defineProps<{ user: AdminUser }>()
const emit = defineEmits<{ close: [] }>()
const { t } = useI18n()
const appStore = useAppStore()
const subject = ref('')
const body = ref('')
const sending = ref(false)
const canSend = computed(() => !sending.value && !!subject.value.trim() && !!body.value.trim())
let requestKey: string | undefined
watch([subject, body], () => { requestKey = undefined })

async function send() {
  if (!canSend.value) return
  sending.value = true
  try {
    requestKey ??= globalThis.crypto?.randomUUID?.() ?? `${Date.now()}-${Math.random().toString(36).slice(2)}`
    await adminAPI.users.sendEmail(props.user.id, subject.value.trim(), body.value, requestKey)
    appStore.showSuccess(t('admin.users.notificationEmail.accepted'))
    emit('close')
  } catch (error) {
    const status = (error as { status?: number } | null)?.status
    const unconfirmed = t('admin.users.notificationEmail.unconfirmed')
    const message = status === 0 || status === 504 || status === 502
      ? unconfirmed
      : extractApiErrorMessage(error, t('common.error'), {
          EMAIL_NOT_CONFIGURED: t('admin.users.notificationEmail.smtpMissing'),
          USER_EMAIL_UNAVAILABLE: t('admin.users.notificationEmail.noAddress'),
          INVALID_EMAIL_SUBJECT: t('admin.users.notificationEmail.invalidSubject'),
          INVALID_EMAIL_BODY: t('admin.users.notificationEmail.invalidBody'),
          EMAIL_SEND_FAILED: unconfirmed,
          IDEMPOTENCY_STORE_UNAVAILABLE: unconfirmed
        })
    appStore.showError(message)
  } finally {
    sending.value = false
  }
}
</script>
