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
              <span>{{ landlordOf(row).name }}</span>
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
// 房东直租房源 Owner=0，所以 wx* 目前靠 landlord_user_id 才查得到，取值按下面的顺序兜底。
const landlordOf = (row) => {
  const id = pickField(row, ["landlord_user_id", "landlordUserId"]);
  const name = pickField(row, [
    "landlordNickname",
    "landlord_nickname",
    "landlordName",
    "landlord_name",
    "wxNickName",
  ]);
  return {
    // 拿不到昵称时至少把房东 ID 露出来，客服报单号要用
    name: name || (id ? `#${id}` : "—"),
    wx: pickField(row, ["wxNo", "landlordWx", "landlord_wx", "landlordMobile"]),
    verified:
      typeof row?.landlordVerified === "boolean"
        ? row.landlordVerified
        : typeof row?.landlord_verified === "boolean"
          ? row.landlord_verified
          : null,
  };
};

const submitterName = (row) =>
  pickField(row, ["submitterName", "submitter_name", "inviterName", "inviter_name"]);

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
const runApprove = async (state) => {
  const row = currentRow.value;
  if (!row?.ID) {
    ElMessage.warning("请先选择一套房源");
    return;
  }
  const isPass = state === 1;
  try {
    await ElMessageBox.confirm(
      isPass
        ? `确定通过「${row.xiaoqu} ${roomText(row)}」并上架吗？`
        : `确定驳回「${row.xiaoqu} ${roomText(row)}」吗？驳回后房源会下架，房东修改后可重新提交。`,
      "提示",
      {
        confirmButtonText: isPass ? "通过上架" : "驳回",
        cancelButtonText: "取消",
        type: isPass ? "info" : "warning",
      }
    );
  } catch {
    return;
  }
  const res = await batchPass({ ids: [row.ID], state });
  if (res.code !== 0) return;
  ElMessage.success(isPass ? "已通过并上架" : "已驳回");
  await loadList();
};

const handlePass = () => runApprove(1);
const handleReject = () => runApprove(2);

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

@media (max-width: 1440px) {
  .image-grid {
    grid-template-columns: repeat(3, minmax(0, 1fr));
  }
}
</style>
