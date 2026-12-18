import { isInternalLink } from './internal-link'

export type ImageVariant = 'thumb' | 'sm' | 'md' | 'lg'

// 后端返回的变体信息
export interface ImageVariantInfo {
  url: string
  width: number
}

const imageExt = /\.(jpe?g|jpe|jfif|png|webp|gif|bmp|tiff?)$/i

/** 老数据无变体信息时，仅替换本站上传文件的扩展名，保留查询串和片段。 */
export function getVariantUrl(url: string | null | undefined, variant: ImageVariant): string {
  if (!url) return ''
  const path = url.split(/[?#]/, 1)[0]!
  if (!/^(?:(?:https?:)?\/\/[^/@\\]+)?\/uploads\/[^/\\]+$/i.test(path) || !isInternalLink(url)) return url
  return path.replace(imageExt, `_${variant}.jpg`) + url.slice(path.length)
}

/** 从后端返回的 variants 数据生成 width-descriptor srcset */
export function getSrcset(variants: Record<string, ImageVariantInfo> | null | undefined): string {
  if (!variants) return ''
  return Object.values(variants)
    .sort((a, b) => a.width - b.width)
    .map(v => `${v.url} ${v.width}w`)
    .join(', ')
}

/** 有明确的规格表就以它为准，缺少目标规格时直接显示原图。 */
export function getVariantFromData(
  variants: Record<string, ImageVariantInfo> | null | undefined,
  variant: ImageVariant,
  fallbackUrl?: string | null,
): string | undefined {
  if (variants) return variants[variant]?.url || fallbackUrl || undefined
  if (fallbackUrl) return getVariantUrl(fallbackUrl, variant)
  return undefined
}
