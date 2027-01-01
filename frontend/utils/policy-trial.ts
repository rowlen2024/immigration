import type { CorrectionFinding, CorrectionStatus } from '~/utils/ai-corrections';
import { writingSkillsPath } from '~/utils/ai-skills';

/** 政策纠错专属的授权选稿与即时技能测试入口。 */
export const policyTrialPath = writingSkillsPath + '/policy-correction';

/** 选稿时只能引用当前已保存版本或本人历史任务中的一种。 */
export type TrialSource = {
  /** 当前文章编号。 */
  page_id: number;
  /** 选稿时取得的完整页面版本。 */
  base_revision: string;
} | {
  /** 提供原始提取文本的本人正式任务编号。 */
  task_id: number;
};

/** 本次测试使用的规则和两侧运行方式。 */
interface TrialVersion {
  /** 每次主动运行独有的请求号。 */
  client_request_id: string;
  /** 当时页面确认的规则版本。 */
  active_version: number;
  /** 本轮绑定的团队草稿修订。 */
  draft_revision: number;
  /** 仅运行草稿或分别运行两侧。 */
  mode: 'draft' | 'both';
}

/** 只提交底稿引用与版本，不在浏览器存储请求或结果。 */
export type PolicyTrialRequest = TrialVersion & TrialSource;

/** 当前测试使用的底稿与模型标识。 */
export interface PolicyTrialSummary extends Omit<TrialVersion, 'client_request_id'> {
  /** 文章编号。 */
  page_id: number;
  /** 历史报告编号。 */
  task_id?: number;
  /** 底稿版本。 */
  base_revision: string;
  /** 本次测试状态。 */
  status: CorrectionStatus;
  /** 绑定的模型名称。 */
  model: string;
  /** 核查使用的日期。 */
  check_date: string;
}

/** 测试建议没有正式报告的选用状态和编号。 */
export type TrialFinding = Omit<CorrectionFinding, 'decision' | 'id'>;

/** 实际进入终审的安全候选。 */
export interface TrialReview extends TrialFinding {
  /** 终审给出的结构化决定。 */
  action: 'keep' | 'discard' | 'uncertain';
  /** 经服务端核对后可显示的原因。 */
  reason?: string;
}

/** 单次审核的状态、计量和可对照结果。 */
export interface TrialSide {
  /** 本侧独立的核查状态。 */
  status: CorrectionStatus;
  /** 执行进度或终止原因。 */
  message: string;
  /** 已预占的请求预算。 */
  calls: number;
  /** 已登记的日额度次数。 */
  charged: number;
  /** 上游已返回的用量。 */
  tokens: number;
  /** 仅完成或受限的审核有结果。 */
  result?: {
    /** 原始提案数。旧试跑不提供。 */
    proposed?: number;
    /** 最终建议。 */
    findings: TrialFinding[];
    /** 本轮核查的范围和限制。 */
    limits: string[];
    /** 送入终审且取得决定的候选。 */
    reviews?: TrialReview[];
  };
}

/** 首帧包含脱敏原文与两侧进度。 */
export interface PolicyTrial extends PolicyTrialSummary {
  /** 第零行是标题。 */
  lines?: string[];
  /** 仅双版模式包含生效版。 */
  active?: TrialSide;
  /** 每轮都会执行草稿。 */
  draft: TrialSide;
}

/** 响应已开始时，服务端通过事件传递安全错误。 */
interface TestError {
  /** 与后台错误响应一致的状态码。 */
  code: number;
  /** 不含模型原文的错误提示。 */
  message: string;
}

/** 每条数据事件只有一行 JSON，分块可能截断中文字符或同一行。忽略保活注释。 */
export async function readSkillTest(stream: ReadableStream<Uint8Array>, receive: (frame: PolicyTrial) => void) {
  const reader = stream.getReader();
  const decoder = new TextDecoder();
  let pending = '';
  try {
    for (;;) {
      const { done, value } = await reader.read();
      if (done) return;
      const lines = (pending + decoder.decode(value, { stream: true })).split('\n');
      pending = lines.pop()!;
      for (const line of lines) {
        if (!line.startsWith('data:')) continue;
        const frame = JSON.parse(line.slice(5)) as PolicyTrial | TestError;
        if ('code' in frame) throw {
          response: { status: frame.code },
          data: frame,
        };
        receive(frame);
      }
    }
  } finally {
    reader.releaseLock();
  }
}
