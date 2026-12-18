const variantNames = ['thumb', 'sm', 'md', 'lg'] as const
export type ImageVariant = typeof variantNames[number]

export interface ImageVariantInfo {
  url: string
  width: number
  // 兼容旧接口未提供高度的 JPEG 变体。
  height?: number
}

// 媒体库返回 URL 字符串，业务接口返回带实测尺寸的对象。
export type ImageVariants = Record<string, ImageVariantInfo | string>

export interface ResponsiveImageSource {
  src: string | null | undefined
  variant: ImageVariant
  variants?: ImageVariants | null
  // 仅用于已固定尺寸且使用 object-fit: cover 的画框。
  allowMixedCrops?: boolean
}

export interface MediaItem {
  id: number
  filename: string
  original_name: string
  url: string
  mime_type: string
  size_bytes: number
  created_at: string
  variants?: Record<string, string> | null
}

function getSrcset(variants: ImageVariants, selected: ImageVariantInfo, allowMixedCrops = false) {
  // HTML srcset 使用逗号和空白分隔候选地址，不把 URL 数据解释为新的候选项。
  if (!selected.url || /[,\s]/.test(selected.url)) return undefined
  const urls = new Map<number, string>()
  for (const name of variantNames) {
    const item = variants[name]
    if (!item || typeof item === 'string' || !item.url || /[,\s]/.test(item.url) || !(item.width > 0)) continue
    // 通用缩略图可能为方形裁剪，不能拿来代替等比缩放的内容图。容忍取整的 1px 误差。
    if (!allowMixedCrops && item.height && selected.height &&
      Math.abs(item.width * selected.height - selected.width * item.height) > Math.max(item.width, selected.width)) continue
    urls.set(item.width, item.url)
  }
  // 小原图的多个规格可能具有相同的宽度，只保留一项。
  if (urls.size < 2) return undefined
  urls.set(selected.width, selected.url)
  return [...urls].sort(([a], [b]) => a - b).map(([w, url]) => `${url} ${w}w`).join(', ')
}

/** 只使用接口确认的变体。原图不加入 srcset，避免大屏误下载上传原件。 */
export function imageAttrs(
  { src, variant, variants, allowMixedCrops }: ResponsiveImageSource,
  useOriginal = false,
) {
  const selected = useOriginal ? undefined : variants?.[variant]
  const item = selected || variants?.original
  const size = typeof item === 'object' && item?.width && item.height ? item : undefined
  return {
    src: (typeof selected === 'string' ? selected : selected?.url) || src || '',
    width: size?.width,
    height: size?.height,
    srcset: variants && typeof selected === 'object' && selected?.width ? getSrcset(variants, selected, allowMixedCrops) : undefined,
  }
}
