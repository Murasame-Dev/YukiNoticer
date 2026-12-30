import type { TranslationKey } from '@/i18n'
import type { NotificationChannel } from '@/types'

export type ExternalChannelKind = NotificationChannel['kind']
export type ChannelPlatformKey = 'onebot' | ExternalChannelKind

export interface PlatformMeta {
  id: ChannelPlatformKey
  icon: string
  labelKey: TranslationKey
  shortLabelKey: TranslationKey
  descKey: TranslationKey
}

export const CHANNEL_PLATFORMS: readonly PlatformMeta[] = [
  {
    id: 'onebot',
    icon: '/icons/platforms/onebot.svg',
    labelKey: 'channels.platformOneBot',
    shortLabelKey: 'channels.shortOneBot',
    descKey: 'channels.descOneBot',
  },
  {
    id: 'feishu',
    icon: '/icons/platforms/feishu.svg',
    labelKey: 'onebot.kindFeishu',
    shortLabelKey: 'channels.shortFeishu',
    descKey: 'channels.descFeishu',
  },
  {
    id: 'telegram',
    icon: '/icons/platforms/telegram.svg',
    labelKey: 'onebot.kindTelegram',
    shortLabelKey: 'channels.shortTelegram',
    descKey: 'channels.descTelegram',
  },
  {
    id: 'dingtalk',
    icon: '/icons/platforms/dingtalk.svg',
    labelKey: 'onebot.kindDingtalk',
    shortLabelKey: 'channels.shortDingtalk',
    descKey: 'channels.descDingtalk',
  },
  {
    id: 'wecom',
    icon: '/icons/platforms/wecom.svg',
    labelKey: 'onebot.kindWecom',
    shortLabelKey: 'channels.shortWecom',
    descKey: 'channels.descWecom',
  },
  {
    id: 'discord',
    icon: '/icons/platforms/discord.svg',
    labelKey: 'onebot.kindDiscord',
    shortLabelKey: 'channels.shortDiscord',
    descKey: 'channels.descDiscord',
  },
  {
    id: 'bark',
    icon: '/icons/platforms/bark.png',
    labelKey: 'onebot.kindBark',
    shortLabelKey: 'channels.shortBark',
    descKey: 'channels.descBark',
  },
  {
    id: 'generic',
    icon: '/icons/platforms/generic.svg',
    labelKey: 'onebot.kindGeneric',
    shortLabelKey: 'channels.shortGeneric',
    descKey: 'channels.descGeneric',
  },
] as const

export const EXTERNAL_PLATFORM_LIST = CHANNEL_PLATFORMS.filter(
  (p): p is PlatformMeta & { id: ExternalChannelKind } => p.id !== 'onebot',
)

const PLATFORM_MAP = new Map<string, PlatformMeta>(
  CHANNEL_PLATFORMS.map((p) => [p.id, p]),
)

export function getPlatformMeta(kind: string): PlatformMeta {
  return (
    PLATFORM_MAP.get(kind.toLowerCase()) ||
    PLATFORM_MAP.get('generic')!
  )
}
