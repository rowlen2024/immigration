import { stripHtml } from '~/utils/html'
import type { ImageVariantInfo } from '~/utils/image'

export interface CaseCardSource {
  id: number
  slug: string
  name: string
  country_from: string
  photo_url: string
  photo_variants?: Record<string, ImageVariantInfo>
  project?: { id: number; name: string; slug: string }
  project_name?: string
  summary?: string
  content?: string
}

export function toCaseCard(item: CaseCardSource) {
  return {
    name: item.name,
    slug: item.slug,
    country: item.country_from,
    project: item.project?.name ?? item.project_name,
    image: item.photo_url,
    imageVariants: item.photo_variants,
    // 分批发布时兼容旧版后端，已返回摘要时直接使用。
    summary: item.summary ?? stripHtml(item.content ?? ''),
  }
}
