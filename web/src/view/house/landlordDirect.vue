<template>
  <div class="landlord-direct">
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
            :loading="xiaoquLoading"
            style="width: 180px"
          >
            <el-option
              v-for="item in xiaoquOptions"
              :key="item.ID"
              :label="item.name"
              :value="String(item.ID)"
            />
          </el-select>
        </el-form-item>
        <el-form-item label="门牌号">
          <el-input
            v-model="searchInfo.doorNo"
            placeholder="门牌号"
            clearable
            style="width: 150px"
          />
        </el-form-item>
        <el-form-item label="是否推广">
          <el-select
            v-model="searchInfo.isPromoted"
            placeholder="请选择是否推广"
            clearable
            style="width: 160px"
          >
            <el-option
              v-for="item in yesNoOptions"
              :key="item.value"
              :label="item.label"
              :value="item.value"
            />
          </el-select>
        </el-form-item>
        <el-form-item label="人工审核状态">
          <el-select
            v-model="searchInfo.approvalStatus"
            placeholder="请选择人工审核状态"
            clearable
            style="width: 180px"
          >
            <el-option
              v-for="item in approvalOptions"
              :key="item.value"
              :label="item.label"
              :value="item.value"
            />
          </el-select>
        </el-form-item>
        <el-form-item label="是否有图">
          <el-select
            v-model="searchInfo.hasPic"
            placeholder="请选择是否有图"
            clearable
            style="width: 160px"
          >
            <el-option
              v-for="item in yesNoOptions"
              :key="item.value"
              :label="item.label"
              :value="item.value"
            />
          </el-select>
        </el-form-item>
        <el-form-item label="最后编辑时间">
          <el-date-picker
            v-model="searchInfo.updatedRange"
            type="daterange"
            range-separator="至"
            start-placeholder="开始日期"
            end-placeholder="结束日期"
            value-format="YYYY-MM-DD"
            style="width: 250px"
          />
        </el-form-item>
        <el-form-item>
          <el-button type="primary" icon="search" @click="onSubmit">查询</el-button>
          <el-button icon="refresh" @click="onReset">重置</el-button>
        </el-form-item>
      </el-form>
    </div>

    <div class="gva-table-box">
      <!-- 批量操作 -->
      <div class="batch-bar">
        <el-button type="danger" @click="handleBatchDown">批量下架</el-button>
        <span class="batch-bar__tip">已选 {{ selectedRows.length }} 条</span>
      </div>

      <el-table
        v-loading="loading"
        :data="tableData"
        row-key="ID"
        :header-cell-style="headerCellStyle"
        @selection-change="handleSelectionChange"
      >
        <el-table-column type="selection" width="50" />
        <el-table-column align="left" label="房源信息" min-width="240">
          <template #default="scope">
            <div class="house-info">
              <div class="thumb-grid">
                <template v-if="rowImages(scope.row).length">
                  <div
                    v-for="(url, index) in visibleThumbs(scope.row)"
                    :key="index"
                    class="thumb"
                  >
                    <el-image :src="url" fit="cover" class="thumb__img">
                      <template #error>
                        <div class="thumb__empty">
                          <el-icon><icon-picture /></el-icon>
                        </div>
                      </template>
                    </el-image>
                  </div>
                  <div v-if="moreCount(scope.row)" class="thumb thumb--more">
                    +{{ moreCount(scope.row) }}
                  </div>
                </template>
                <div v-else class="thumb--placeholder">
                  <el-icon><icon-picture /></el-icon>
                </div>
              </div>
              <div class="house-info__text">
                <div class="house-info__xiaoqu">{{ scope.row.xiaoqu || "—" }}</div>
                <div class="house-info__door">{{ scope.row.door_no || "—" }}</div>
              </div>
            </div>
          </template>
        </el-table-column>
        <el-table-column align="left" label="出租类型" min-width="110">
          <template #default="scope">
            <span class="text-main">
              {{ rentTypeText(scope.row) || "—" }}
            </span>
          </template>
        </el-table-column>
        <el-table-column align="left" label="平台推广" min-width="170">
          <template #default="scope">
            <div class="promo">
              <div class="promo__line promo__line--price">
                {{ scope.row.price || 0 }}元/月
                <span v-if="isPromoted(scope.row)" class="soft-tag soft-tag--promo">
                  推广中
                </span>
              </div>
              <div class="promo__line promo__line--price">
                返佣: {{ commissionText(scope.row) }}
              </div>
            </div>
          </template>
        </el-table-column>
        <el-table-column align="left" label="人工审核状态" min-width="190">
          <template #default="scope">
            <span class="soft-tag" :class="approvalTag(scope.row).className">
              {{ approvalTag(scope.row).label }}
            </span>
            <div v-if="rejectReasons(scope.row).length" class="reject-lines">
              <div
                v-for="(line, index) in rejectReasons(scope.row)"
                :key="index"
                class="reject-lines__item"
              >
                {{ line }}
              </div>
            </div>
          </template>
        </el-table-column>
        <el-table-column align="left" label="出租状态" min-width="150">
          <template #default="scope">
            <span class="soft-tag" :class="rentTag(scope.row).className">
              {{ rentTag(scope.row).label }}
            </span>
            <div v-if="offShelfNote(scope.row)" class="status-note">
              {{ offShelfNote(scope.row) }}
            </div>
          </template>
        </el-table-column>
        <el-table-column align="left" label="房东" min-width="140">
          <template #default="scope">
            <template v-if="landlordOf(scope.row).name">
              <span class="landlord-name">{{ landlordOf(scope.row).name }}</span>
              <span
                v-if="!landlordOf(scope.row).verified"
                class="soft-tag soft-tag--warning landlord-unverified"
              >
                未实名
              </span>
            </template>
            <span v-else class="soft-tag soft-tag--warning">房东未认证</span>
          </template>
        </el-table-column>
        <el-table-column align="left" label="授权微信电话" min-width="130">
          <template #default="scope">
            <span class="text-main">{{ scope.row.landlordAuthorizedPhone || "—" }}</span>
          </template>
        </el-table-column>
        <el-table-column align="left" label="对外联系电话" min-width="130">
          <template #default="scope">
            <span class="text-main">{{ publicPhone(scope.row) || "—" }}</span>
          </template>
        </el-table-column>
        <el-table-column align="left" label="是否有图" min-width="100">
          <template #default="scope">
            <span v-if="rowImages(scope.row).length" class="text-main">
              有图 {{ rowImages(scope.row).length }}张
            </span>
            <span v-else class="text-danger">无图</span>
          </template>
        </el-table-column>
        <el-table-column align="left" label="访问数" min-width="80">
          <template #default="scope">
            <span class="text-main">{{ scope.row.view || 0 }}</span>
          </template>
        </el-table-column>
        <el-table-column align="left" label="点击联系方式" min-width="110">
          <template #default="scope">
            <span class="text-main">{{ scope.row.click || 0 }}</span>
          </template>
        </el-table-column>
        <el-table-column align="left" label="加微信" min-width="110">
          <template #default="scope">
            <span v-if="wxAdded(scope.row)" class="soft-tag soft-tag--success">
              已加微信
            </span>
            <span v-else class="text-danger">待添加</span>
          </template>
        </el-table-column>
        <el-table-column align="left" label="发布时间" min-width="165">
          <template #default="scope">
            <span class="text-main">{{ timeText(scope.row.published_at) }}</span>
          </template>
        </el-table-column>
        <el-table-column align="left" label="下架时间" min-width="165">
          <template #default="scope">
            <span class="text-main">{{ timeText(offShelfAt(scope.row)) }}</span>
          </template>
        </el-table-column>
        <el-table-column align="left" label="操作" width="170" fixed="right">
          <template #default="scope">
            <el-button
              link
              type="primary"
              :loading="wxPendingId === scope.row.ID"
              @click="handleToggleWx(scope.row)"
            >
              {{ wxAdded(scope.row) ? "取消标记" : "标记加微信" }}
            </el-button>
            <el-button
              v-if="isOnShelf(scope.row)"
              link
              type="danger"
              @click="handleRowOffShelf(scope.row)"
            >
              下架
            </el-button>
          </template>
        </el-table-column>
      </el-table>

      <div class="pager">
        <el-pagination
          v-model:current-page="page"
          v-model:page-size="pageSize"
          :total="total"
          :page-sizes="[10, 20, 50, 100]"
          layout="total, sizes, prev, pager, next"
          background
          @current-change="loadList"
          @size-change="handleSizeChange"
        />
      </div>
    </div>
  </div>
</template>

<script setup>
import { ref } from "vue";
import { ElMessage, ElMessageBox } from "element-plus";
import dayjs from "dayjs";

import {
  getLandlordDirectAllList,
  changeHouseState,
  markLandlordDirectWechat,
} from "@/api/house";
import { searchXiaoqu } from "@/api/center";

defineOptions({
  name: "LandlordDirect",
});

// 是否类筛选项：后端按字符串 "true"/"false" 判断
const yesNoOptions = [
  { value: "true", label: "是" },
  { value: "false", label: "否" },
];

// 存储值是「通过 / 未通过 / 未审核(空串)」，传「待审核」时后端会转成 approval_status 为空串
const approvalOptions = [
  { value: "通过", label: "已通过" },
  { value: "待审核", label: "待审核" },
  { value: "未通过", label: "被驳回" },
];

// 驳回原因码 → 展示文案（server/model/house/enums.go: RejectReason*）
const REJECT_REASON_LABELS = {
  bad_image: "图片不清晰 / 非实拍",
  price_mismatch: "价格与区域行情不符",
  info_mismatch: "信息与提交内容不符",
  duplicate: "重复房源",
  already_rented: "房源已出租",
  other: "其他",
};

// 下架来源（service/house/landlord_resource.go: OffShelfSource*）
const OFF_SHELF_SOURCE_LABELS = {
  landlord_self: "房东下架",
  support: "客服下架",
};

const OFF_SHELF_REASON_LABELS = {
  rented: "已出租",
  expired: "系统下架",
  admin: "后台下架",
  manual: "手动下架",
  membership_expired: "会员到期下架",
  entitlement_expired: "额度到期下架",
  membership_disabled: "会员停用下架",
};

const RENTAL_PERIOD_LABELS = {
  not_rent: "不租了",
  one_month: "1 个月",
  two_months: "2 个月",
  three_months: "3 个月",
  four_months: "4 个月",
  five_months: "5 个月",
  six_months: "6 个月",
  seven_months: "7 个月",
  eight_months: "8 个月",
  nine_months: "9 个月",
  ten_months: "10 个月",
  eleven_months: "11 个月",
  under_1_year: "1~11 个月（旧值）",
  one_year: "1 年",
  over_1_year: "1 年以上",
};

const searchInfo = ref(defaultSearchInfo());

function defaultSearchInfo() {
  return {
    xiaoquId: "",
    doorNo: "",
    isPromoted: "",
    approvalStatus: "",
    hasPic: "",
    updatedRange: [],
  };
}

const page = ref(1);
const pageSize = ref(20);
const total = ref(0);
const loading = ref(false);
const tableData = ref([]);
const selectedRows = ref([]);
// 正在提交微信标记的房源 ID，用来给按钮做 loading
const wxPendingId = ref(0);

const headerCellStyle = {
  background: "#eef1f6",
  color: "#606266",
  fontWeight: "600",
};

// ===== 小区远程搜索 =====
const xiaoquOptions = ref([]);
const xiaoquLoading = ref(false);

const remoteSearchXiaoqu = async (keyword) => {
  if (!keyword) {
    xiaoquOptions.value = [];
    return;
  }
  xiaoquLoading.value = true;
  try {
    const res = await searchXiaoqu(keyword);
    xiaoquOptions.value = res.data?.list || [];
  } finally {
    xiaoquLoading.value = false;
  }
};

// ===== 查询参数 =====
// /house/landlordDirect/all 的入参是 request.SearchNameResource，
// 服务端固定 source_type=landlord_direct，所以前端不再传 sourceType。
const buildQuery = () => {
  const info = searchInfo.value;
  const query = {
    page: page.value,
    pageSize: pageSize.value,
  };
  if (info.xiaoquId) query.xiaoquId = Number(info.xiaoquId);
  // 后端 PageInfo.Keyword 用于 door_no 模糊匹配
  const keyword = String(info.doorNo || "").trim();
  if (keyword) query.keyword = keyword;
  if (info.isPromoted) query.isPromoted = info.isPromoted;
  if (info.approvalStatus) query.approvalStatus = info.approvalStatus;
  if (info.hasPic) query.hasPic = info.hasPic;
  // 后端只在 updatedAtStart/updatedAtLast 同时非零时生效，两个条件成对下发
  const [start, end] = info.updatedRange || [];
  if (start && end) {
    query.updatedAtStart = dayjs(start).startOf("day").format();
    // 后端按 [start, end) 比较，结束日取次日 0 点才覆盖当天
    query.updatedAtLast = dayjs(end).add(1, "day").startOf("day").format();
  }
  return query;
};

const loadList = async () => {
  loading.value = true;
  try {
    const res = await getLandlordDirectAllList(buildQuery());
    if (res.code !== 0) return;
    tableData.value = res.data?.list || [];
    total.value = Number(res.data?.total || 0);
    if (!tableData.value.length && page.value > 1) {
      page.value -= 1;
      loading.value = false;
      await loadList();
    }
  } finally {
    loading.value = false;
  }
};

const onSubmit = () => {
  page.value = 1;
  loadList();
};

const onReset = () => {
  searchInfo.value = defaultSearchInfo();
  page.value = 1;
  loadList();
};

const handleSizeChange = () => {
  page.value = 1;
  loadList();
};

const handleSelectionChange = (rows) => {
  selectedRows.value = rows;
};

// ===== 单元格取值 =====
const rowImages = (row) => {
  const list = row?.attachments?.house;
  if (!Array.isArray(list)) return [];
  return list.map((item) => item?.url).filter(Boolean);
};

// 最多展示 4 格：超过 4 张时第 4 格显示 +N
const visibleThumbs = (row) => {
  const list = rowImages(row);
  return list.length > 4 ? list.slice(0, 3) : list;
};

const moreCount = (row) => {
  const count = rowImages(row).length;
  return count > 4 ? count - 3 : 0;
};

const rentTypeText = (row) => {
  const parts = [row?.rent_type, row?.house_type].filter(Boolean);
  return parts.join(" ");
};

const commissionText = (row) => {
  const value = Number(row?.commission_price || 0);
  return value > 0 ? `${value}元` : "无";
};

const isPromoted = (row) => row?.is_promoted === true;

// 审核状态：未审核在库里是空串，接口按「待审核」下发
const approvalTag = (row) => {
  switch (row?.approval_status) {
    case "通过":
      return { label: "已通过", className: "soft-tag--success" };
    case "未通过":
      return { label: "被驳回", className: "soft-tag--danger" };
    default:
      return { label: "待审核", className: "soft-tag--warning" };
  }
};

// 驳回原因：原因码 + 补充说明（approvalRejectReasonCode / approvalRejectReasonText）
const rejectReasons = (row) => {
  if (row?.approval_status !== "未通过") return [];
  const code = String(row?.approvalRejectReasonCode || "");
  const text = String(row?.approvalRejectReasonText || "");
  const lines = [];
  if (code) lines.push(REJECT_REASON_LABELS[code] || code);
  if (text) lines.push(text);
  return lines;
};

// 出租状态：房东直租房源未审核时库里是「已下架」，接口已统一映射成「待审核」
const rentTag = (row) => {
  if (row?.status === "已下架") {
    return { label: "已下架", className: "soft-tag--info" };
  }
  if (row?.status === "待审核" || !row?.approval_status) {
    return { label: "待审核", className: "soft-tag--plain" };
  }
  return { label: "待出租", className: "soft-tag--warning" };
};

const isOnShelf = (row) => row?.status === "待出租";

// 已下架时补一行来源/原因，例如「房东下架 · 已出租 6个月」「系统下架」
const offShelfNote = (row) => {
  if (row?.status !== "已下架") return "";
  const source = String(row?.off_shelf_source || "");
  const reason = String(row?.off_shelf_reason || "");
  const period = String(row?.rental_period || "");
  const parts = [];
  if (OFF_SHELF_SOURCE_LABELS[source]) parts.push(OFF_SHELF_SOURCE_LABELS[source]);
  if (OFF_SHELF_REASON_LABELS[reason]) parts.push(OFF_SHELF_REASON_LABELS[reason]);
  if (reason === "rented" && RENTAL_PERIOD_LABELS[period]) {
    parts.push(RENTAL_PERIOD_LABELS[period]);
  }
  return parts.join(" · ");
};

// 房东信息取自 LandlordDirectReviewResponse 的 landlordName / landlordVerified
const landlordOf = (row) => ({
  name: row?.landlordName || "",
  verified: row?.landlordVerified === true,
});

const publicPhone = (row) => row?.landlordPublicPhone || row?.phone || "";

const wxAdded = (row) => row?.wechatAdded === true;

// 后端没有单独的下架时间字段：已下架的房源用最后编辑时间近似
const offShelfAt = (row) => {
  if (row?.status !== "已下架") return "";
  return row?.updated_last_at || "";
};

const timeText = (raw) => {
  if (!raw) return "—";
  const time = dayjs(raw);
  return time.isValid() ? time.format("YYYY-MM-DD HH:mm:ss") : "—";
};

// ===== 操作 =====
// /house/state：state=2 下架（会同时取消推广）
const handleBatchDown = async () => {
  if (!selectedRows.value.length) {
    ElMessage.warning("请先勾选需要下架的房源");
    return;
  }
  try {
    await ElMessageBox.confirm(
      `确定下架选中的 ${selectedRows.value.length} 套房源吗？`,
      "提示",
      { confirmButtonText: "确定", cancelButtonText: "取消", type: "warning" }
    );
  } catch {
    return;
  }
  const res = await changeHouseState({
    ids: selectedRows.value.map((row) => row.ID),
    state: 2,
  });
  if (res.code !== 0) return;
  ElMessage.success("已下架");
  await loadList();
};

const handleRowOffShelf = async (row) => {
  try {
    await ElMessageBox.confirm(
      `确定下架「${row.xiaoqu || ""} ${row.door_no || ""}」吗？`,
      "提示",
      { confirmButtonText: "下架", cancelButtonText: "取消", type: "warning" }
    );
  } catch {
    return;
  }
  const res = await changeHouseState({ ids: [row.ID], state: 2 });
  if (res.code !== 0) return;
  ElMessage.success("已下架");
  await loadList();
};

// /house/landlordDirect/addWechat：标记/取消「是否已添加房东微信」
const handleToggleWx = async (row) => {
  const next = !wxAdded(row);
  try {
    await ElMessageBox.confirm(
      next
        ? `确认已添加房东「${landlordOf(row).name || "—"}」的微信？`
        : `确认取消「${landlordOf(row).name || "—"}」的已加微信标记？`,
      "提示",
      { confirmButtonText: "确认", cancelButtonText: "取消", type: "info" }
    );
  } catch {
    return;
  }
  wxPendingId.value = row.ID;
  try {
    const res = await markLandlordDirectWechat({
      resourceId: row.ID,
      added: next,
    });
    if (res.code !== 0) return;
    row.wechatAdded = next;
    ElMessage.success(next ? "已标记为已加微信" : "已取消标记");
  } finally {
    wxPendingId.value = 0;
  }
};

// 初始加载
loadList();
</script>

<style lang="scss" scoped>
.landlord-direct {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.batch-bar {
  display: flex;
  align-items: center;
  gap: 12px;
  margin-bottom: 12px;
}

.batch-bar__tip {
  font-size: 13px;
  color: #909399;
}

/* 房源信息列：缩略图宫格 + 小区/户室 */
.house-info {
  display: flex;
  align-items: center;
  gap: 10px;
}

.thumb-grid {
  display: grid;
  grid-template-columns: repeat(2, 42px);
  grid-auto-rows: 42px;
  gap: 4px;
  flex-shrink: 0;
}

.thumb {
  width: 42px;
  height: 42px;
  border-radius: 4px;
  overflow: hidden;
  background: #f2f3f5;
}

.thumb__img {
  display: block;
  width: 100%;
  height: 100%;
}

.thumb__empty {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 100%;
  height: 100%;
  color: #c0c4cc;
}

.thumb--more {
  display: flex;
  align-items: center;
  justify-content: center;
  background: #2f3a47;
  color: #fff;
  font-size: 13px;
  font-weight: 600;
}

.thumb--placeholder {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 88px;
  height: 88px;
  border: 1px dashed #dcdfe6;
  border-radius: 4px;
  color: #c0c4cc;
  font-size: 22px;
}

.house-info__text {
  min-width: 0;
}

.house-info__xiaoqu {
  font-size: 14px;
  font-weight: 600;
  color: #303133;
  line-height: 1.4;
  word-break: break-all;
}

.house-info__door {
  margin-top: 2px;
  font-size: 12px;
  color: #909399;
}

/* 平台推广 */
.promo__line {
  font-size: 13px;
  line-height: 1.6;
}

.promo__line--price {
  color: #f56c6c;
}

/* 驳回原因 */
.reject-lines {
  margin-top: 4px;
  font-size: 12px;
  line-height: 1.5;
  color: #f56c6c;
}

.reject-lines__item {
  word-break: break-all;
}

/* 下架说明 */
.status-note {
  margin-top: 2px;
  font-size: 12px;
  line-height: 1.5;
  color: #909399;
}

.landlord-name {
  color: #303133;
}

.landlord-unverified {
  margin-left: 6px;
}

.text-main {
  color: #303133;
}

.text-danger {
  color: #f56c6c;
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

.soft-tag--success {
  background: #eaf7f1;
  color: #0e9f5c;
}

.soft-tag--warning {
  background: #fdf3e2;
  color: #b25e09;
}

.soft-tag--danger {
  background: #fdebef;
  color: #f56c6c;
}

.soft-tag--info {
  background: #f4f4f5;
  color: #606266;
}

.soft-tag--plain {
  border: 1px solid #e4e7ed;
  background: #fff;
  color: #909399;
}

.soft-tag--promo {
  margin-left: 4px;
  background: #ecf2fe;
  color: #3a6ff2;
}

.pager {
  display: flex;
  justify-content: flex-end;
  padding-top: 12px;
}
</style>
