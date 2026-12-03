<template>
  <div>
    <div class="gva-search-box">
      <el-form :inline="true" :model="searchInfo">
        <el-form-item label="手机号">
          <el-input
            v-model="searchInfo.phone"
            clearable
            placeholder="手机号"
            style="width: 200px"
          />
        </el-form-item>
        <el-form-item label="状态">
          <el-select
            v-model="searchInfo.status"
            clearable
            placeholder="请选择状态"
            style="width: 160px"
          >
            <el-option label="有效" value="有效" />
            <el-option label="到期" value="到期" />
            <el-option label="已停用" value="已停用" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" @click="handleSearch">查询</el-button>
          <el-button @click="handleReset">重置</el-button>
        </el-form-item>
      </el-form>
    </div>

    <div class="gva-table-box">
      <div class="table-actions">
        <el-button type="primary" @click="handleAdd">
          <el-icon><Plus /></el-icon>
          添加会员
        </el-button>
      </div>

      <el-table v-loading="loading" :data="tableData" border stripe>
        <el-table-column prop="name" label="经纪人姓名" min-width="110" />
        <el-table-column prop="phone" label="手机号" min-width="140" />
        <el-table-column prop="level" label="等级" min-width="110" />
        <el-table-column prop="benefits" label="权益" min-width="260" />
        <el-table-column prop="startDate" label="开始日期" min-width="120" />
        <el-table-column prop="endDate" label="到期日" min-width="120" />
        <el-table-column label="剩余" min-width="140">
          <template #default="scope">
            <template v-if="scope.row.memberType === 'package'">
              <span
                class="remain-text"
                :class="scope.row.remainingCount > 0 ? 'is-ok' : 'is-over'"
              >
                {{ scope.row.remainingCount > 0 ? `剩 ${scope.row.remainingCount} 套` : '已用完' }}
              </span>
            </template>
            <template v-else-if="scope.row.daysLeft > 0">
              <div
                class="remain-text"
                :class="scope.row.daysLeft <= 7 ? 'is-warning' : 'is-ok'"
              >
                {{ scope.row.daysLeft }} 天
              </div>
              <div class="remain-bar">
                <div
                  class="remain-bar-inner"
                  :class="scope.row.daysLeft <= 7 ? 'is-warning' : 'is-ok'"
                  :style="{ width: getPercent(scope.row) + '%' }"
                />
              </div>
            </template>
            <template v-else>
              <span class="remain-text is-over">已到期</span>
              <div class="remain-bar">
                <div class="remain-bar-inner is-over" style="width: 0" />
              </div>
            </template>
          </template>
        </el-table-column>
        <el-table-column label="本次收款" min-width="110">
          <template #default="scope">
            ¥{{ Number(scope.row.amount).toFixed(1) }}
          </template>
        </el-table-column>
        <el-table-column label="状态" min-width="100">
          <template #default="scope">
            <el-tag :type="statusTagType(scope.row.status)" size="small">
              {{ scope.row.status }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="操作" min-width="100" fixed="right">
          <template #default="scope">
            <el-button
              link
              type="primary"
              :disabled="scope.row.status === '已停用'"
              @click="handleDisable(scope.row)"
            >
              {{ scope.row.status === '已停用' ? '已停用' : '停用' }}
            </el-button>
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
      v-model="addDialog"
      title="添加会员"
      size="520px"
      :close-on-click-modal="false"
      destroy-on-close
    >
      <div class="add-form">
        <div class="field">
          <div class="field-label">手机号</div>
          <el-input
            v-model="addForm.phone"
            placeholder="输入经纪人手机号，自动带出姓名"
            @input="onPhoneInput"
          />
          <div class="field-hint">输入后自动匹配经纪人档案</div>
        </div>

        <div class="field">
          <div class="field-label">经纪人姓名</div>
          <el-input v-model="addForm.name" placeholder="—" readonly />
        </div>

        <div class="field">
          <div class="field-label">会员等级</div>
          <div class="level-buttons">
            <el-button
              v-for="item in levelOptions"
              :key="item.value"
              :class="{ 'is-active': addForm.level === item.value }"
              @click="applyLevel(item.value)"
            >
              {{ item.label }}
            </el-button>
          </div>
        </div>

        <div class="field">
          <div class="field-label">
            等级权益
            <span class="field-label-sub">按等级带出，可改</span>
          </div>
          <div class="benefits-box">
            <div v-for="row in benefitRows" :key="row.key" class="benefit-row">
              <span class="benefit-label">{{ row.label }}</span>
              <div class="benefit-input">
                <el-input-number
                  v-model="addForm[row.key]"
                  :min="0"
                  :controls="false"
                  style="width: 90px"
                />
                <span class="unit">{{ row.unit }}</span>
              </div>
            </div>
          </div>
          <div class="field-hint">{{ benefitSummary }}</div>
        </div>

        <div class="field">
          <div class="field-label">开通时长</div>
          <div class="duration-row">
            <el-input-number
              v-model="addForm.days"
              :min="1"
              :controls="false"
              style="width: 96px"
            />
            <span class="unit">天</span>
            <el-button
              v-for="d in durationOptions"
              :key="d"
              size="small"
              :class="{ 'is-active': addForm.days === d }"
              @click="addForm.days = d"
            >
              {{ d }}
            </el-button>
          </div>
          <div class="field-hint">可按需输入任意天数，特殊照顾直接填 40 / 45 / 50</div>
        </div>

        <div class="dual-col">
          <div class="field">
            <div class="field-label">收款金额</div>
            <el-input-number
              v-model="addForm.amount"
              :min="0"
              :precision="1"
              :controls="false"
              style="width: 100%"
            />
            <div class="field-hint">元 · 微信线下收</div>
          </div>
          <div class="field">
            <div class="field-label">收款日期</div>
            <el-date-picker
              v-model="addForm.payDate"
              type="date"
              value-format="YYYY-MM-DD"
              placeholder="默认今天"
              style="width: 100%"
            />
            <div class="field-hint">默认今天</div>
          </div>
        </div>

        <div class="field">
          <div class="summary-box">
            <div class="summary-row">
              <span class="summary-label">开始日期</span>
              <el-date-picker
                v-model="addForm.startDate"
                type="date"
                value-format="YYYY-MM-DD"
                placeholder="开始日期"
                size="small"
                style="width: 160px"
              />
            </div>
            <div class="summary-row">
              <span class="summary-label">到期日</span>
              <span class="summary-value">{{ addEndDate || '—' }}</span>
            </div>
          </div>
          <div class="field-hint">开始日期可以改，到期日按开始日期 + 开通天数自动算</div>
        </div>

        <div class="field">
          <div class="field-label">
            备注
            <span class="field-label-sub">选填</span>
          </div>
          <el-input
            v-model="addForm.remark"
            type="textarea"
            :rows="2"
            placeholder="例：微信转账，截图已存档"
          />
        </div>

        <div class="drawer-footer">
          <el-button @click="addDialog = false">取消</el-button>
          <el-button type="primary" @click="submitAdd">添加</el-button>
        </div>
      </div>
    </el-drawer>
  </div>
</template>

<script setup>
import { ref, computed } from 'vue'
import dayjs from 'dayjs'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Plus } from '@element-plus/icons-vue'
import {
  getMemberList,
  createMember,
  disableMember,
  matchMemberAgent,
  getMembershipProducts
} from '@/api/member'

defineOptions({ name: 'Member' })

// 取值忽略大小写与下划线/连字符：ID / planName / plan_name 都能命中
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

// 注册会员是免费自动发放的，不在“添加会员”里出售
const isFreeProduct = (product = {}) =>
  String(product.code || '').toLowerCase() === 'free' ||
  String(product.name || '').includes('注册会员')

// 登记收款时后端要求传商品类型（paymentRegisterRequest.ProductType）
// 前端内部用 plan / package 区分，提交时映射成后端枚举
const PRODUCT_TYPES = { plan: 'plans', package: 'packages' }

// 兜底商品：真实配置拉不到时仍可登记（code 与后端 product/list 保持一致）
const FALLBACK_PRODUCTS = [
  {
    code: 'basic',
    name: '初级会员',
    productType: 'plan',
    price: 1980,
    durationDays: 30,
    rentContactQuota: 10,
    publishQuota: 20,
    promotionQuota: 2
  },
  {
    code: 'premium',
    name: '高级会员',
    productType: 'plan',
    price: 5980,
    durationDays: 30,
    rentContactQuota: 25,
    publishQuota: 80,
    promotionQuota: 8
  },
  {
    code: 'publish_pack_10',
    name: '录房包·10套',
    productType: 'package',
    packageType: 'publish',
    entitlementType: 'publish_slot',
    price: 1000,
    durationDays: 30,
    quantity: 10
  },
  {
    code: 'landlord_contact_5',
    name: '直租查看包·5次',
    productType: 'package',
    packageType: 'contact',
    entitlementType: 'landlord_contact',
    price: 1000,
    durationDays: 30,
    quantity: 5
  }
]

const products = ref([...FALLBACK_PRODUCTS])

const durationOptions = [30, 90, 180, 365]

const genIdempotencyKey = () =>
  `member-${Date.now()}-${Math.random().toString(36).slice(2, 10)}`


const searchInfo = ref({ phone: '', status: '' })
const tableData = ref([])
const loading = ref(false)
const page = ref(1)
const pageSize = ref(10)
const total = ref(0)

const addDialog = ref(false)
const addForm = ref({})

const levelOptions = computed(() =>
  products.value
    .filter((item) => !isFreeProduct(item))
    .map((item) => ({ value: item.code, label: item.name }))
)

const currentProduct = computed(() =>
  products.value.find((item) => item.code === addForm.value.level)
)

// 权益包按 packageType 决定发放哪种权益（publish / contact）
const isContactPackage = (product) =>
  product?.productType === 'package' &&
  (product.packageType === 'contact' ||
    String(product.entitlementType || '').includes('contact'))

const benefitRows = computed(() => {
  const product = currentProduct.value
  if (!product) return []
  if (product.productType === 'package') {
    const isContact = isContactPackage(product)
    return [
      {
        key: isContact ? 'directRent' : 'entry',
        label: isContact ? '查看房东直租' : '可录入房源',
        unit: isContact ? '次' : '套'
      }
    ]
  }
  return [
    { key: 'directRent', label: '查看房东直租', unit: '次' },
    { key: 'entry', label: '可录入房源', unit: '套' },
    { key: 'promotion', label: '房源推广', unit: '套' }
  ]
})

const benefitSummary = computed(() => {
  const f = addForm.value
  const parts = []
  if (f.directRent) parts.push(`直租 ${f.directRent} 次`)
  if (f.entry) parts.push(`录入 ${f.entry} 套`)
  if (f.promotion) parts.push(`推广 ${f.promotion} 套`)
  return `${currentProduct.value?.name || ''}：${parts.join(' · ')}`
})

const addEndDate = computed(() => {
  const { startDate, days } = addForm.value
  if (!startDate || !days) return ''
  return dayjs(startDate).add(Number(days), 'day').format('YYYY-MM-DD')
})

// 后端商品结构（membership.MembershipLevelPackage / MembershipBenefitPackage）
const normalizeProduct = (item = {}, productType) => {
  const packageType = String(pick(item, ['packageType', 'package_type'], '')).toLowerCase()
  return {
    code: pick(item, ['code'], ''),
    name: pick(item, ['name', 'title'], ''),
    productType: productType || (packageType ? 'package' : 'plan'),
    packageType,
    entitlementType: String(pick(item, ['entitlementType'], '')).toLowerCase(),
    price: Number(pick(item, ['price'], 0)) || 0,
    durationDays: Number(pick(item, ['durationDays'], 0)) || 0,
    rentContactQuota: Number(pick(item, ['rentContactQuota'], 0)) || 0,
    publishQuota: Number(pick(item, ['publishQuota'], 0)) || 0,
    promotionQuota: Number(pick(item, ['promotionQuota'], 0)) || 0,
    quantity: Number(pick(item, ['quantity'], 0)) || 0,
    enabled: pick(item, ['enabled'], true) !== false,
    sort: Number(pick(item, ['sort'], 0)) || 0
  }
}

// 拉真实商品配置，保证 ProductCode 与后端一致
const loadProducts = async () => {
  try {
    const res = await getMembershipProducts()
    if (res.code !== 0) return
    const data = res.data || {}

    let planItems = []
    let packageItems = []
    if (Array.isArray(data)) {
      const all = data.map((item) => normalizeProduct(item))
      planItems = all.filter((item) => item.productType === 'plan')
      packageItems = all.filter((item) => item.productType === 'package')
    } else {
      planItems = (data.plans || data.levels || data.planList || []).map((item) =>
        normalizeProduct(item, 'plan')
      )
      packageItems = (data.packages || data.benefitPackages || data.packageList || []).map((item) =>
        normalizeProduct(item, 'package')
      )
      // 后端只给一个混合 list 时，按 packageType 自行分组
      if (!planItems.length && !packageItems.length && Array.isArray(data.list)) {
        const all = data.list.map((item) => normalizeProduct(item))
        planItems = all.filter((item) => item.productType === 'plan')
        packageItems = all.filter((item) => item.productType === 'package')
      }
    }

    const bySort = (a, b) => a.sort - b.sort
    const list = [
      ...planItems.filter((item) => item.code && item.name && item.enabled).sort(bySort),
      ...packageItems.filter((item) => item.code && item.name && item.enabled).sort(bySort)
    ].filter((item) => !isFreeProduct(item))
    if (list.length) products.value = list
  } catch {
    // 拉不到就沿用兜底商品
  }
}

// 套餐 code → 中文等级，后端返回 code 时兜底展示
const LEVEL_LABELS = {
  basic: '初级会员',
  premium: '高级会员',
  publish_pack_10: '录房包',
  landlord_contact_5: '直租查看包',
  free: '注册会员'
}

const BENEFIT_LABELS = {
  rentContactQuota: '直租',
  rentContact: '直租',
  contactViewQuota: '直租',
  publishQuota: '录入',
  publish: '录入',
  promotionQuota: '推广',
  promotion: '推广'
}

// 状态筛选值 → 后端枚举
const STATUS_QUERY = {
  有效: 'valid',
  到期: 'expired',
  已停用: 'cancelled'
}

// 权益：后端可能返回对象（{rentContact:25,...}）或数组（[{type,quota,used}]）
const formatBenefits = (item) => {
  const raw = pick(item, ['entitlements', 'quotas', 'benefits', 'entitlementSummary'], null)
  if (!raw) return ''
  const parts = []
  if (Array.isArray(raw)) {
    raw.forEach((entry) => {
      const key = pick(entry, ['type', 'entitlementType', 'key'], '')
      const label = BENEFIT_LABELS[key] || pick(entry, ['name', 'label'], '')
      const quota = pick(entry, ['quota', 'quantity', 'total', 'amount'], '')
      const used = pick(entry, ['used', 'usedQuantity'], '')
      if (label && quota !== '') {
        parts.push(`${label} ${used !== '' ? `${used}/` : ''}${quota}`)
      }
    })
  } else if (typeof raw === 'object') {
    Object.keys(raw).forEach((key) => {
      const label = BENEFIT_LABELS[key]
      const val = raw[key]
      if (label && val !== null && val !== undefined && val !== '') parts.push(`${label} ${val}`)
    })
  }
  return parts.join(' · ')
}

// 收款记录 → 原型表格行
const normalizeMember = (item = {}) => {
  const planCode = pick(item, ['planCode', 'packageCode', 'productCode', 'code'], '')
  const levelName = pick(item, ['planName', 'packageName', 'levelName', 'productName', 'level'], '')
  const level = levelName || LEVEL_LABELS[planCode] || planCode || '—'

  const startRaw = pick(item, ['startDate', 'startAt', 'validFrom', 'beginDate', 'startTime'], '')
  const endRaw = pick(
    item,
    ['endDate', 'endAt', 'validTo', 'expireAt', 'expiresAt', 'expiredAt'],
    ''
  )
  const start = startRaw ? dayjs(startRaw) : null
  const end = endRaw ? dayjs(endRaw) : null
  const totalDays = start && end && end.isAfter(start) ? end.diff(start, 'day') : 0
  const daysLeft = end ? Math.max(0, end.endOf('day').diff(dayjs(), 'day')) : 0

  // 独立权益包（录房包/直租查看包）按剩余套数展示，会员按剩余天数展示
  const isPackage =
    !!pick(item, ['packageCode', 'packageId'], '') || level === '录房包' || level === '直租查看包'
  const remainingCount =
    Number(pick(item, ['remainingCount', 'remainQuantity', 'quantity', 'leftCount', 'remaining'], 0)) ||
    0

  const rawStatus = String(pick(item, ['status', 'payStatus', 'state'], '')).toLowerCase()
  const cancelled = ['cancelled', 'canceled', 'void', 'invalid', '已作废', '已停用'].includes(
    rawStatus
  )
  // 后端没有「停用会员」，作废收款即等于停用；到期由到期日推算
  const expired = !cancelled && !!end && end.isBefore(dayjs(), 'day')
  const status = cancelled ? '已停用' : expired ? '到期' : '有效'

  const amountFen = Number(
    pick(item, ['amount', 'payAmount', 'totalAmount', 'receivedAmount', 'paidAmount'], 0)
  ) || 0

  return {
    ID: pick(item, ['ID', 'id', 'paymentId'], ''),
    name: pick(item, ['userName', 'nickName', 'agentName', 'realName', 'name'], '') || '—',
    phone: pick(item, ['phone', 'mobile', 'userPhone'], '') || '—',
    level,
    benefits: formatBenefits(item) || '—',
    startDate: startRaw ? dayjs(startRaw).format('YYYY-MM-DD') : '—',
    endDate: endRaw ? dayjs(endRaw).format('YYYY-MM-DD') : '—',
    totalDays,
    daysLeft,
    memberType: isPackage ? 'package' : 'plan',
    remainingCount,
    amount: amountFen / 100,
    status,
    rawStatus
  }
}

const getTableData = async () => {
  loading.value = true
  try {
    const res = await getMemberList({
      page: page.value,
      pageSize: pageSize.value,
      phone: searchInfo.value.phone || undefined,
      status: STATUS_QUERY[searchInfo.value.status] || undefined
    })
    if (res.code === 0) {
      const data = res.data || {}
      const list = data.list || data.items || data.rows || []
      const rows = list.map(normalizeMember)
      // 后端若不支持状态筛选，按本地推导的状态兜底过滤
      tableData.value = searchInfo.value.status
        ? rows.filter((row) => row.status === searchInfo.value.status)
        : rows
      total.value = Number(data.total) || rows.length
    }
  } finally {
    loading.value = false
  }
}

const handleSearch = () => {
  page.value = 1
  getTableData()
}

const handleReset = () => {
  searchInfo.value = { phone: '', status: '' }
  page.value = 1
  getTableData()
}

const getPercent = (row) => {
  if (!row.totalDays) return 0
  return Math.min(100, Math.round((row.daysLeft / row.totalDays) * 100))
}

const statusTagType = (status) => {
  if (status === '有效') return 'success'
  if (status === '已停用') return 'danger'
  return 'info'
}

const applyLevel = (code) => {
  const product = products.value.find((item) => item.code === code)
  if (!product) return
  addForm.value.level = code
  if (product.productType === 'package') {
    const isContact = isContactPackage(product)
    addForm.value.directRent = isContact ? product.quantity : 0
    addForm.value.entry = isContact ? 0 : product.quantity
    addForm.value.promotion = 0
  } else {
    addForm.value.directRent = product.rentContactQuota
    addForm.value.entry = product.publishQuota
    addForm.value.promotion = product.promotionQuota
  }
  addForm.value.amount = product.price / 100
  if (product.durationDays > 0) addForm.value.days = product.durationDays
}

let matchTimer = null
const onPhoneInput = () => {
  clearTimeout(matchTimer)
  addForm.value.name = ''
  addForm.value.userId = ''
  const phone = addForm.value.phone
  if (!/^1\d{10}$/.test(phone)) return
  matchTimer = setTimeout(async () => {
    const res = await matchMemberAgent(phone)
    if (res.code === 0 && addForm.value.phone === phone) {
      // /user/getSaler 返回分页列表，优先取手机号完全一致的那条
      const list = res.data?.list || []
      const hit = list.find((u) => u.phone === phone) || list[0]
      if (hit) {
        // 登记收款必须传 userId，这里一并存下来
        addForm.value.userId = pick(hit, ['ID', 'id'], '')
        addForm.value.name = hit.nickName || hit.wxNickName || hit.userName || hit.phone || ''
      } else {
        addForm.value.userId = ''
        addForm.value.name = ''
      }
    }
  }, 400)
}

const handleAdd = () => {
  const today = dayjs().format('YYYY-MM-DD')
  addForm.value = {
    userId: '',
    phone: '',
    name: '',
    level: '',
    directRent: 0,
    entry: 0,
    promotion: 0,
    days: 30,
    amount: 0,
    payDate: today,
    startDate: today,
    remark: '',
    idempotencyKey: genIdempotencyKey()
  }
  const first = products.value.find((item) => !isFreeProduct(item))
  if (first) applyLevel(first.code)
  addDialog.value = true
}

const submitAdd = async () => {
  const f = addForm.value
  if (!f.phone) {
    ElMessage.warning('请输入经纪人手机号')
    return
  }
  if (!f.userId) {
    ElMessage.warning('未匹配到经纪人账号，请确认手机号')
    return
  }
  const product = currentProduct.value
  if (!product) {
    ElMessage.warning('请选择会员等级')
    return
  }
  if (!f.days || f.days <= 0) {
    ElMessage.warning('请输入开通时长')
    return
  }
  if (!f.startDate) {
    ElMessage.warning('请选择开始日期')
    return
  }

  // 后端 paymentRegisterRequest：UserID / ProductType / ProductCode / PaymentDate 均为必填
  const payload = {
    userId: f.userId,
    // 后端 paymentRegisterRequest.ProductType 的合法值：plans 套餐 / packages 权益包
    productType: PRODUCT_TYPES[product.productType] || PRODUCT_TYPES.plan,
    productCode: product.code,
    // 金额后端按“分”存储，这里把元换算成分
    amount: Math.round(Number(f.amount || 0) * 100),
    durationDays: Number(f.days),
    startDate: f.startDate,
    paymentDate: f.payDate || f.startDate,
    remark: f.remark,
    idempotencyKey: f.idempotencyKey
  }

  const res = await createMember(payload)
  if (res.code === 0) {
    ElMessage.success('添加成功')
    addDialog.value = false
    getTableData()
  }
}

const handleDisable = async (row) => {
  if (!row.ID) {
    ElMessage.warning('缺少收款记录 ID，无法停用')
    return
  }
  try {
    await ElMessageBox.confirm(
      `确定要停用 ${row.name} 的会员吗？停用会作废这笔收款并回退已发放的权益。`,
      '提示',
      { confirmButtonText: '确定', cancelButtonText: '取消', type: 'warning' }
    )
  } catch {
    return
  }
  const res = await disableMember(row.ID)
  if (res.code === 0) {
    ElMessage.success('已停用')
    getTableData()
  }
}

const handleCurrentChange = (val) => {
  page.value = val
  getTableData()
}

const handleSizeChange = (val) => {
  pageSize.value = val
  getTableData()
}

// 先取真实商品配置（拿 productCode），再拉收款列表
const initPage = async () => {
  await loadProducts()
  getTableData()
}

initPage()
</script>

<style lang="scss" scoped>
.table-actions {
  margin-bottom: 12px;
}

.remain-text {
  font-size: 13px;
  line-height: 1.4;

  &.is-ok {
    color: #67c23a;
  }

  &.is-warning {
    color: #e6a23c;
  }

  &.is-over {
    color: #909399;
  }
}

.remain-bar {
  height: 4px;
  background: #ebeef5;
  border-radius: 2px;
  overflow: hidden;
  margin-top: 4px;

  .remain-bar-inner {
    height: 100%;
    border-radius: 2px;
    transition: width 0.3s;

    &.is-ok {
      background: #67c23a;
    }

    &.is-warning {
      background: #e6a23c;
    }

    &.is-over {
      background: transparent;
    }
  }
}

.add-form {
  padding-bottom: 8px;
}

.field {
  margin-bottom: 18px;
}

.field-label {
  font-size: 13px;
  font-weight: 500;
  color: #303133;
  margin-bottom: 6px;

  .field-label-sub {
    font-weight: normal;
    color: #909399;
    margin-left: 6px;
  }
}

.field-hint {
  font-size: 12px;
  color: #909399;
  margin-top: 6px;
}

.level-buttons {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;

  .el-button {
    margin-left: 0;

    &.is-active {
      color: var(--el-color-primary);
      border-color: var(--el-color-primary);
      background: var(--el-color-primary-light-9);
    }
  }
}

.benefits-box {
  background: #f7f8fa;
  border-radius: 4px;
  padding: 14px 12px;
}

.benefit-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 12px;

  &:last-child {
    margin-bottom: 0;
  }
}

.benefit-label {
  font-size: 13px;
  color: #606266;
}

.benefit-input {
  display: flex;
  align-items: center;
  gap: 6px;
}

.unit {
  font-size: 13px;
  color: #606266;
}

.duration-row {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;

  .el-button {
    margin-left: 0;
    min-width: 52px;

    &.is-active {
      color: var(--el-color-primary);
      border-color: var(--el-color-primary);
      background: var(--el-color-primary-light-9);
    }
  }
}

.dual-col {
  display: flex;
  gap: 16px;

  > .field {
    flex: 1;
  }
}

.summary-box {
  background: #f7f8fa;
  border-radius: 4px;
  padding: 12px;
}

.summary-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 12px;

  &:last-child {
    margin-bottom: 0;
  }
}

.summary-label {
  font-size: 13px;
  color: #606266;
}

.summary-value {
  font-size: 13px;
  color: #303133;
}

.drawer-footer {
  border-top: 1px solid #ebeef5;
  padding-top: 14px;
  margin-top: 8px;
  display: flex;
  justify-content: flex-end;
  gap: 8px;
}
</style>
