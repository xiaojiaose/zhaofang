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
        <el-form-item label="业主授权手机号">
          <el-input v-model="searchInfo.ownerPhone" clearable placeholder="业主授权手机号" style="width: 160px" />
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
        <el-form-item label="发放时间">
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
            <div class="house-cell">
              <div class="house-cover">
                <el-image
                  v-if="scope.row.cover"
                  :src="scope.row.cover"
                  fit="cover"
                  class="cover-img"
                >
                  <template #error>
                    <div class="cover-empty">
                      <el-icon><Picture /></el-icon>
                    </div>
                  </template>
                </el-image>
                <div v-else class="cover-empty">
                  <el-icon><Picture /></el-icon>
                </div>
                <span v-if="scope.row.images.length > 1" class="cover-more">
                  +{{ scope.row.images.length - 1 }}
                </span>
              </div>
              <div class="house-info">
                <div class="house-xiaoqu">{{ scope.row.xiaoqu || '—' }}</div>
                <div class="house-no" :title="scope.row.inviteNo">
                  {{ scope.row.doorNo || '—' }}
                  <span v-if="scope.row.code"> · {{ scope.row.code }}</span>
                </div>
              </div>
            </div>
          </template>
        </el-table-column>

        <el-table-column label="出租类型" min-width="110">
          <template #default="scope">{{ scope.row.rentType || '—' }}</template>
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

        <el-table-column label="发放时间" min-width="160">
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
import { getSaler } from '@/api/user'

defineOptions({
  name: 'InviteList'
})

// 后端字段命名不完全统一，取值时忽略大小写与下划线/连字符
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

const toList = (raw) => {
  if (!raw) return []
  if (Array.isArray(raw)) return raw.filter(Boolean).map(String)
  const text = String(raw).trim()
  if (!text) return []
  if (text.startsWith('[')) {
    try {
      const parsed = JSON.parse(text)
      if (Array.isArray(parsed)) return parsed.filter(Boolean).map(String)
    } catch {
      // 非 JSON，按逗号串处理
    }
  }
  return text
    .split(',')
    .map((item) => item.trim())
    .filter(Boolean)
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

const countOf = (status) => {
  const map = summary.value || {}
  const target = SUMMARY_KEYS[status]
  if (!target) return null
  const hit = Object.keys(map).find((key) => normalizeKey(key) === normalizeKey(target))
  if (hit === undefined) return null
  return Number(map[hit]) || 0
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
    const num = countOf(item.value)
    return { ...item, label: num === null ? item.label : `${item.label}（${num}）` }
  })
)

// 列表只返回 inviterUserId，用经纪人列表补姓名与手机号；取不到就留空
const userMap = ref({})
const SALER_PAGE_SIZE = 100

const loadSalerMap = async () => {
  const map = {}
  try {
    for (let current = 1; current <= 5; current++) {
      const res = await getSaler({ page: current, pageSize: SALER_PAGE_SIZE, phone: '' })
      const list = res?.data?.list || []
      list.forEach((user) => {
        const id = Number(pick(user, ['id'], 0))
        if (!id) return
        map[id] = {
          name: pick(user, ['nickName', 'nickname', 'userName', 'phone'], ''),
          phone: pick(user, ['phone', 'mobile'], '')
        }
      })
      if (list.length < SALER_PAGE_SIZE) break
    }
  } catch {
    // 无权限或接口异常时降级：邀约人姓名/手机留空
  }
  userMap.value = map
}

const normalizeRow = (item = {}) => {
  const images = toList(pick(item, ['images', 'imageList', 'houseImages', 'pics'], []))
  const cover =
    images[0] ||
    pick(item, ['cover', 'coverImg', 'headerImg', 'firstImage', 'image'], '')
  const inviterUserId = Number(pick(item, ['inviterUserId'], 0)) || 0
  const inviter = userMap.value[inviterUserId] || {}
  const resourceId = Number(pick(item, ['resourceId'], 0)) || 0

  return {
    id: pick(item, ['ID', 'id'], ''),
    inviteNo: pick(item, ['inviteNo'], ''),
    images: images.length ? images : cover ? [cover] : [],
    cover,
    // 以下房源字段列表接口暂未返回，取到才展示，否则显示 —
    xiaoqu: pick(item, ['xiaoquName', 'xiaoqu', 'communityName', 'village', 'houseName'], ''),
    doorNo: pick(item, ['doorNo', 'houseNo', 'roomNo', 'address'], ''),
    code: pick(item, ['houseCode', 'code', 'resourceCode', 'serialNo'], ''),
    rentType: pick(item, ['rentTypeText', 'rentType', 'houseType', 'layout', 'typeText'], ''),
    landlord: pick(item, ['landlordName', 'landlord', 'ownerName', 'hostName'], ''),
    authPhone: pick(
      item,
      ['authPhone', 'authorizedPhone', 'landlordPhone', 'ownerPhone', 'ownerMobile'],
      ''
    ),
    // 邀约人：优先真实姓名字段，其次用经纪人列表映射
    inviter: pick(item, ['inviterName', 'inviter', 'salerName', 'agentName'], '') || inviter.name || '',
    inviterPhone:
      pick(item, ['inviterPhone', 'salerPhone', 'agentPhone', 'inviterMobile'], '') ||
      inviter.phone ||
      '',
    status: pick(item, ['status', 'inviteStatus', 'state'], ''),
    failReason: pick(item, ['failReason'], ''),
    sentAt: pick(item, ['createdAt', 'sentAt', 'dispatchedAt', 'sendTime'], ''),
    authorizedAt: pick(item, ['authorizedAt', 'authorizeTime', 'authTime', 'publishedAt'], ''),
    resourceId
  }
}

const loading = ref(false)
const tableData = ref([])
const rawRows = ref([])
const page = ref(1)
const pageSize = ref(10)
const total = ref(0)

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
      const list = data.list || data.items || data.rows || []
      rawRows.value = list.map(normalizeRow)
      tableData.value = applyLocalFilter(rawRows.value)
      total.value = Number(data.total) || list.length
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

// 先取经纪人映射，再拉列表，保证邀约人姓名/手机号首屏可见
const initPage = async () => {
  await loadSalerMap()
  getList()
}

initPage()
</script>

<style lang="scss" scoped>
.house-cell {
  display: flex;
  align-items: center;
  gap: 10px;
}

.house-cover {
  position: relative;
  width: 58px;
  height: 42px;
  flex: 0 0 58px;
  border-radius: 4px;
  overflow: hidden;
  background: #f2f3f5;
}

.cover-img {
  width: 100%;
  height: 100%;
  display: block;
}

.cover-empty {
  width: 100%;
  height: 100%;
  display: flex;
  align-items: center;
  justify-content: center;
  color: #c0c4cc;
  font-size: 16px;
}

.cover-more {
  position: absolute;
  right: 2px;
  bottom: 2px;
  padding: 0 4px;
  font-size: 10px;
  line-height: 14px;
  color: #fff;
  background: rgba(0, 0, 0, 0.55);
  border-radius: 3px;
}

.house-info {
  min-width: 0;
}

.house-xiaoqu {
  font-size: 13px;
  color: #303133;
  line-height: 20px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.house-no {
  font-size: 12px;
  color: #909399;
  line-height: 18px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
</style>
