<template>
  <div>
    <div class="gva-search-box">
      <el-form :inline="true" class="form-inline">
        <el-form-item label="日期区间">
          <el-date-picker
            v-model="value"
            type="daterange"
            unlink-panels
            range-separator="-"
            start-placeholder="开始日期"
            end-placeholder="结束日期"
            @change="getStatisData"
            size="default"
          />
        </el-form-item>
        <el-form-item label="手机号统计">
          <el-input v-model="phone" placeholder="搜索房源手机号" clearable />
        </el-form-item>
        <el-form-item>
          <el-button type="primary" @click="getStatisData">查询</el-button>
          <el-button @click="handleResetPhone">清空手机号</el-button>
        </el-form-item>
      </el-form>

      <template v-if="!isPhone">
        <div class="section-title">全部汇总</div>
        <div v-loading="dashboardLoading" class="metric-grid">
          <div v-for="item in summaryCards" :key="item.label" class="metric-card">
            <div class="metric-label">{{ item.label }}</div>
            <div class="metric-value">{{ item.value }}</div>
          </div>
        </div>

        <div class="section-title">新增功能统计</div>
        <div class="metric-grid">
          <div
            v-for="item in featureCards"
            :key="item.label"
            class="metric-card"
            :class="{ 'is-highlight': item.highlight, 'is-pending': item.pending }"
            :title="item.pending ? '统计接口暂未提供该指标' : ''"
          >
            <div class="metric-label">{{ item.label }}</div>
            <div class="metric-value">{{ item.value }}</div>
          </div>
        </div>
      </template>

      <template v-if="isPhone">
        <div class="section-title">手机号维度统计</div>
        <el-space wrap :size="32">
          <div
            class="boxShadow w-[220px] px-7 py-3"
            v-for="item in phoneCards"
            :key="item.label"
          >
            <div class="flex justify-between items-center">
              <div class="fz font-bold">{{ item.label }}</div>
            </div>
            <div class="mt-2 fz">{{ item.value }}</div>
          </div>
        </el-space>
      </template>
    </div>
  </div>
</template>

<script setup>
import { computed, ref } from "vue";
import dayjs from "dayjs";
import { getStatis, getDashboard } from "@/api/statis";

defineOptions({
  name: "Index",
});

const value = ref(["2025-09-01T00:00:00.000Z", new Date()]);
const phone = ref("");
const isPhone = ref(false);
const statisData = ref({
  add_saler: 0,
  use_saler: 0,
  add: 0,
  view: 0,
  follow: 0,
  shared: 0,
  click: 0,
  reward_apply: 0,
});
const phoneSummary = ref({
  add: 0,
  view: 0,
  shared: 0,
  click: 0,
  reward_apply: 0,
});

// 新增接口 /house/statistics/dashboard 的返回，字段见后端 service/statistics/dashboard.go
const dashboard = ref({});
const dashboardLoading = ref(false);

const NA = "—";
const formatNumber = (val) => {
  if (val === null || val === undefined || val === "") return NA;
  const num = Number(val);
  return Number.isFinite(num) ? num.toLocaleString("zh-CN") : NA;
};
// 后端金额单位是分，展示折成元
const formatMoney = (fen) => {
  const num = Number(fen);
  if (!Number.isFinite(num)) return NA;
  return `¥${(num / 100).toLocaleString("zh-CN", { maximumFractionDigits: 2 })}`;
};

const summaryCards = computed(() => {
  const d = dashboard.value;
  return [
    { label: "新增经纪人", value: formatNumber(d.newAgents) },
    { label: "使用的经纪人", value: formatNumber(d.activeAgents) },
    { label: "新增帖子", value: formatNumber(d.newResources) },
    { label: "浏览帖子数", value: formatNumber(d.views) },
    // dashboard 没有分享次数，这一项沿用原统计接口的 summary.shared
    { label: "帖子分享次数", value: formatNumber(statisData.value.shared) },
    { label: "联系方式点击次数", value: formatNumber(d.contactClicks) },
    { label: "申请出房委托次数", value: formatNumber(d.invitesSent) },
  ];
});

// 新增功能统计：pending=true 的是接口暂未提供的指标，先按原型占位
const featureCards = computed(() => {
  const d = dashboard.value;
  return [
    { label: "房东直租房源", value: NA, highlight: true, pending: true },
    { label: "直租加微信", value: NA, pending: true },
    { label: "邀约房东", value: formatNumber(d.invitesSent), highlight: true },
    { label: "业主已授权", value: formatNumber(d.invitesAuthorized) },
    { label: "邀约已过期", value: formatNumber(d.invitesExpired) },
    { label: "有效会员", value: formatNumber(d.activeMemberships) },
    { label: "收款", value: formatMoney(d.paymentAmount), highlight: true },
    { label: "直租成交数", value: NA, pending: true },
    { label: "直租联系方式点击", value: NA, pending: true },
    { label: "已实名经纪人", value: NA, pending: true },
    { label: "已实名房东", value: NA, pending: true },
    { label: "入驻公司", value: NA, pending: true },
  ];
});

const phoneCards = computed(() => [
  { label: "新增帖子数", value: phoneSummary.value.add },
  { label: "浏览帖子数", value: phoneSummary.value.view },
  { label: "帖子分享数", value: phoneSummary.value.shared },
  { label: "联系方式点击数", value: phoneSummary.value.click },
  { label: "申请出房有礼数", value: phoneSummary.value.reward_apply },
]);

// 日期区间转 YYYY-MM-DD（后端只收日期，不收时间戳）
const loadDashboard = async (start, end) => {
  dashboardLoading.value = true;
  try {
    const res = await getDashboard({
      start: dayjs(start).format("YYYY-MM-DD"),
      end: dayjs(end).format("YYYY-MM-DD"),
    });
    if (res.code === 0) dashboard.value = res.data || {};
  } catch {
    // 统计失败时保留上一次结果，不影响页面其它内容
  } finally {
    dashboardLoading.value = false;
  }
};

const getStatisData = async () => {
  const [start, end] = value.value || [];
  if (!start || !end) return;
  const tasks = [getStatis({ start, end, phone: phone.value })];
  // 手机号维度查询时 dashboard 不参与，省一次请求
  if (!phone.value) tasks.push(loadDashboard(start, end));
  const [res] = await Promise.all(tasks);
  if (res.code === 0) {
    isPhone.value = phone.value !== "";
    statisData.value = res.data.summary || {};
    phoneSummary.value = res.data.phoneSummary || {
      add: 0,
      view: 0,
      shared: 0,
      click: 0,
      reward_apply: 0,
    };
  }
};

const handleResetPhone = () => {
  isPhone.value = false;
  phone.value = "";
  getStatisData();
};

getStatisData();
</script>

<style lang="scss" scoped>
.boxShadow {
  box-shadow: rgba(0, 0, 0, 0.02) 0px 1px 3px 0px, rgba(27, 31, 35, 0.15) 0px 0px 0px 1px;

  .fz {
    font-size: 20px;
  }
}

.section-title {
  margin: 26px 0 14px;
  font-size: 14px;
  font-weight: 600;
  color: #303133;
}

.metric-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(150px, 1fr));
  gap: 12px;
}

.metric-card {
  background: #fff;
  border: 1px solid #ebeef5;
  border-radius: 4px;
  padding: 10px 14px 12px;

  // 原型里高亮的三张卡（本期重点指标）
  &.is-highlight {
    background: #f2f7ff;
    border-color: #d6e4ff;
  }

  &.is-pending .metric-value {
    color: #c0c4cc;
  }

  .metric-label {
    font-size: 12px;
    color: #909399;
    line-height: 18px;
  }

  .metric-value {
    margin-top: 8px;
    font-size: 20px;
    font-weight: 600;
    color: #303133;
    line-height: 26px;
  }
}
</style>
