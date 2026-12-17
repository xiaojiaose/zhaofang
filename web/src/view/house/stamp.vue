<template>
  <div>
    <!-- 筛选区 -->
    <div class="gva-search-box">
      <el-form ref="searchFormRef" :inline="true" :model="searchInfo">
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
        <el-form-item label="门牌号">
          <el-input
            v-model="searchInfo.keyword"
            placeholder="门牌号"
            clearable
            style="width: 160px"
          />
        </el-form-item>
        <el-form-item label="经纪人手机号">
          <el-input
            v-model="searchInfo.phone"
            placeholder="经纪人手机号"
            clearable
            style="width: 170px"
          />
        </el-form-item>
        <el-form-item label="审核状态">
          <el-select
            v-model="searchInfo.approvalStatus"
            placeholder="请选择审核状态"
            clearable
            style="width: 160px"
          >
            <el-option
              v-for="item in approvalStatusOptions"
              :key="item.value"
              :label="item.label"
              :value="item.value"
            />
          </el-select>
        </el-form-item>
        <el-form-item label="是否置顶">
          <el-select
            v-model="searchInfo.isTop"
            placeholder="请选择是否置顶"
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
              :label="item.value === 'true' ? '有图' : '无图'"
              :value="item.value"
            />
          </el-select>
        </el-form-item>
        <el-form-item label="最后编辑时间">
          <el-date-picker
            v-model="searchInfo.updatedAtStart"
            type="date"
            placeholder="开始日期"
            value-format="YYYY-MM-DD"
            style="width: 140px"
          />
          <span class="date-sep">至</span>
          <el-date-picker
            v-model="searchInfo.updatedAtLast"
            type="date"
            placeholder="结束日期"
            value-format="YYYY-MM-DD"
            style="width: 140px"
          />
        </el-form-item>
        <el-form-item>
          <el-button type="primary" icon="search" @click="onSubmit"> 查询 </el-button>
          <el-button icon="refresh" @click="onReset"> 重置 </el-button>
        </el-form-item>
      </el-form>
    </div>
    <el-divider />

    <!-- 批量操作 -->
    <div class="gva-table-box">
      <div class="batch-bar">
        <el-button type="primary" @click="handleBatchPass">批量通过</el-button>
        <el-button type="danger" @click="handleBatchDown">批量下架</el-button>
      </div>
    </div>

    <!-- 列表 -->
    <div class="gva-table-box">
      <el-table
        :data="tableData"
        row-key="ID"
        :header-cell-style="headerCellStyle"
        @selection-change="handleSelectionChange"
      >
        <el-table-column type="selection" width="55" />
        <el-table-column align="left" label="房源信息" min-width="260">
          <template #default="scope">
            <div class="house-info" @click="handleView(scope.row)">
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
                <div class="house-info__xiaoqu">{{ scope.row.xiaoqu }}</div>
                <div class="house-info__door">{{ scope.row.door_no }}</div>
              </div>
            </div>
          </template>
        </el-table-column>
        <el-table-column align="left" label="出租类型" min-width="130">
          <template #default="scope">
            <span class="text-main">
              {{ scope.row.rent_type }} {{ scope.row.house_type }}
            </span>
          </template>
        </el-table-column>
        <el-table-column align="left" label="平台推广" min-width="180">
          <template #default="scope">
            <div class="promo">
              <div class="promo__line">{{ scope.row.price || 0 }}元/月</div>
              <div class="promo__line">返佣: {{ scope.row.commission_price || 0 }}元</div>
            </div>
          </template>
        </el-table-column>
        <el-table-column align="left" label="审核状态" min-width="110">
          <template #default="scope">
            <span class="soft-tag" :class="approvalTag(scope.row).className">
              {{ approvalTag(scope.row).label }}
            </span>
          </template>
        </el-table-column>
        <el-table-column align="left" label="出租状态" min-width="110">
          <template #default="scope">
            <span class="soft-tag" :class="rentStatusTag(scope.row).className">
              {{ rentStatusTag(scope.row).label }}
            </span>
          </template>
        </el-table-column>
        <el-table-column align="left" label="维护情况" min-width="140" sortable prop="updated_last_at">
          <template #default="scope">
            <span class="text-secondary"
              >距上次编辑 {{ lastEditDays(scope.row) ?? "-" }} 天</span
            >
          </template>
        </el-table-column>
        <el-table-column align="left" label="推广" min-width="110">
          <template #default="scope">
            <el-button
              class="op-button"
              type="primary"
              v-if="scope.row.status === '已下架'"
              @click="changeState(scope.row, 1)"
              >上架</el-button
            >
            <el-button
              class="op-button"
              type="danger"
              v-else
              @click="changeState(scope.row, 2)"
              >下架</el-button
            >
          </template>
        </el-table-column>
        <el-table-column align="left" label="是否置顶" min-width="110">
          <template #default="scope">
            <span v-if="scope.row.is_promoted" class="soft-tag soft-tag--primary"
              >置顶房源</span
            >
            <span v-else class="text-placeholder">未置顶</span>
          </template>
        </el-table-column>
        <el-table-column align="left" label="是否有图" min-width="110">
          <template #default="scope">
            <span v-if="rowImages(scope.row).length" class="text-main">
              有图 {{ rowImages(scope.row).length }}张
            </span>
            <span v-else class="text-danger">无图</span>
          </template>
        </el-table-column>
        <el-table-column align="left" label="访问数" min-width="90">
          <template #default="scope">
            <span class="text-main">{{ scope.row.view || 0 }}</span>
          </template>
        </el-table-column>
        <el-table-column align="left" label="点击联系方式" min-width="120">
          <template #default="scope">
            <span class="text-main">{{ scope.row.click || 0 }}</span>
          </template>
        </el-table-column>
        <el-table-column align="left" label="发布时间" min-width="170" sortable prop="CreatedAt">
          <template #default="scope">
            <span class="text-secondary">{{ formatTime(scope.row) }}</span>
          </template>
        </el-table-column>
        <el-table-column label="操作" min-width="150" fixed="right">
          <template #default="scope">
            <el-button link type="primary" @click="handleView(scope.row)">查看</el-button>
            <el-button
              link
              type="danger"
              v-if="scope.row.status === '已下架'"
              @click="changeState(scope.row, 1)"
              >重新上架</el-button
            >
            <el-button link type="danger" v-else @click="changeState(scope.row, 2)"
              >下架</el-button
            >
          </template>
        </el-table-column>
      </el-table>
      <div class="gva-pagination">
        <el-pagination
          :current-page="page"
          :page-size="pageSize"
          :page-sizes="[10, 30, 50, 100]"
          :total="total"
          layout="total, sizes, prev, pager, next, jumper"
          @current-change="handleCurrentChange"
          @size-change="handleSizeChange"
        />
      </div>
    </div>

    <el-drawer
      v-model="houseDetailDialog"
      :size="appStore.drawerSize"
      :show-close="false"
      :close-on-press-escape="false"
      :close-on-click-modal="false"
    >
      <template #header>
        <div class="flex justify-between items-center">
          <span class="text-lg">房源</span>
          <div>
            <el-button @click="closeEditHouseDialog" type="primary">关 闭</el-button>
          </div>
        </div>
      </template>

      <el-form ref="houseFormRef" :rules="rules" :model="form" label-width="80px">
        <el-form-item label="出租类型" prop="rent_type">
          <el-radio-group v-model="form.rent_type" disabled>
            <el-radio
              v-for="item in rentTypeOptions"
              :key="item.value"
              :label="item.label"
            />
          </el-radio-group>
        </el-form-item>
        <el-form-item label="小区名称" prop="xiaoqu_id">
          <el-input v-model="form.xiaoqu" disabled />
        </el-form-item>
        <el-form-item label="户室号" prop="door_no">
          <el-input v-model="form.door_no" disabled />
          <br />
          <el-text class="mx-1" type="info">户室信息将不在用户端展示具体信息</el-text>
        </el-form-item>
        <el-form-item
          label="房间号"
          prop="room_code"
          v-if="form.rent_type !== '整租' && form.rent_type !== '房东房源'"
        >
          <el-select
            v-model="form.room_code"
            class="m-2"
            placeholder="请选择房间号"
            style="width: 240px"
            disabled
          >
            <el-option
              v-for="item in [1, 2, 3, 4, 5, 6, 7, 8, 9, 10]"
              :key="item"
              :label="item"
              :value="item"
            />
          </el-select>
          <el-text class="mx-1" type="info"
            >注：自进门右手起，逆时针数，不区分空间功能，第一间为1号，房间有门即算。</el-text
          >
        </el-form-item>
        <el-form-item label="户型" prop="house_type">
          <el-radio-group v-model="form.house_type" disabled>
            <el-radio
              v-for="item in houseTypeOptions[form.rent_type]"
              :key="item.value"
              :label="item.label"
            />
          </el-radio-group>
        </el-form-item>
        <el-divider />
        <el-form-item label="月租金" prop="price">
          <el-input type="number" v-model="form.price" disabled>
            <template #append>元/月</template>
          </el-input>
          <el-text class="mx-1" type="danger">年租月付的价格</el-text>
        </el-form-item>
        <el-form-item label="返佣金额" prop="commission_price">
          <el-input type="number" v-model="form.commission_price" disabled>
            <template #append>元</template>
          </el-input>
        </el-form-item>
        <el-form-item label="亮点" prop="feature">
          <el-checkbox-group v-model="form.feature" disabled>
            <el-checkbox
              v-for="item in featureOptions[form.rent_type]"
              :key="item.value"
              :label="item.label"
              name="feature"
            />
          </el-checkbox-group>
        </el-form-item>
        <el-divider />
        <warning-bar
          title="不能出现任意联系方式（包括但不限于QQ、微信、电话、网址、MSN、邮箱等）；请勿添加其他小区广告，请勿输入与出租房源无关内容或非法信息。"
        />
        <el-form-item label="备注" prop="remarks">
          <el-input v-model="form.remarks" type="textarea" :rows="4" disabled />
        </el-form-item>
        <el-divider />
        <warning-bar
          title="引起99%房源下架的图片规则：1、不得违反经纪公司logo发布规则（限1个，白色半透明且尺寸在25%以内） 2、不得盗图（含58、赶集、安居客等logo）3、不得有任何装饰、图文"
        />
        <el-form-item label="房源图片" prop="fileList">
          <el-image
            v-for="item in form.fileList"
            :key="item.url"
            :src="item.url"
            fit="contain"
            :preview-src-list="form.fileList.map((item) => item.url)"
            style="width: 150px; height: 150px; margin-right: 10px"
          />
        </el-form-item>
        <el-form-item label="联系电话" prop="phone">
          <el-input v-model="form.phone" disabled />
        </el-form-item>
      </el-form>
    </el-drawer>
  </div>
</template>

<script setup>
import { ref } from "vue";

import { getHouseList, changeHouseState, batchPass } from "@/api/house";
import WarningBar from "@/components/warningBar/warningBar.vue";
import { ElMessage, ElMessageBox } from "element-plus";
import { Picture as IconPicture } from "@element-plus/icons-vue";
import { useAppStore } from "@/pinia";
import dayjs from "dayjs";

import { searchXiaoqu, getHouseOptions } from "@/api/center";

defineOptions({
  name: "House",
});

const appStore = useAppStore();

// 表头样式：浅灰底 + 深灰字，与设计稿一致
const headerCellStyle = {
  background: "#eef1f6",
  color: "#606266",
  fontWeight: "600",
};

// ===== 筛选条件 =====
// 注：置顶与推广在产品口径上是同一件事（后端只有 is_promoted 一个字段），
// 所以只保留「是否置顶」一个下拉框。
const searchInfo = ref(defaultSearchInfo());

function defaultSearchInfo() {
  return {
    xiaoquId: "",
    keyword: "",
    phone: "",
    approvalStatus: "",
    isTop: "",
    hasPic: "",
    updatedAtStart: "",
    updatedAtLast: "",
  };
}

const approvalStatusOptions = [
  { value: "通过", label: "已通过" },
  { value: "待审核", label: "待审核" },
  { value: "未通过", label: "已驳回" },
];

const yesNoOptions = [
  { value: "true", label: "是" },
  { value: "false", label: "否" },
];

const onSubmit = () => {
  page.value = 1;
  getTableData();
};

const onReset = () => {
  searchInfo.value = defaultSearchInfo();
  page.value = 1;
  getTableData();
};

// ===== 列表 =====
const page = ref(1);
const total = ref(0);
const pageSize = ref(10);
const tableData = ref([]);

const handleSizeChange = (val) => {
  pageSize.value = val;
  getTableData();
};

const handleCurrentChange = (val) => {
  page.value = val;
  getTableData();
};

// 组装请求参数：空值不下发，避免后端强类型字段（时间、uint）解析失败
const buildQuery = () => {
  const info = searchInfo.value;
  const query = {
    page: page.value,
    pageSize: pageSize.value,
  };
  if (info.xiaoquId) query.xiaoquId = Number(info.xiaoquId);
  if (info.keyword) query.keyword = info.keyword.trim();
  if (info.phone) query.phone = info.phone.trim();
  if (info.approvalStatus) query.approvalStatus = info.approvalStatus;
  if (info.isTop) query.isPromoted = info.isTop;
  if (info.hasPic) query.hasPic = info.hasPic;
  if (info.updatedAtStart) {
    query.updatedAtStart = dayjs(info.updatedAtStart).startOf("day").format();
  }
  if (info.updatedAtLast) {
    // 后端按 [start, end) 区间比较，结束日期取次日 0 点才能覆盖当天
    query.updatedAtLast = dayjs(info.updatedAtLast)
      .add(1, "day")
      .startOf("day")
      .format();
  }
  return query;
};

const getTableData = async () => {
  const table = await getHouseList(buildQuery());
  if (table.code === 0) {
    tableData.value = table.data.list || [];
    total.value = table.data.total;
    page.value = table.data.page;
    pageSize.value = table.data.pageSize;
  }
};

const initPage = async () => {
  getTableData();
};

initPage();

// ===== 单元格展示 =====
const rowImages = (row) => {
  const list = row?.attachments?.house;
  if (!Array.isArray(list)) return [];
  return list.map((item) => item?.url).filter(Boolean);
};

// 最多展示 4 张：超过 4 张时第 4 格显示 +N
const visibleThumbs = (row) => {
  const list = rowImages(row);
  return list.length > 4 ? list.slice(0, 3) : list;
};

const moreCount = (row) => {
  const count = rowImages(row).length;
  return count > 4 ? count - 3 : 0;
};

const approvalTag = (row) => {
  switch (row?.approval_status) {
    case "通过":
      return { label: "已通过", className: "soft-tag--success" };
    case "未通过":
      return { label: "已驳回", className: "soft-tag--info" };
    default:
      return { label: "待审核", className: "soft-tag--danger" };
  }
};

const rentStatusTag = (row) => {
  switch (row?.status) {
    case "已出租":
      return { label: "已出租", className: "soft-tag--success" };
    case "已下架":
      return { label: "已下架", className: "soft-tag--info" };
    default:
      return { label: row?.status || "-", className: "soft-tag--warning" };
  }
};

const lastEditDays = (row) => {
  if (!row?.updated_last_at) return null;
  const target = dayjs(row.updated_last_at);
  if (!target.isValid()) return null;
  return dayjs().startOf("day").diff(target.startOf("day"), "day");
};

const formatTime = (row) => {
  const value = row?.published_at || row?.CreatedAt;
  if (!value) return "-";
  const time = dayjs(value);
  return time.isValid() ? time.format("YYYY-MM-DD HH:mm:ss") : "-";
};

// ===== 批量操作 =====
const selectedRows = ref([]);
const handleSelectionChange = (val) => {
  selectedRows.value = val;
};

const handleBatchPass = async () => {
  if (!selectedRows.value.length) {
    ElMessage.warning("请先勾选需要审核的房源");
    return;
  }
  try {
    await ElMessageBox.confirm(
      `确定通过选中的 ${selectedRows.value.length} 套房源吗?`,
      "提示",
      { confirmButtonText: "确定", cancelButtonText: "取消", type: "warning" }
    );
  } catch {
    return;
  }
  const res = await batchPass({
    ids: selectedRows.value.map((i) => i.ID),
    state: 1,
  });
  if (res.code === 0) {
    ElMessage.success("批量通过成功");
    await getTableData();
  }
};

const handleBatchDown = async () => {
  if (!selectedRows.value.length) {
    ElMessage.warning("请先勾选需要下架的房源");
    return;
  }
  try {
    await ElMessageBox.confirm(
      `确定下架选中的 ${selectedRows.value.length} 套房源吗?`,
      "提示",
      { confirmButtonText: "确定", cancelButtonText: "取消", type: "warning" }
    );
  } catch {
    return;
  }
  const res = await changeHouseState({
    ids: selectedRows.value.map((i) => i.ID),
    state: 2,
  });
  if (res.code === 0) {
    ElMessage.success("批量下架成功");
    await getTableData();
  }
};

// 上下架
const changeState = async (row, status) => {
  const action = status === 1 ? "上架" : "下架";
  try {
    await ElMessageBox.confirm(`确定要${action}吗?`, "提示", {
      confirmButtonText: "确定",
      cancelButtonText: "取消",
      type: "warning",
    });
  } catch {
    return;
  }
  const res = await changeHouseState({ ids: [row.ID], state: status });
  if (res.code === 0) {
    ElMessage.success(`${action}成功`);
    await getTableData();
  }
};

// ===== 小区搜索 =====
const searchXiaoquLoading = ref(false);
const xiaoquOptions = ref([]);
const remoteSearchXiaoqu = async (queryString) => {
  if (queryString) {
    searchXiaoquLoading.value = true;
    const res = await searchXiaoqu(queryString);
    searchXiaoquLoading.value = false;
    xiaoquOptions.value = (res.data.list || []).map((item) => ({
      value: item.ID,
      label: item.name,
    }));
  } else {
    xiaoquOptions.value = [];
  }
};

// ===== 房源详情抽屉 =====
const rules = ref({
  phone: [
    {
      pattern: /^1([38][0-9]|4[014-9]|[59][0-35-9]|6[2567]|7[0-8])\d{8}$/,
      message: "请输入合法手机号",
      trigger: "blur",
    },
  ],
});

const houseFormRef = ref(null);
const houseDetailDialog = ref(false);

const defaultForm = () => ({
  rent_type: "",
  xiaoqu: "",
  xiaoqu_id: "",
  door_no: "",
  house_type: "",
  price: "",
  commission_price: 0,
  feature: [],
  remarks: "",
  fileList: [],
  attachments: {
    house: [],
  },
  phone: "",
  type: [],
  house_id: "",
});
const form = ref(defaultForm());

const handleView = (row) => {
  handeleGetHouseOptions();
  houseDetailDialog.value = true;
  const base = defaultForm();
  for (const key in row) {
    if (key === "feature") {
      base[key] = row[key] ? String(row[key]).split(",") : [];
    } else if (key === "attachments") {
      base["fileList"] = rowImages(row).map((url) => ({ url }));
    } else {
      base[key] = row[key];
    }
  }
  form.value = base;
};

const rentTypeOptions = ref([]);
const houseTypeOptions = ref({});
const featureOptions = ref({});
const handeleGetHouseOptions = async () => {
  const res = await getHouseOptions();
  if (res.code === 0) {
    const data = res.data.houseType || [];
    rentTypeOptions.value = data
      .map((d) => d.name)
      .map((value) => {
        const detail = data.find((d) => d.name === value) || {};
        houseTypeOptions.value[value] = (detail.houseType || []).map((h) => ({
          value: h,
          label: h,
        }));
        featureOptions.value[value] = (detail.feature || []).map((f) => ({
          value: f,
          label: f,
        }));
        return { value, label: value };
      });
  }
};

const closeEditHouseDialog = () => {
  form.value = defaultForm();
  houseFormRef.value?.resetFields();
  houseDetailDialog.value = false;
};
</script>

<style lang="scss">
.gva-table-box .image-slot {
  display: flex;
  justify-content: center;
  align-items: center;
  width: 100%;
  height: 100%;
  background: #e5e5e5;
  font-size: 30px;
}
</style>

<style lang="scss" scoped>
.date-sep {
  margin: 0 8px;
  color: #909399;
}

.batch-bar {
  display: flex;
  align-items: center;
  gap: 12px;
}

/* 房源信息列：缩略图宫格 + 小区/户室 */
.house-info {
  display: flex;
  align-items: center;
  gap: 10px;
  cursor: pointer;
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
  width: 100%;
  height: 100%;
  display: block;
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
  width: 88px;
  height: 88px;
  display: flex;
  align-items: center;
  justify-content: center;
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

/* 平台推广：月租金与返佣 */
.promo {
  font-size: 13px;
  line-height: 1.6;
  color: #f56c6c;
}

/* 状态标签 */
.soft-tag {
  display: inline-block;
  height: 24px;
  padding: 0 8px;
  border-radius: 4px;
  font-size: 13px;
  line-height: 24px;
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
.soft-tag--info {
  background: #f4f4f5;
  color: #606266;
}
.soft-tag--danger {
  background: #f56c6c;
  color: #ffffff;
}
.soft-tag--primary {
  background: #ecf5ff;
  color: #409eff;
}

.text-main {
  color: #303133;
}
.text-secondary {
  color: #606266;
}
.text-placeholder {
  color: #909399;
}
.text-danger {
  color: #f56c6c;
}

.op-button {
  height: 28px;
  padding: 0 12px;
  font-size: 13px;
}
</style>
