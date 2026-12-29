<template>
  <section class="impact">
    <p>按保存稿引用的政策版本和事件日判断影响。未记录引用的文章不会列出，仍可能需要更新。</p>
    <div class="actions">
      <el-input v-model="version" maxlength="16" inputmode="numeric" placeholder="全部引用版本" aria-label="引用版本号"
        clearable style="max-width:170px" :disabled="busy" @keyup.enter="load(1)" />
      <el-button :disabled="busy" @click="load(1)">查询影响</el-button>
      <span v-if="!failed" role="status">{{ total }} 篇关联</span>
      <NuxtLink v-if="canOpen" to="/admin/seo-workbench">前往 SEO 工作台</NuxtLink>
    </div>
    <div v-loading="busy" class="results">
      <p v-if="failed" role="alert">未完成核对，请重试。</p>
      <p v-else-if="!busy && !rows.length">未发现对应的已保存引用。</p>
      <article v-for="row of rows" :key="row.page_id">
        <div class="actions">
          <el-tag :type="row.status==='revise'?'danger':row.status==='review'?'warning':'info'">{{ labels[row.status] }}</el-tag>
          <strong>{{ row.title }}</strong>
        </div>
        <small>#{{ row.page_id }} · {{ row.page_type==='news'?'新闻':'页面' }} · 引用 v{{ row.version }} · {{ row.event_date || '按当前日期' }}</small>
        <p>{{ row.reason }}</p>
        <p v-if="row.suggestion" class="suggestion">{{ row.suggestion }}</p>
        <NuxtLink v-if="canOpen && (row.status==='revise'||row.status==='review')"
          :to="{path:'/admin/seo-workbench',query:{review_page_id:row.page_id}}">在工作台查找已发布文章</NuxtLink>
      </article>
    </div>
    <el-pagination v-if="total>20" :disabled="busy" :current-page="page" :page-size="20" :total="total"
      layout="prev, pager, next" :pager-count="5" @update:current-page="load" />
  </section>
</template>

<script setup lang="ts">
import type { PolicyPageReview } from '~/utils/ai-policies';
const props=defineProps<{policyId:number}>();
const {hasPermission,loadPermissions}=usePermissions();
const api=useApi();
const notify=useNotify();
const canOpen=computed(()=>['pages:read','ai:seo','ai:body'].every(hasPermission));
// 政策影响清单只返回有匹配引用的文章。
const labels: Record<PolicyPageReview['status'], string> = {
  review: '待核对',
  revise: '需修订',
  historical: '保留历史表述',
  unchanged: '无需修改',
};
const rows=ref<PolicyPageReview[]>([]);
const total=ref(0);
const page=ref(1);
const version=ref('');
const filter=ref('');
const busy=ref(false);
const failed=ref(false);
async function load(n:number){
  if(busy.value)return;
  if(n===1||!filter.value)filter.value=version.value.trim();
  if(filter.value&&!/^[1-9][0-9]*$/.test(filter.value)){
    notify.error(null,'引用版本号须为正整数');
    return;
  }
  busy.value=true;
  failed.value=false;
  try{
    const data=await api<{items:PolicyPageReview[];total:number}>('/admin/ai-policies/'+props.policyId+'/impact',{
      query:{page:n,per_page:20,...(filter.value?{version:filter.value}:{})},
    });
    rows.value=data.items;
    total.value=data.total;
    page.value=n;
  } catch(error){
    if((error as {response?:{status:number}}).response?.status===403)void loadPermissions();
    rows.value=[];
    total.value=0;
    failed.value=true;
  } finally{busy.value=false;}
}
onMounted(()=>load(1));
</script>

<style scoped>
.impact {font-size:14px;line-height:1.65;overflow-wrap:anywhere;}
.actions {display:flex;align-items:center;flex-wrap:wrap;gap:10px;}
.impact>p,small {color:var(--color-text-secondary);font-size:13px;}
small {display:block;margin:7px 0;}
article {padding:16px 0;border-top:1px solid var(--color-border-light);}
p {margin:0 0 10px;}
.suggestion {border-left:3px solid var(--color-border-light);padding-left:12px;white-space:pre-line;}
a {color:var(--color-primary);}
.results {margin:16px 0;min-height:60px;}
</style>
