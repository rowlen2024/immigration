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
export interface PolicyReceipt {
  query: PolicyQuery;
  context: { match_revision: string; evidence_ids: string[] };
  checks: PolicyCheck[];
}
export function sameEvidence(oldChecks: PolicyCheck[], next: PolicyCheck[]) {
  return oldChecks.length > 0 && oldChecks.length === next.length
    && oldChecks.every(a => next.some(b => a.id === b.id && a.version === b.version));
}

export async function recheckPolicy(api: ReturnType<typeof useApi>, item: PolicyReceipt, signal?: AbortSignal) {
  const next = await api<PolicyMatch>('/admin/ai-policy-matches', {
    method: 'POST', retry: 0, signal, timeout: 10000,
    body: { ...item.query, match_revision: item.context.match_revision },
  });
  return next.status === 'matched' && next.match_revision === item.context.match_revision
    && Array.isArray(next.checks) && sameEvidence(item.checks, next.checks);
}
