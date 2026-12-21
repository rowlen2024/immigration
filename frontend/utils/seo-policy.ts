export interface PolicyCheck {
  id: string;
  title: string;
  version: number;
  jurisdiction: string;
  program: string;
  topic: string;
  subject_type: string;
  event_type: string;
  valid_from: string;
  valid_until: string;
  checked_at: string;
  effective_on?: string;
  conclusion: string;
  conditions: string;
  exceptions: string;
  sources: { authority: string; title: string; section: string; quote: string; url: string }[];
}
export interface PolicyQuery {
  scene: 'seo-page' | 'seo-news' | 'seo-category' | 'body';
  text: string;
  jurisdiction: string;
  program: string;
  topic: string;
  subject_type: string;
  event_type: string;
  event_date: string;
  historical: boolean;
}
export interface PolicyMatch {
  status: 'matched' | 'needs_input' | 'conflict' | 'unavailable';
  reason: string;
  match_revision?: string;
  checks: PolicyCheck[];
  expires_at?: string;
}
