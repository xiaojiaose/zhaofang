<template>
  <div class="landlord-review">
    <!-- 筛选区 -->
    <div class="gva-search-box">
      <el-form :inline="true" :model="searchInfo">
        <el-form-item label="小区名称">
          <el-select
            v-model="searchInfo.xiaoquId"
            filterable
            remote
            clearable
            reserve-keyword
            placeholder="小区名称"
            :remote-method="remoteSearchXiaoqu"
            :loading="searchXiaoquLoading"
            style="width: 200px"
          >
            <el-option
              v-for="item in xiaoquOptions"
              :key="item.value"
              :label="item.label"
              :value="item.value"
            />
          </el-select>
        </el-form-item>
        <el-form-item label="手机号">
          <el-input
            v-model="searchInfo.phone"
            placeholder="对外电话（完整号码）"
            clearable
            style="width: 200px"
          />
        </el-form-item>
        <el-form-item label="最后编辑时间">
          <el-date-picker
            v-model="searchInfo.updatedRange"
            type="daterange"
            range-separator="至"
            start-placeholder="开始日期"
            end-placeholder="结束日期"
            value-format="YYYY-MM-DD"
            style="width: 260px"
          />
        </el-form-item>
        <el-form-item>
          <el-button type="primary" icon="search" @click="handleSearch"> 查询 </el-button>
          <el-button icon="refresh" @click="handleReset"> 重置 </el-button>
        </el-form-item>
      </el-form>
    </div>

    <!-- 左：待审列表 / 右：房源详情 -->
    <div v-loading="loading" class="review-body">
      <aside class="review-list">
        <div class="review-list__head">
          <span class="review-list__tab">待审上架</span>
          <span class="review-list__count">{{ total }}</span>
        </div>
        <div class="review-list__scroll">
          <button
            v-for="row in rows"
            :key="row.ID"
            type="button"
            class="review-card"
            :class="{ 'is-active': String(row.ID) === String(currentId) }"
            @click="selectRow(row)"
          >
            <div class="review-card__title">
              <span class="review-card__xiaoqu">{{ row.xiaoqu || "—" }}</span>
              <span class="review-card__htype">{{ row.house_type || "" }}</span>
              <span class="soft-tag soft-tag--warning">待审上架</span>
            </div>
            <div class="review-card__price">
              <span>{{ roomText(row) }} · {{ row.price || 0 }} 元/月</span>
            </div>
            <div class="review-card__line">
              <span>房东</span>
              <span
                v-if="landlordOf(row).verified === false"
                class="soft-tag soft-tag--warning"
              >
                未认证
              </span>
              <span
                v-else-if="landlordOf(row).verified === true"
                class="soft-tag soft-tag--success"
              >
                已认证
              </span>
              <span v-if="landlordOf(row).name">{{ landlordOf(row).name }}</span>
              <span v-if="landlordOf(row).wx" class="review-card__dim">
                · 微信 {{ landlordOf(row).wx }}
              </span>
            </div>
            <div class="review-card__line">
              <template v-if="row.phone">
                <span>对外 {{ row.phone }}</span>
                <span class="review-card__dot">·</span>
              </template>
              <span>邀约授权</span>
              <span class="review-card__dot">·</span>
              <span>{{ timeText(row) }}</span>
            </div>
          </button>
          <el-empty v-if="!loading && !rows.length" :description="emptyText" :image-size="90" />
        </div>
        <div v-if="total > 0" class="review-list__foot">
          <el-pagination
            v-model:current-page="page"
            :page-size="pageSize"
            :total="total"
            layout="prev, pager, next"
            size="small"
            background
            @current-change="loadList"
          />
        </div>
      </aside>

      <section v-if="currentRow" class="review-detail">
        <header class="review-detail__head">
          <div class="review-detail__title-wrap">
            <h3 class="review-detail__title">
              {{ currentRow.xiaoqu || "—" }} {{ roomText(currentRow) }} ·
              {{ currentRow.house_type || "—" }}
            </h3>
            <p class="review-detail__sub">{{ detailSub(currentRow) }}</p>
          </div>
          <span class="soft-tag soft-tag--warning">待审上架</span>
        </header>

        <div class="review-detail__scroll">
          <div class="section-title">
            全部图片<span class="section-title__count">（{{ images.length }} 张）</span>
          </div>
          <div v-if="images.length" class="image-grid">
            <div v-for="(url, index) in images" :key="url + index" class="image-cell">
              <span class="image-cell__index">{{ index + 1 }}</span>
              <el-image
                :src="url"
                fit="cover"
                class="image-cell__img"
                :preview-src-list="images"
                :initial-index="index"
                preview-teleported
              />
            </div>
          </div>
          <el-empty v-else description="该房源没有上传图片" :image-size="110" />

          <!-- 房源信息 -->
          <div class="detail-section">
            <div class="section-title">房源信息</div>
            <div class="info-grid">
              <div v-for="item in houseInfo(currentRow)" :key="item.label" class="info-grid__cell">
                <span class="info-grid__label">{{ item.label }}</span>
                <span class="info-grid__value" :class="{ 'is-strong': item.strong }">
                  {{ item.value }}
                </span>
              </div>
            </div>
          </div>

          <!-- 房东与联系方式 -->
          <div class="detail-section">
            <div class="section-title">房东与联系方式</div>
            <div class="kv-box">
              <div v-for="item in contactInfo(currentRow)" :key="item.label" class="kv-box__row">
                <span class="kv-box__label">{{ item.label }}</span>
                <span class="kv-box__value">{{ item.value }}</span>
              </div>
            </div>
          </div>

          <!-- 来源与承诺 -->
          <div class="detail-section">
            <div class="section-title">来源与承诺</div>
            <div class="kv-box">
              <div v-for="item in sourceInfo(currentRow)" :key="item.label" class="kv-box__row">
                <span class="kv-box__label">{{ item.label }}</span>
                <span class="kv-box__value">{{ item.value }}</span>
              </div>
              <div class="promise-row">
                <span
                  v-for="item in promiseFlags(currentRow)"
                  :key="item.label"
                  class="promise-tag"
                  :class="{ 'is-off': !item.checked }"
                >
                  {{ item.checked ? "✓" : "✗" }} {{ item.label }}
                </span>
              </div>
            </div>
          </div>
        </div>

        <footer class="review-detail__foot">
          <el-button type="danger" @click="handleReject">驳回</el-button>
          <el-button type="primary" @click="handlePass">通过上架</el-button>
        </footer>
      </section>
      <section v-else class="review-detail review-detail--empty">
        <el-empty description="左侧选择一套房源查看图片" :image-size="120" />
      </section>
    </div>

    <!-- 驳回：必须选原因才能提交 -->
    <el-dialog
      v-model="rejectDialog"
      title="驳回房源"
      width="520px"
      append-to-body
      :close-on-click-modal="false"
      @closed="resetReject"
    >
      <div class="reject-dialog">
        <p class="reject-dialog__label">
          驳回原因<span class="reject-dialog__required">*</span>
        </p>
        <div class="reject-reasons">
          <button
            v-for="item in REJECT_REASONS"
            :key="item.code"
            type="button"
            class="reject-reason"
            :class="{ 'is-active': rejectForm.rejectReasonCode === item.code }"
            @click="rejectForm.rejectReasonCode = item.code"
          >
            {{ item.label }}
          </button>
        </div>
        <p class="reject-dialog__label">
          补充说明
          <span v-if="rejectForm.rejectReasonCode === 'other'" class="reject-dialog__required">*</span>
          <span v-else class="reject-dialog__optional">（选填）</span>
        </p>
        <el-input
          v-model="rejectForm.rejectReasonText"
          type="textarea"
          :rows="4"
          maxlength="200"
          show-word-limit
          resize="none"
          :placeholder="
            rejectForm.rejectReasonCode === 'other'
              ? '请填写驳回说明，选择「其他」时必填'
              : '可补充说明，便于提交人修改'
          "
        />
        <p class="reject-dialog__tip">
          驳回后房源下架，审核状态变为「未通过」，驳回原因展示在经纪人邀约列表和房东房源列表中，由原邀约经纪人修改后重新提交审核。
        </p>
      </div>
      <template #footer>
        <el-button @click="rejectDialog = false">取消</el-button>
        <el-button type="danger" :loading="rejectSubmitting" @click="submitReject">
          确认驳回
        </el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup>
import { computed, ref } from "vue";
import { ElMessage, ElMessageBox } from "element-plus";
import dayjs from "dayjs";

import { getLandlordDirectList, batchPass } from "@/api/house";
import { searchXiaoqu } from "@/api/center";

defineOptions({
  name: "LandlordReview",
});

// 这个列表后端只返回待审核房源（approval_status 为空串），
// 不需要审核状态筛选，页面所有状态展示都固定为「待审上架」。
const searchInfo = ref(defaultSearchInfo());

function defaultSearchInfo() {
  return {
    xiaoquId: "",
    phone: "",
    updatedRange: [],
  };
}

// ===== 小区远程搜索 =====
const xiaoquOptions = ref([]);
const searchXiaoquLoading = ref(false);

const remoteSearchXiaoqu = async (keyword) => {
  if (!keyword) {
    xiaoquOptions.value = [];
    return;
  }
  searchXiaoquLoading.value = true;
  const res = await searchXiaoqu(keyword);
  searchXiaoquLoading.value = false;
  xiaoquOptions.value = (res.data?.list || []).map((item) => ({
    value: item.ID,
    label: item.name,
  }));
};

// ===== 列表 =====
const loading = ref(false);
const rows = ref([]);
const currentId = ref("");
const page = ref(1);
const pageSize = ref(10);
const total = ref(0);

// 收款/时间等字段后端命名不完全统一，读的时候兼容驼峰与下划线
const pickField = (row, keys) => {
  for (const key of keys) {
    const value = row?.[key];
    if (value !== undefined && value !== null && value !== "") return value;
  }
  return "";
};

const submittedAt = (row) => {
  const raw = pickField(row, ["submittedAt", "submitted_at", "CreatedAt", "created_at"]);
  if (!raw) return null;
  const time = dayjs(raw);
  return time.isValid() ? time : null;
};

// 后端 /house/landlordDirect/list 的入参是 SearchNameResource：
// 服务端已固定 source_type=landlord_direct 且只返待审核房源，
// 这里只传分页和小区/手机号/最后编辑时间。
const buildQuery = () => {
  const info = searchInfo.value;
  const query = {
    page: page.value,
    pageSize: pageSize.value,
  };
  if (info.xiaoquId) query.xiaoquId = Number(info.xiaoquId);
  if (info.phone) query.phone = String(info.phone).trim();
  const [start, end] = info.updatedRange || [];
  if (start) {
    query.updatedAtStart = dayjs(start).startOf("day").format();
  }
  if (end) {
    // 后端按 [start, end) 比较，结束日取次日 0 点才覆盖当天
    query.updatedAtLast = dayjs(end).add(1, "day").startOf("day").format();
  }
  return query;
};

const loadList = async () => {
  loading.value = true;
  try {
    const res = await getLandlordDirectList(buildQuery());
    if (res.code !== 0) return;
    rows.value = res.data?.list || [];
    total.value = Number(res.data?.total || 0);
    // 删完/审完当前页可能变空，回退一页再拉
    if (!rows.value.length && page.value > 1) {
      page.value -= 1;
      loading.value = false;
      await loadList();
      return;
    }
    ensureSelection();
  } finally {
    loading.value = false;
  }
};

const currentRow = computed(
  () => rows.value.find((row) => String(row.ID) === String(currentId.value)) || null
);

const ensureSelection = () => {
  if (!rows.value.length) {
    currentId.value = "";
    return;
  }
  const exists = rows.value.some((row) => String(row.ID) === String(currentId.value));
  if (!exists) currentId.value = rows.value[0]?.ID ?? "";
};

const selectRow = (row) => {
  currentId.value = row?.ID ?? "";
};

const emptyText = "暂无待审核的房东直租房源";

const handleSearch = () => {
  page.value = 1;
  loadList();
};

const handleReset = () => {
  searchInfo.value = defaultSearchInfo();
  page.value = 1;
  currentId.value = "";
  loadList();
};

// ===== 展示字段 =====
const roomText = (row) => pickField(row, ["door_no", "room_code", "doorNo"]) || "—";

// 房东资料：接口出参是 ResourceVisitResponse（房源字段 + wxNickName / wxNo / phone），
// 房东直租房源 Owner=0，昵称/认证态/微信号都从 landlord_* 相关字段带出。
const landlordOf = (row) => {
  const id = pickField(row, ["landlord_user_id", "landlordUserId"]);
  const name = pickField(row, [
    "landlordNickname",
    "landlord_nickname",
    "landlordName",
    "landlord_name",
    "wxNickName",
  ]);
  const verified =
    typeof row?.landlordVerified === "boolean"
      ? row.landlordVerified
      : typeof row?.landlord_verified === "boolean"
        ? row.landlord_verified
        : null;
  return {
    // 拿不到昵称时把房东 ID 露出来（客服报单号要用），
    // 但未认证房东不兜底 ID：未认证时房东身份还没核实，露内部用户号没有意义
    name: name || (verified === false ? "" : id ? `#${id}` : ""),
    // 左侧卡片展示的微信号取房东授权手机号（认证后由微信授权回填）
    wx: pickField(row, ["landlordAuthorizedPhone", "landlord_authorized_phone"]),
    verified,
  };
};

const submitterName = (row) =>
  pickField(row, ["submitterName", "submitter_name", "inviterName", "inviter_name"]);

// ===== 详情下半部分：房源信息 / 房东与联系方式 / 来源与承诺 =====
const houseInfo = (row) => {
  const commission = Number(row?.commission_price || 0);
  return [
    { label: "小区", value: row?.xiaoqu || "—" },
    { label: "区域", value: pickField(row, ["region", "districts"]) || "—" },
    { label: "门牌号", value: roomText(row) },
    { label: "户型", value: row?.house_type || "—" },
    { label: "长租价格", value: `${Number(row?.price || 0)} 元/月`, strong: true },
    { label: "返佣", value: commission > 0 ? `${commission} 元（房源经纪人）` : "无" },
  ];
};

const landlordTitle = (row) => {
  const { name, verified } = landlordOf(row);
  if (!name) return verified === false ? "未认证" : "—";
  if (verified === true) return `${name} · 已实名`;
  if (verified === false) return `${name} · 未实名`;
  return name;
};

const contactInfo = (row) => [
  { label: "房东", value: landlordTitle(row) },
  {
    label: "授权微信电话",
    value:
      pickField(row, [
        "landlordAuthorizedPhone",
        "landlord_authorized_phone",
        "authorizedPhone",
        "authorized_phone",
        "landlordMobile",
        "wxMobile",
      ]) || "—",
  },
  {
    label: "对外联系电话",
    value:
      pickField(row, [
        "publicPhone",
        "public_phone",
        "landlordPublicPhone",
        "landlordPhone",
      ]) || row?.phone || "—",
  },
];

// 提交人字段后端已确定：submitterName / submitterCompany / submitterPhone，
// 按「姓名，公司名，电话」展示，缺哪项就跳过哪项
const submitterText = (row) => {
  const parts = [
    pickField(row, ["submitterName", "submitter_name"]),
    pickField(row, ["submitterCompany", "submitter_company"]),
    pickField(row, ["submitterPhone", "submitter_phone"]),
  ].filter(Boolean);
  return parts.length ? parts.join(" · ") : "—";
};

// 房源来源直接用后端给的 submitterSource 文案（如「经纪人录入」），
// 没有该字段时按来源类型兜底
const sourceText = (row) => {
  const label = pickField(row, ["submitterSource", "submitter_source"]);
  if (label) return label;
  const raw = String(
    pickField(row, ["submitType", "submit_type", "sourceLabel", "source_label"]) || ""
  ).toLowerCase();
  if (raw.includes("landlord") || raw.includes("房东")) return "房东发布";
  // 目前 landlord_direct 房源只由「经纪人发起邀约 → 房东授权」产生，
  // 房源信息是经纪人录的草稿，所以不传来源时按经纪人录入展示。
  return "经纪人录入";
};

const sourceInfo = (row) => [
  { label: "提交人", value: submitterText(row) },
  { label: "房源来源", value: sourceText(row) },
];

// 三项承诺：邀约链路里后端强制校验，缺省视为已确认；
// 后端回传明确 false/0 时才显示未确认。
const promiseFlags = (row) => {
  const flag = (keys) => {
    const value = pickField(row, keys);
    if (value === "") return true;
    if (value === false || value === 0 || value === "0" || value === "false") return false;
    return true;
  };
  return [
    { label: "实勘承诺", checked: flag(["promiseSurvey", "agentPromise", "agentPromiseAt"]) },
    { label: "委托承诺", checked: flag(["promiseEntrust", "entrusted"]) },
    { label: "真房源承诺", checked: flag(["promiseReal", "realPromise"]) },
  ];
};

const detailSub = (row) => {
  const who = submitterName(row);
  return ["房东直租", who ? `${who} 提交` : "房东提交", timeText(row)].join(" · ");
};

// 今天 09:12 / 昨天 17:30 / 11-02 16:40
const timeText = (row) => {
  const time = submittedAt(row);
  if (!time) return "—";
  const today = dayjs().startOf("day");
  const day = time.startOf("day");
  if (day.isSame(today)) return `今天 ${time.format("HH:mm")}`;
  if (day.isSame(today.subtract(1, "day"))) return `昨天 ${time.format("HH:mm")}`;
  if (time.isSame(dayjs(), "year")) return time.format("MM-DD HH:mm");
  return time.format("YYYY-MM-DD HH:mm");
};

const images = computed(() => {
  const list = currentRow.value?.attachments?.house;
  if (!Array.isArray(list)) return [];
  return list.map((item) => item?.url).filter(Boolean);
});

// ===== 审核动作 =====
// 后端 /house/approvalState：state=1 通过并上架，state=2 驳回并下架
const handlePass = async () => {
  const row = currentRow.value;
  if (!row?.ID) {
    ElMessage.warning("请先选择一套房源");
    return;
  }
  try {
    await ElMessageBox.confirm(
      `确定通过「${row.xiaoqu} ${roomText(row)}」并上架吗？`,
      "提示",
      {
        confirmButtonText: "通过上架",
        cancelButtonText: "取消",
        type: "info",
      }
    );
  } catch {
    return;
  }
  const res = await batchPass({ ids: [row.ID], state: 1 });
  if (res.code !== 0) return;
  ElMessage.success("已通过并上架");
  await loadList();
};

// 驳回原因码对齐后端接口文档 /house/approvalState 的 rejectReasonCode，
// 固定原因码与页面文案必须一致，提交人侧按原因码回显固定文案。
const REJECT_REASONS = [
  { code: "bad_image", label: "图片不清晰 / 非实拍" },
  { code: "price_mismatch", label: "价格与区域行情不符" },
  { code: "info_mismatch", label: "信息与提交内容不符" },
  { code: "duplicate", label: "重复房源" },
  { code: "already_rented", label: "房源已出租" },
  { code: "other", label: "其他" },
];

const rejectDialog = ref(false);
const rejectSubmitting = ref(false);
const rejectTarget = ref(null);
const rejectForm = ref({ rejectReasonCode: "", rejectReasonText: "" });

const resetReject = () => {
  rejectTarget.value = null;
  rejectForm.value = { rejectReasonCode: "", rejectReasonText: "" };
};

// 驳回先弹原因选择框，没有选原因不允许提交
const handleReject = () => {
  const row = currentRow.value;
  if (!row?.ID) {
    ElMessage.warning("请先选择一套房源");
    return;
  }
  rejectTarget.value = row;
  rejectForm.value = { rejectReasonCode: "", rejectReasonText: "" };
  rejectDialog.value = true;
};

const submitReject = async () => {
  const rejectReasonCode = rejectForm.value.rejectReasonCode;
  if (!rejectReasonCode) {
    ElMessage.warning("请选择驳回原因");
    return;
  }
  const rejectReasonText = String(rejectForm.value.rejectReasonText || "").trim();
  // 后端约定 rejectReasonCode 必填，选择 other 时 rejectReasonText 必填
  if (rejectReasonCode === "other" && !rejectReasonText) {
    ElMessage.warning("选择「其他」时请填写补充说明");
    return;
  }
  const row = rejectTarget.value;
  if (!row?.ID || rejectSubmitting.value) return;
  rejectSubmitting.value = true;
  try {
    const res = await batchPass({
      ids: [row.ID],
      state: 2,
      rejectReasonCode,
      // 非「其他」原因时说明可省略，不传空串避免后端存空文本
      rejectReasonText: rejectReasonText || undefined,
    });
    if (res.code !== 0) return;
    ElMessage.success("已驳回，房源已下架");
    rejectDialog.value = false;
    await loadList();
  } finally {
    rejectSubmitting.value = false;
  }
};

loadList();
</script>

<style lang="scss" scoped>
.landlord-review {
  display: flex;
  flex-direction: column;
  gap: 12px;
  height: calc(100vh - 120px);
  min-height: 480px;
}

.review-body {
  flex: 1;
  min-height: 0;
  display: flex;
  background: #fff;
  border: 1px solid #e4e7ed;
  border-radius: 4px;
  overflow: hidden;
}

/* 左侧待审列表 */
.review-list {
  display: flex;
  flex-direction: column;
  width: 340px;
  flex-shrink: 0;
  border-right: 1px solid #e4e7ed;
}

.review-list__head {
  display: flex;
  align-items: center;
  gap: 8px;
  height: 46px;
  padding: 0 16px;
  border-bottom: 1px solid #e4e7ed;
}

.review-list__tab {
  position: relative;
  height: 100%;
  display: inline-flex;
  align-items: center;
  color: #3a6ff2;
  font-size: 14px;
  font-weight: 600;

  &::after {
    content: "";
    position: absolute;
    left: 0;
    right: 0;
    bottom: 0;
    height: 2px;
    background: #3a6ff2;
  }
}

.review-list__count {
  color: #3a6ff2;
  font-size: 14px;
}

.review-list__scroll {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
}

.review-list__foot {
  display: flex;
  justify-content: center;
  padding: 10px 8px;
  border-top: 1px solid #e4e7ed;
}

.review-card {
  display: block;
  width: 100%;
  padding: 14px 16px;
  border: 0;
  border-bottom: 1px solid #e4e7ed;
  border-left: 3px solid transparent;
  background: #fff;
  text-align: left;
  cursor: pointer;
  transition: background 0.15s;

  &:hover {
    background: #f7f9fc;
  }

  &.is-active {
    background: #ecf2fe;
    border-left-color: #3a6ff2;
  }

  &__title {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 8px;
  }

  &__xiaoqu {
    font-size: 15px;
    font-weight: 600;
    color: #303133;
  }

  &__htype {
    font-size: 13px;
    color: #606266;
  }

  &__price {
    margin-top: 6px;
    font-size: 13px;
    color: #606266;
  }

  &__line {
    margin-top: 6px;
    font-size: 13px;
    color: #606266;
    word-break: break-all;
  }

  &__dim {
    color: #909399;
  }

  &__dot {
    margin: 0 4px;
    color: #c0c4cc;
  }
}

/* 状态标签 */
.soft-tag {
  display: inline-block;
  height: 22px;
  padding: 0 8px;
  border-radius: 4px;
  font-size: 12px;
  line-height: 22px;
  white-space: nowrap;
}

.soft-tag--warning {
  background: #fdf3e2;
  color: #b25e09;
}

.soft-tag--success {
  background: #eaf7f1;
  color: #0e9f5c;
}

.soft-tag--info {
  background: #f4f4f5;
  color: #606266;
}

/* 右侧详情 */
.review-detail {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;

  &--empty {
    align-items: center;
    justify-content: center;
  }

  &__head {
    display: flex;
    align-items: flex-start;
    justify-content: space-between;
    gap: 16px;
    padding: 18px 24px;
    border-bottom: 1px solid #e4e7ed;
  }

  &__title-wrap {
    min-width: 0;
  }

  &__title {
    margin: 0;
    font-size: 16px;
    font-weight: 600;
    color: #303133;
    line-height: 1.4;
  }

  &__sub {
    margin: 6px 0 0;
    font-size: 13px;
    color: #909399;
  }

  &__scroll {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
    padding: 16px 24px;
  }

  &__foot {
    display: flex;
    align-items: center;
    justify-content: flex-end;
    gap: 12px;
    padding: 12px 24px;
    border-top: 1px solid #e4e7ed;
  }

  &__done {
    font-size: 13px;
    color: #909399;
  }
}

.section-title {
  position: relative;
  padding-left: 10px;
  font-size: 14px;
  font-weight: 600;
  color: #303133;

  &::before {
    content: "";
    position: absolute;
    left: 0;
    top: 3px;
    bottom: 3px;
    width: 3px;
    border-radius: 2px;
    background: #3a6ff2;
  }

  &__count {
    font-weight: 400;
    color: #909399;
  }
}

.image-grid {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 12px;
  margin-top: 12px;
}

.image-cell {
  position: relative;
  aspect-ratio: 3 / 2;
  border-radius: 4px;
  overflow: hidden;
  background: #f2f3f5;

  &__index {
    position: absolute;
    top: 0;
    left: 0;
    z-index: 2;
    padding: 2px 7px;
    border-bottom-right-radius: 4px;
    background: rgba(0, 0, 0, 0.45);
    color: #fff;
    font-size: 12px;
    line-height: 16px;
  }

  &__img {
    width: 100%;
    height: 100%;
    display: block;
  }
}

/* 图片下方的信息区 */
.detail-section {
  margin-top: 22px;
}

.info-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  column-gap: 48px;
  margin-top: 6px;
}

.info-grid__cell {
  display: flex;
  align-items: baseline;
  gap: 12px;
  padding: 9px 0;
  border-bottom: 1px dashed #ebeef5;
  font-size: 13px;
}

.info-grid__label {
  flex: none;
  width: 64px;
  color: #909399;
}

.info-grid__value {
  color: #303133;

  &.is-strong {
    font-weight: 600;
  }
}

.kv-box {
  margin-top: 8px;
  padding: 4px 16px 8px;
  border-radius: 4px;
  background: #fafafa;
}

.kv-box__row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 24px;
  min-height: 34px;
  font-size: 13px;
}

.kv-box__label {
  flex: none;
  color: #909399;
}

.kv-box__value {
  color: #303133;
  text-align: right;
  word-break: break-all;
}

.promise-row {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  padding: 4px 0 6px;
}

.promise-tag {
  display: inline-flex;
  align-items: center;
  height: 26px;
  padding: 0 10px;
  border: 1px solid #d9e4fb;
  border-radius: 3px;
  background: #fff;
  color: #3a6ff2;
  font-size: 12px;
  line-height: 24px;

  &.is-off {
    border-color: #e4e7ed;
    color: #909399;
  }
}

/* 驳回弹窗 */
.reject-dialog {
  &__label {
    margin: 0 0 10px;
    font-size: 13px;
    color: #606266;
  }

  &__required {
    margin-left: 2px;
    color: #f56c6c;
  }

  &__optional {
    margin-left: 2px;
    color: #a8abb2;
    font-weight: 400;
  }

  &__tip {
    margin: 14px 0 0;
    padding-top: 12px;
    border-top: 1px solid #f0f2f5;
    font-size: 12px;
    line-height: 1.6;
    color: #909399;
  }
}

.reject-reasons {
  display: flex;
  flex-wrap: wrap;
  gap: 10px;
  margin-bottom: 14px;
}

.reject-reason {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  height: 32px;
  padding: 0 12px;
  border: 1px solid #dcdfe6;
  border-radius: 4px;
  background: #fff;
  color: #303133;
  font-size: 13px;
  line-height: 1;
  cursor: pointer;
  transition: all 0.15s;

  &:hover {
    border-color: #3a6ff2;
    color: #3a6ff2;
  }

  &.is-active {
    border-color: #3a6ff2;
    background: #ecf2fe;
    color: #3a6ff2;
  }
}

@media (max-width: 1440px) {
  .image-grid {
    grid-template-columns: repeat(3, minmax(0, 1fr));
  }
}
</style>
