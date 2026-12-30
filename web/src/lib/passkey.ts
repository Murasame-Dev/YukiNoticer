import 'webauthn-polyfills'
import { API_ENDPOINTS } from '@/config'
import { apiRequest } from '@/lib/api'
import type { PasskeyCredentialItem, UserProfile } from '@/types'

type PasskeyCapabilities = {
  passkeyPlatformAuthenticator?: boolean
  conditionalGet?: boolean
  signalApi?: boolean
}

type SignalAPIStatic = {
  getClientCapabilities?: () => Promise<PasskeyCapabilities>
  parseRequestOptionsFromJSON?: (options: unknown) => PublicKeyCredentialRequestOptions
  parseCreationOptionsFromJSON?: (options: unknown) => PublicKeyCredentialCreationOptions
  signalUnknownCredential?: (options: { rpId: string; credentialId: string }) => Promise<void>
  signalAllAcceptedCredentials?: (options: {
    rpId: string
    userId: string
    allAcceptedCredentialIds: string[]
  }) => Promise<void>
  signalCurrentUserDetails?: (options: {
    rpId: string
    userId: string
    name: string
    displayName: string
  }) => Promise<void>
}

function getPKC(): SignalAPIStatic | null {
  if (typeof window === 'undefined' || !('PublicKeyCredential' in window)) return null
  return window.PublicKeyCredential as unknown as SignalAPIStatic
}

// Valid unpadded Base64URL: non-empty, [A-Za-z0-9_-] only, no '=' padding, length % 4 !== 1
export function isValidBase64Url(value: unknown): value is string {
  return (
    typeof value === 'string' &&
    value.length > 0 &&
    value.length % 4 !== 1 &&
    /^[A-Za-z0-9_-]+$/.test(value)
  )
}

export async function getPasskeyCapabilities(): Promise<{
  supported: boolean
  platformAuthenticator: boolean
  conditionalGet: boolean
}> {
  const pkc = getPKC()
  if (!pkc || typeof pkc.getClientCapabilities !== 'function') {
    return { supported: false, platformAuthenticator: false, conditionalGet: false }
  }
  try {
    const caps = await pkc.getClientCapabilities()
    return {
      supported: true,
      platformAuthenticator: Boolean(caps?.passkeyPlatformAuthenticator),
      conditionalGet: Boolean(caps?.conditionalGet),
    }
  } catch {
    return { supported: false, platformAuthenticator: false, conditionalGet: false }
  }
}

export async function signalUnknownCredential(rpId: string, credentialId: string): Promise<void> {
  const pkc = getPKC()
  if (!pkc?.signalUnknownCredential) return
  if (!rpId || !isValidBase64Url(credentialId)) {
    console.warn('signalUnknownCredential skipped: valid server rpId and Base64URL credentialId required.')
    return
  }
  try {
    await pkc.signalUnknownCredential({ rpId, credentialId })
  } catch (err) {
    console.warn('signalUnknownCredential warning:', err)
  }
}

export async function signalAllAcceptedCredentials(
  rpId: string,
  userId: string,
  credentialIds: string[],
): Promise<void> {
  const pkc = getPKC()
  if (!pkc?.signalAllAcceptedCredentials) return
  if (!rpId || !isValidBase64Url(userId) || !credentialIds.every(isValidBase64Url)) {
    console.warn('signalAllAcceptedCredentials skipped: valid server rpId and Base64URL IDs required.')
    return
  }
  try {
    await pkc.signalAllAcceptedCredentials({
      rpId,
      userId,
      allAcceptedCredentialIds: credentialIds,
    })
  } catch (err) {
    console.warn('signalAllAcceptedCredentials warning:', err)
  }
}

export type PasskeyAuthResult =
  | { status: 'ok'; user: UserProfile }
  | { status: 'cancelled' }
  | { status: 'unsupported' }
  | { status: 'error'; message: string; httpStatus?: number }

export async function authenticateWithPasskey(opts: {
  conditional: boolean
  signal?: AbortSignal
}): Promise<PasskeyAuthResult> {
  const pkc = getPKC()
  if (!pkc?.parseRequestOptionsFromJSON || typeof navigator === 'undefined' || !navigator.credentials) {
    return { status: 'unsupported' }
  }

  let ceremonyId = ''
  let serverRpId = ''
  let publicKey: PublicKeyCredentialRequestOptions
  try {
    const optRes = await apiRequest(API_ENDPOINTS.passkeyLoginOptions, {
      method: 'POST',
      credentials: 'include',
      headers: { 'Content-Type': 'application/json' },
    })
    if (!optRes.ok) {
      const errData = (await optRes.json().catch(() => ({}))) as { detail?: string }
      return { status: 'error', message: errData.detail || 'Failed to start passkey sign-in', httpStatus: optRes.status }
    }
    const data = (await optRes.json()) as {
      ceremony_id: string
      publicKey: { rpId?: string } & Record<string, unknown>
    }
    ceremonyId = data.ceremony_id
    serverRpId = String(data.publicKey?.rpId || '')
    publicKey = pkc.parseRequestOptionsFromJSON(data.publicKey)
  } catch (err) {
    return { status: 'error', message: err instanceof Error ? err.message : 'Network error' }
  }

  let credential: Credential | null
  try {
    credential = await navigator.credentials.get({
      publicKey,
      signal: opts.signal,
      ...(opts.conditional ? { mediation: 'conditional' as CredentialMediationRequirement } : {}),
    })
  } catch (err) {
    const name = err instanceof Error ? err.name : ''
    if (name === 'NotAllowedError' || name === 'AbortError') {
      return { status: 'cancelled' }
    }
    return { status: 'error', message: err instanceof Error ? err.message : 'Passkey authentication failed' }
  }

  if (!credential) return { status: 'cancelled' }
  const encoded = (credential as unknown as { toJSON: () => { id: string } & Record<string, unknown> }).toJSON()

  try {
    const verRes = await apiRequest(API_ENDPOINTS.passkeyLoginVerify, {
      method: 'POST',
      credentials: 'include',
      headers: {
        'Content-Type': 'application/json',
        'X-WebAuthn-Ceremony': ceremonyId,
      },
      body: JSON.stringify(encoded),
    })
    if (!verRes.ok) {
      if (verRes.status === 404 && serverRpId && encoded?.id) {
        await signalUnknownCredential(serverRpId, encoded.id)
      }
      const errData = (await verRes.json().catch(() => ({}))) as { detail?: string }
      return {
        status: 'error',
        message: errData.detail || 'Passkey verification failed',
        httpStatus: verRes.status,
      }
    }
    const payload = (await verRes.json()) as { user: UserProfile }
    return { status: 'ok', user: payload.user }
  } catch (err) {
    return { status: 'error', message: err instanceof Error ? err.message : 'Verification request failed' }
  }
}

export async function registerPasskey(customName?: string): Promise<PasskeyCredentialItem> {
  const pkc = getPKC()
  if (!pkc?.parseCreationOptionsFromJSON || typeof navigator === 'undefined' || !navigator.credentials) {
    throw new Error('Passkeys are not supported in this browser')
  }

  const optRes = await apiRequest(API_ENDPOINTS.passkeyRegisterOptions, {
    method: 'POST',
    credentials: 'include',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ promotion: false }),
  })
  if (!optRes.ok) {
    const errData = (await optRes.json().catch(() => ({}))) as { detail?: string }
    throw new Error(errData.detail || 'Failed to start passkey registration')
  }
  const data = (await optRes.json()) as {
    ceremony_id: string
    publicKey: { rp?: { id?: string } } & Record<string, unknown>
  }
  const serverRpId = String(data.publicKey?.rp?.id || '')
  const publicKey = pkc.parseCreationOptionsFromJSON(data.publicKey)

  const credential = await navigator.credentials.create({ publicKey })
  if (!credential) {
    throw new Error('Passkey creation cancelled')
  }
  const encoded = (credential as unknown as { toJSON: () => { id: string } & Record<string, unknown> }).toJSON()

  const query = customName?.trim() ? `?name=${encodeURIComponent(customName.trim())}` : ''
  try {
    const verRes = await apiRequest(`${API_ENDPOINTS.passkeyRegisterVerify}${query}`, {
      method: 'POST',
      credentials: 'include',
      headers: {
        'Content-Type': 'application/json',
        'X-WebAuthn-Ceremony': data.ceremony_id,
      },
      body: JSON.stringify(encoded),
    })
    if (!verRes.ok) {
      if (serverRpId && encoded?.id) {
        await signalUnknownCredential(serverRpId, encoded.id)
      }
      const errData = (await verRes.json().catch(() => ({}))) as { detail?: string }
      throw new Error(errData.detail || 'Passkey registration verification failed')
    }
    return (await verRes.json()) as PasskeyCredentialItem
  } catch (err) {
    if (err instanceof TypeError && serverRpId && encoded?.id) {
      await signalUnknownCredential(serverRpId, encoded.id)
    }
    throw err
  }
}

const AAGUID_MAP: Record<string, string> = {
  'ea9b8d66-4d01-1d21-3ce4-b6b48cb575d4': 'Google Password Manager',
  'adce0002-35bc-c60a-648b-0b25f1f05503': 'Chrome on Mac',
  'fbfc3007-154e-4ecc-8c0b-6e020557d7bd': 'iCloud Keychain',
  'dd4ec289-e01d-41c9-bb89-70fa845d4bf2': 'iCloud Keychain',
  '08987058-cadc-4b81-b6e1-30de50dcbe96': 'Windows Hello',
  '9ddd1817-af5a-4672-a2b9-3e3dd95000a9': 'Windows Hello',
  'bada5566-a7aa-401f-bd96-45619a55120d': '1Password',
  'd548826e-79b4-db40-a3d8-11116f7e8349': 'Bitwarden',
  '531126d6-e717-415c-9320-3d9aa6981239': 'Dashlane',
  '0ea242b4-43c4-4a1b-8b17-dd6d0b6baec6': 'KeePassXC',
  'ee882879-721c-4913-9775-3dfcce97072a': 'YubiKey',
  'cb69481e-8ff7-4039-93ec-0a2729a154a8': 'YubiKey 5',
}

export function lookupPasskeyProviderName(aaguid?: string): string {
  const norm = (aaguid || '').toLowerCase()
  if (!norm || norm === '00000000-0000-0000-0000-000000000000') {
    return 'Passkey'
  }
  return AAGUID_MAP[norm] || 'Passkey'
}
