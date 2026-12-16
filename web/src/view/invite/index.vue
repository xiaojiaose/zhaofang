<template>
  <div>
    <div class="gva-search-box">
      <el-form :inline="true" :model="searchInfo">
        <el-form-item label="小区名称">
          <el-input v-model="searchInfo.xiaoqu" clearable placeholder="小区名称" style="width: 160px" />
        </el-form-item>
        <el-form-item label="门牌号">
          <el-input v-model="searchInfo.doorNo" clearable placeholder="门牌号" style="width: 140px" />
        </el-form-item>
        <el-form-item label="授权手机号">
          <el-input v-model="searchInfo.authPhone" clearable placeholder="授权手机号" style="width: 150px" />
        </el-form-item>
        <el-form-item label="邀约人手机">
          <el-input v-model="searchInfo.inviterPhone" clearable placeholder="经纪人手机号" style="width: 150px" />
        </el-form-item>
        <el-form-item label="邀约状态">
          <el-select
            v-model="searchInfo.status"
            clearable
            placeholder="请选择邀约状态"
            style="width: 160px"
          >
            <el-option
              v-for="item in statusOptions"
              :key="item.value"
              :label="item.label"
              :value="item.value"
            />
          </el-select>
        </el-form-item>
        <el-form-item label="发出时间">
          <el-date-picker
            v-model="searchInfo.dateRange"
            type="daterange"
            unlink-panels
            range-separator="至"
            start-placeholder="开始日期"
            end-placeholder="结束日期"
            value-format="YYYY-MM-DD"
            style="width: 250px"
          />
        </el-form-item>
        <el-form-item>
          <el-button type="primary" icon="search" @click="handleSearch">查询</el-button>
          <el-button icon="refresh" @click="handleReset">重置</el-button>
        </el-form-item>
      </el-form>
    </div>

    <div class="gva-table-box">
      <el-table v-loading="loading" :data="tableData" row-key="id">
        <el-table-column label="房源信息" min-width="260">
          <template #default="scope">
            <div class="house-info">
              <div class="thumb-grid">
                <template v-if="scope.row.images.length">
                  <div
                    v-for="(url, index) in visibleThumbs(scope.row)"
                    :key="index"
                    class="thumb"
                  >
                    <el-image :src="url" fit="cover" class="thumb__img">
                      <template #error>
                        <div class="thumb__empty">
                          <el-icon><Picture /></el-icon>
                        </div>
                      </template>
                    </el-image>
                  </div>
                  <div v-if="moreCount(scope.row)" class="thumb thumb--more">
                    +{{ moreCount(scope.row) }}
                  </div>
                </template>
                <div v-else class="thumb--placeholder">
                  <el-icon><Picture /></el-icon>
                </div>
              </div>
              <div class="house-info__text">
                <div class="house-info__xiaoqu">{{ scope.row.xiaoqu || '—' }}</div>
                <div
                  class="house-info__door"
                  :title="scope.row.inviteNo ? `邀约编号：${scope.row.inviteNo}` : ''"
                >
                  {{ scope.row.doorNo || '—' }}<span v-if="scope.row.code"> · {{ scope.row.code }}</span>
                </div>
              </div>
            </div>
          </template>
        </el-table-column>

        <el-table-column label="出租类型" min-width="110">
          <template #default="scope">{{ scope.row.rentTypeText || '—' }}</template>
        </el-table-column>

        <el-table-column label="房东" min-width="100">
          <template #default="scope">{{ scope.row.landlord || '—' }}</template>
        </el-table-column>

        <el-table-column label="授权手机号" min-width="130">
          <template #default="scope">{{ scope.row.authPhone || '—' }}</template>
        </el-table-column>

        <el-table-column label="邀约人" min-width="100">
          <template #default="scope">{{ scope.row.inviter || '—' }}</template>
        </el-table-column>

        <el-table-column label="邀约人手机" min-width="130">
          <template #default="scope">{{ scope.row.inviterPhone || '—' }}</template>
        </el-table-column>

        <el-table-column label="邀约状态" min-width="110">
          <template #default="scope">
            <el-tooltip
              v-if="scope.row.failReason"
              :content="scope.row.failReason"
              placement="top"
            >
              <el-tag :type="statusInfo(scope.row.status).type" size="small">
                {{ statusInfo(scope.row.status).text }}
              </el-tag>
            </el-tooltip>
            <el-tag v-else :type="statusInfo(scope.row.status).type" size="small">
              {{ statusInfo(scope.row.status).text }}
            </el-tag>
          </template>
        </el-table-column>

        <el-table-column label="发出时间" min-width="160">
          <template #default="scope">{{ formatTime(scope.row.sentAt) }}</template>
        </el-table-column>

        <el-table-column label="授权时间" min-width="160">
          <template #default="scope">{{ formatTime(scope.row.authorizedAt) }}</template>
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
  </div>
</template>

<script setup>
import { ref, computed } from 'vue'
import dayjs from 'dayjs'
import { Picture } from '@element-plus/icons-vue'
import { getInviteList } from '@/api/invite'

defineOptions({
  name: 'InviteList'
})

// 后端 key 命名不完全统一（ID / CreatedAt 为首字母大写），取值时忽略大小写与下划线/连字符
const normalizeKey = (key) => String(key).replace(/[_\-\s]/g, '').toLowerCase()

const pick = (obj, keys, fallback = '') => {
  if (!obj) return fallback
  const map = {}
  Object.keys(obj).forEach((key) => {
    map[normalizeKey(key)] = obj[key]
  })
  for (const key of keys) {
    const val = map[normalizeKey(key)]
    if (val !== undefined && val !== null && val !== '') return val
  }
  return fallback
}

const formatTime = (val) => {
  if (!val) return '—'
  if (typeof val === 'number') {
    return dayjs(val < 1e12 ? val * 1000 : val).format('YYYY-MM-DD HH:mm:ss')
  }
  const parsed = dayjs(val)
  return parsed.isValid() ? parsed.format('YYYY-MM-DD HH:mm:ss') : val
}

// 邀约状态：后端真实枚举 pending_owner_auth / authorized / expired / failed / cancelled
const STATUS_MAP = {
  pending_owner_auth: { text: '待业主授权', type: 'warning' },
  pending: { text: '待业主授权', type: 'warning' },
  waiting: { text: '待业主授权', type: 'warning' },
  to_be_authorized: { text: '待业主授权', type: 'warning' },
  authorized: { text: '已授权上架', type: 'success' },
  approve: { text: '已授权上架', type: 'success' },
  approved: { text: '已授权上架', type: 'success' },
  published: { text: '已授权上架', type: 'success' },
  success: { text: '已授权上架', type: 'success' },
  expired: { text: '已过期', type: 'info' },
  timeout: { text: '已过期', type: 'info' },
  failed: { text: '授权失败', type: 'danger' },
  fail: { text: '授权失败', type: 'danger' },
  conflict: { text: '授权失败', type: 'danger' },
  cancelled: { text: '已取消', type: 'info' },
  canceled: { text: '已取消', type: 'info' }
}

const statusInfo = (status) => {
  const key = String(status || '').toLowerCase()
  if (STATUS_MAP[key]) return STATUS_MAP[key]
  if (!key) return { text: '—', type: 'info' }
  let type = 'info'
  if (key.includes('授权上架') || key.includes('成功')) type = 'success'
  else if (key.includes('待')) type = 'warning'
  else if (key.includes('失败')) type = 'danger'
  return { text: String(status), type }
}

// 列表返回的 summary：pendingAuth / authorized / expired / failed / cancelled
const summary = ref({})
const SUMMARY_KEYS = {
  pending_owner_auth: 'pendingAuth',
  authorized: 'authorized',
  expired: 'expired',
  failed: 'failed',
  cancelled: 'cancelled'
}

const statusBaseOptions = [
  { value: 'pending_owner_auth', label: '待业主授权' },
  { value: 'authorized', label: '已授权上架' },
  { value: 'expired', label: '已过期' },
  { value: 'failed', label: '授权失败' },
  { value: 'cancelled', label: '已取消' }
]

const statusOptions = computed(() =>
  statusBaseOptions.map((item) => {
    return { ...item, label: item.label }
  })
)

// 兼容后端直接返回 images / imageUrls 的三种形态：数组、JSON 字符串、逗号串
const toList = (raw) => {
  if (!raw) return []
  if (Array.isArray(raw)) return raw
  const text = String(raw).trim()
  if (!text) return []
  if (text.startsWith('[')) {
    try {
      const parsed = JSON.parse(text)
      if (Array.isArray(parsed)) return parsed
    } catch {
      // 非 JSON，按逗号串处理
    }
  }
  return text.split(',')
}

// 房源图片：优先 attachments.house[].url（与房东直租页一致），其次 images / imageUrls / cover
const pickImages = (item = {}) => {
  const urls = []
  const attachments = item.attachments || item.Attachments
  const house = attachments?.house || attachments?.House
  if (Array.isArray(house)) {
    house.forEach((att) => {
      const url = att?.url || att?.Url
      if (url) urls.push(url)
    })
  }
  if (!urls.length) {
    for (const key of ['images', 'imageUrls', 'imageList', 'houseImages', 'pics']) {
      const list = toList(item[key])
        .map((it) => (typeof it === 'string' ? it : it?.url || it?.Url || ''))
        .filter(Boolean)
      if (list.length) {
        urls.push(...list)
        break
      }
    }
  }
  if (!urls.length) {
    const cover = item.cover || item.coverImg || item.coverUrl
    if (cover) urls.push(cover)
  }
  return urls
}

// 宫格最多 4 格：图片超过 4 张时展示前 3 张 + 第 4 格「+N」
const visibleThumbs = (row) => {
  const list = row.images || []
  return list.length > 4 ? list.slice(0, 3) : list
}

const moreCount = (row) => {
  const count = (row.images || []).length
  return count > 4 ? count - 3 : 0
}

// 楼层：数字补「层」，已是「2层」文案则原文返回
const floorText = (val) => {
  if (val === undefined || val === null || val === '') return ''
  const text = String(val).trim()
  if (!text) return ''
  if (text.includes('层')) return text
  return /^\d+$/.test(text) ? `${text}层` : text
}

// 出租类型列：出租方式 + 楼层，如「整租 2层」
const rentTypeText = (rentType, floor) => {
  return [rentType, floorText(floor)].filter(Boolean).join(' ')
}

// 邀约人姓名与手机号由 /house/invite/admin/list 直接返回（inviterName / inviterPhone），
// 不再调 /user/getSaler 反查经纪人。

// /house/invite/admin/list 确认返回字段：
// ID / CreatedAt / UpdatedAt / inviteNo / resourceId / inviteGroupId / inviterUserId /
// agentPromiseAt / landlordUserId / status / failReason / expiresAt / authorizedAt /
// commissionEnabled / commissionAmount / promiseSnapshot /
// xiaoqu / doorNo / rentType / landlordName / authorizedPhone / inviterName / inviterPhone
const normalizeRow = (item = {}) => {
  const inviterUserId = Number(pick(item, ['inviterUserId'], 0)) || 0
  const landlordUserId = Number(pick(item, ['landlordUserId'], 0)) || 0
  const resourceId = Number(pick(item, ['resourceId'], 0)) || 0
  const rentType = pick(item, ['rentType'], '')
  const floor = pick(
    item,
    ['floor', 'floorNo', 'floorText', 'floorLevel', 'floorDesc', 'houseType'],
    ''
  )

  return {
    id: pick(item, ['ID'], ''),
    inviteNo: pick(item, ['inviteNo'], ''),
    inviteGroupId: pick(item, ['inviteGroupId'], ''),
    resourceId,
    images: pickImages(item),
    xiaoqu: pick(item, ['xiaoqu'], ''),
    doorNo: pick(item, ['doorNo'], ''),
    // 房源编号（列表当前未返回，返回后自动拼在门牌号后面）
    code: pick(item, ['houseCode', 'code', 'resourceCode'], ''),
    rentType,
    floor,
    rentTypeText: rentTypeText(rentType, floor),
    // 房东未实名（landlordName 为空）时直接显示「—」，不拼 ID 兜底
    landlord: pick(item, ['landlordName'], ''),
    authPhone: pick(item, ['authorizedPhone'], ''),
    // 邀约人：后端直出 inviterName / inviterPhone，取不到时用 ID 兜底姓名
    inviter:
      pick(item, ['inviterName'], '') ||
      (inviterUserId ? `经纪人#${inviterUserId}` : ''),
    inviterPhone: pick(item, ['inviterPhone'], ''),
    inviterUserId,
    landlordUserId,
    status: pick(item, ['status'], ''),
    failReason: pick(item, ['failReason'], ''),
    // 发放时间取 CreatedAt（后端未单独返回 createdAt）
    sentAt: pick(item, ['CreatedAt'], ''),
    agentPromiseAt: pick(item, ['agentPromiseAt'], ''),
    authorizedAt: pick(item, ['authorizedAt'], ''),
    expiresAt: pick(item, ['expiresAt'], ''),
    promiseSnapshot: pick(item, ['promiseSnapshot'], '')
  }
}

const loading = ref(false)
const tableData = ref([])
// 接口原始行：筛选项变化时本地重算，避免重复请求列表
const rawList = ref([])
const page = ref(1)
const pageSize = ref(10)
const total = ref(0)

const rebuildTable = () => {
  tableData.value = applyLocalFilter(rawList.value.map(normalizeRow))
}

const defaultSearchInfo = () => ({
  xiaoqu: '',
  doorNo: '',
  authPhone: '',
  ownerPhone: '',
  inviterPhone: '',
  status: '',
  dateRange: []
})
const searchInfo = ref(defaultSearchInfo())

const keyword = (val) => String(val || '').trim().toLowerCase()

// 接口只声明了 status / inviterUserId / resourceId / start / end，
// 文本条件先按当前页兜底过滤，避免出现「筛了没反应」
const applyLocalFilter = (rows) => {
  const { xiaoqu, doorNo, authPhone, ownerPhone, inviterPhone } = searchInfo.value
  const conditions = [
    [xiaoqu, (row) => row.xiaoqu],
    [doorNo, (row) => row.doorNo],
    [authPhone, (row) => row.authPhone],
    [ownerPhone, (row) => row.authPhone],
    [inviterPhone, (row) => row.inviterPhone]
  ].filter(([val]) => keyword(val))

  if (!conditions.length) return rows
  return rows.filter((row) =>
    conditions.every(([val, getter]) =>
      keyword(getter(row)).includes(keyword(val))
    )
  )
}

const getList = async () => {
  loading.value = true
  try {
    const [start, end] = searchInfo.value.dateRange || []
    const res = await getInviteList({
      page: page.value,
      pageSize: pageSize.value,
      status: searchInfo.value.status || undefined,
      start: start || undefined,
      end: end || undefined,
      // 以下条件接口文档未列出，先照常带上，后端忽略时由本地兜底过滤
      xiaoqu: searchInfo.value.xiaoqu || undefined,
      doorNo: searchInfo.value.doorNo || undefined,
      authPhone: searchInfo.value.authPhone || undefined,
      ownerPhone: searchInfo.value.ownerPhone || undefined,
      inviterPhone: searchInfo.value.inviterPhone || undefined
    })
    if (res.code === 0) {
      const data = res.data || {}
      rawList.value = data.list || data.items || data.rows || []
      rebuildTable()
      total.value = Number(data.total) || rawList.value.length
      summary.value = data.summary || data.counts || {}
    }
  } finally {
    loading.value = false
  }
}

const handleSearch = () => {
  page.value = 1
  getList()
}

const handleReset = () => {
  searchInfo.value = defaultSearchInfo()
  page.value = 1
  getList()
}

const handleSizeChange = (val) => {
  pageSize.value = val
  page.value = 1
  getList()
}

const handleCurrentChange = (val) => {
  page.value = val
  getList()
}

getList()
</script>

<style lang="scss" scoped>
/* 房源信息列：缩略图宫格 + 小区/户室（与房东直租页保持一致） */
.house-info {
  display: flex;
  align-items: center;
  gap: 10px;
}

.thumb-grid {
  display: grid;
  grid-template-columns: repeat(2, 44px);
  grid-auto-rows: 30px;
  gap: 4px;
  flex-shrink: 0;
}

.thumb {
  width: 44px;
  height: 30px;
  border-radius: 3px;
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
  font-size: 12px;
}

.thumb--more {
  display: flex;
  align-items: center;
  justify-content: center;
  background: #5a574d;
  color: #fff;
  font-size: 13px;
  font-weight: 600;
}

.thumb--placeholder {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 92px;
  height: 64px;
  border: 1px dashed #dcdfe6;
  border-radius: 3px;
  color: #c0c4cc;
  font-size: 18px;
}

.house-info__text {
  min-width: 0;
}

.house-info__xiaoqu {
  font-size: 14px;
  color: #303133;
  line-height: 1.45;
  word-break: break-all;
}

.house-info__door {
  margin-top: 3px;
  font-size: 13px;
  color: #909399;
  line-height: 1.45;
}
</style>
