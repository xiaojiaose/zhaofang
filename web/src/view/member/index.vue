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
        <div class="feature-switch">
          <span class="feature-switch-label">会员中心入口</span>
          <el-switch
            v-model="membershipEnabled"
            :loading="switchLoading"
            :disabled="switchLoading"
            @change="handleToggleMembership"
          />
          <el-tooltip
            content="关闭后小程序端不再展示会员中心入口，已发放的权益照常使用"
            placement="top"
          >
            <el-icon class="feature-switch-help"><QuestionFilled /></el-icon>
          </el-tooltip>
        </div>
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
              <el-tooltip
                v-if="scope.row.remainingKnown"
                :content="
                  scope.row.remainingDetail ||
                  '按该用户该项权益的剩余合计展示（同一用户多笔同类包显示相同值）'
                "
                placement="top"
              >
                <span
                  class="remain-text"
                  :class="scope.row.remainingCount > 0 ? 'is-ok' : 'is-over'"
                >
                  {{
                    scope.row.remainingCount > 0
                      ? `剩 ${scope.row.remainingCount} ${scope.row.packageUnit}`
                      : '已用完'
                  }}
                </span>
              </el-tooltip>
              <el-tooltip
                v-else
                content="收款记录不含剩余数量，可在用户权益里查看该项剩余"
                placement="top"
              >
                <span class="remain-text is-over">—</span>
              </el-tooltip>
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
            maxlength="11"
            clearable
            placeholder="请输入 11 位手机号，如 13800138000"
            @input="onPhoneInput"
          />
          <div class="field-hint" :class="phoneHintClass">{{ phoneHint }}</div>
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
                  :min="benefitMin"
                  :precision="0"
                  :controls="false"
                  style="width: 90px"
                />
                <span class="unit">{{ row.unit }}</span>
              </div>
            </div>
          </div>
        </div>

        <div class="field">
          <div class="field-label">开通时长</div>
          <div class="duration-row">
            <el-input-number
              v-model="addForm.days"
              :min="1"
              :step="1"
              :precision="0"
              step-strictly
              :controls="false"
              style="width: 96px"
              @change="onDaysChange"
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
              style="width: 100%"
            />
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
import { Plus, QuestionFilled } from '@element-plus/icons-vue'
import {
  getMemberList,
  createMember,
  disableMember,
  matchMemberAgent,
  getMembershipProducts,
  getMemberDetail
} from '@/api/member'
import { getFeatureList, toggleFeature } from '@/api/feature'
import { getUserList } from '@/api/user'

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
// 后端枚举见 model/membership/enums.go：membership 套餐 / package 权益包
const PRODUCT_TYPES = { plan: 'membership', package: 'package' }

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
  },
  {
    code: 'promotion_pack_10',
    name: '推广包·10套',
    productType: 'package',
    packageType: 'promotion',
    entitlementType: 'promotion_slot',
    price: 1000,
    durationDays: 30,
    quantity: 10
  }
]

const products = ref([...FALLBACK_PRODUCTS])

const durationOptions = [30, 90, 180, 365]

// 开通时长最少 1 天：输入 0、负数、小数或清空都回落到 1
// （后端 durationDays=0 的含义是「用商品默认天数」，不能让它传出去）
const onDaysChange = (val) => {
  const days = Math.floor(Number(val))
  if (!Number.isFinite(days) || days < 1) {
    addForm.value.days = 1
  } else if (days !== val) {
    addForm.value.days = days
  }
}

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

// 权益包按 packageType / entitlementType 决定发放哪种权益
// 后端枚举：publish 录房包 / contact 直租查看包 / promotion 房源推广包
const PACKAGE_KINDS = {
  publish: { label: '可录入房源', unit: '套' },
  contact: { label: '查看房东直租', unit: '次' },
  promotion: { label: '房源推广', unit: '套' }
}

// 列表「权益」列的短写法（与原型一致：直租 25 次 · 录入 80 套 · 推广 8 套）
const PACKAGE_BRIEF = {
  publish: { label: '录入', unit: '套' },
  contact: { label: '直租', unit: '次' },
  promotion: { label: '推广', unit: '套' }
}

// 后端权益批次类型（model/membership/enums.go）→ 列表里的短标签
const GRANT_BRIEF = {
  landlord_contact: { label: '直租', unit: '次' },
  publish_slot: { label: '录入', unit: '套' },
  promotion_slot: { label: '推广', unit: '套' }
}

// 展示顺序与原型一致：直租、录入、推广
const GRANT_ORDER = ['landlord_contact', 'publish_slot', 'promotion_slot']

// 本次实际发放的批次 → 「直租 25 次 · 录入 80 套 · 推广 8 套」
// 后端不会为额度为 0 的权益建批次，所以这里不补 0；同类型多条批次（理论上不会出现）合计。
const grantedBenefitsText = (lots) => {
  if (!Array.isArray(lots) || !lots.length) return ''
  const sums = {}
  lots.forEach((lot) => {
    const type = String(lot?.entitlementType || '')
    if (!GRANT_BRIEF[type]) return
    sums[type] = (sums[type] || 0) + (Number(lot.totalAmount) || 0)
  })
  return GRANT_ORDER.filter((type) => sums[type] > 0)
    .map((type) => `${GRANT_BRIEF[type].label} ${sums[type]} ${GRANT_BRIEF[type].unit}`)
    .join(' · ')
}

const packageKind = (product) => {
  if (!product || product.productType !== 'package') return ''
  const raw = `${product.packageType || ''} ${product.entitlementType || ''}`.toLowerCase()
  if (raw.includes('promotion')) return 'promotion'
  if (raw.includes('contact')) return 'contact'
  if (raw.includes('publish')) return 'publish'
  return 'publish'
}

// 会员套餐三项额度（0 表示本次不发放，负数为非法值）
const QUOTA_KEYS = ['rentContactQuota', 'publishQuota', 'promotionQuota']

const findProduct = (code) =>
  products.value.find((item) => item.code === code) ||
  FALLBACK_PRODUCTS.find((item) => item.code === code)

// 收款行上后端应带本次实际发放的额度（登记收款时运营可覆盖）：
// 会员套餐 rentContactQuota / publishQuota / promotionQuota，独立权益包 quantity。
// 三个字段全部缺失才算「接口没返回」，回落到商品配置；
// 返回了但都是 0，说明这笔收款没发额度，显示「—」而不能显示成"发了"。
const quotaTextFromPayment = (item, isPackage, productCode) => {
  if (isPackage) {
    const raw = pick(item, ['quantity'], null)
    if (raw === null) return ''
    const quantity = Number(raw) || 0
    if (quantity <= 0) return '—'
    const product = findProduct(productCode)
    const kind = (product && PACKAGE_BRIEF[packageKind(product)]) || PACKAGE_BRIEF.publish
    return `${kind.label} ${quantity} ${kind.unit}`
  }
  const values = QUOTA_KEYS.map((key) => pick(item, [key], null))
  if (values.every((val) => val === null)) return ''
  const parts = []
  if (Number(values[0]) > 0) parts.push(`直租 ${Number(values[0])} 次`)
  if (Number(values[1]) > 0) parts.push(`录入 ${Number(values[1])} 套`)
  if (Number(values[2]) > 0) parts.push(`推广 ${Number(values[2])} 套`)
  return parts.join(' · ') || '—'
}

const benefitRows = computed(() => {
  const product = currentProduct.value
  if (!product) return []
  // 独立权益包只有一个数量（quantity），会员套餐是三个额度
  if (product.productType === 'package') {
    const kind = PACKAGE_KINDS[packageKind(product)] || PACKAGE_KINDS.publish
    return [{ key: 'quantity', label: kind.label, unit: kind.unit }]
  }
  return [
    { key: 'rentContactQuota', label: '查看房东直租', unit: '次' },
    { key: 'publishQuota', label: '可录入房源', unit: '套' },
    { key: 'promotionQuota', label: '房源推广', unit: '套' }
  ]
})

// 权益包数量必须大于 0，会员额度可以为 0
const benefitMin = computed(() => (currentProduct.value?.productType === 'package' ? 1 : 0))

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
  promotion_pack_10: '房源推广包',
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

// 最后兜底：接口没带本次额度时，按商品配置回显（同一等级的行文字相同）。
const productBenefitText = (productCode, isPackage) => {
  const product = findProduct(productCode)
  if (!product) return '—'
  if (isPackage || product.productType === 'package') {
    const kind = PACKAGE_BRIEF[packageKind(product)] || PACKAGE_BRIEF.publish
    return product.quantity > 0 ? `${kind.label} ${product.quantity} ${kind.unit}` : '—'
  }
  const parts = []
  if (product.rentContactQuota > 0) parts.push(`直租 ${product.rentContactQuota} 次`)
  if (product.publishQuota > 0) parts.push(`录入 ${product.publishQuota} 套`)
  if (product.promotionQuota > 0) parts.push(`推广 ${product.promotionQuota} 套`)
  return parts.join(' · ') || '—'
}

// 权益包类型 → 权益类型（后端 entitlementType 枚举）
const PACKAGE_ENTITLEMENT = {
  publish: 'publish_slot',
  contact: 'landlord_contact',
  promotion: 'promotion_slot'
}

// 收款记录只有 productCode，剩余数量要按权益类型去用户权益里查
const entitlementTypeOf = (productCode) => {
  const product = products.value.find((item) => item.code === productCode)
  if (product?.entitlementType) return product.entitlementType
  const code = String(productCode || '').toLowerCase()
  if (code.includes('publish')) return PACKAGE_ENTITLEMENT.publish
  if (code.includes('contact')) return PACKAGE_ENTITLEMENT.contact
  if (code.includes('promotion')) return PACKAGE_ENTITLEMENT.promotion
  return ''
}

// 收款记录 → 原型表格行
const normalizeMember = (item = {}) => {
  const planCode = pick(item, ['planCode', 'packageCode', 'productCode', 'code'], '')
  const levelName = pick(item, ['planName', 'packageName', 'levelName', 'productName', 'level'], '')
  const level = levelName || LEVEL_LABELS[planCode] || planCode || '—'

  const startRaw = pick(
    item,
    ['startsAt', 'startDate', 'startAt', 'validFrom', 'beginDate', 'startTime'],
    ''
  )
  const durationDays =
    Number(pick(item, ['durationDays', 'days'], 0)) || 0
  // 收款记录只有 startsAt + durationDays，到期日由两者推算
  const endRaw = pick(
    item,
    ['endDate', 'endAt', 'validTo', 'expireAt', 'expiresAt', 'expiredAt'],
    ''
  )
  const start = startRaw ? dayjs(startRaw) : null
  const end = endRaw
    ? dayjs(endRaw)
    : start && durationDays > 0
      ? start.add(durationDays, 'day')
      : null
  const totalDays = durationDays || (start && end && end.isAfter(start) ? end.diff(start, 'day') : 0)
  const daysLeft = end ? Math.max(0, end.endOf('day').diff(dayjs(), 'day')) : 0

  // 独立权益包（录房包/直租查看包/房源推广包）按剩余套数展示，会员按剩余天数展示
  const isPackage =
    pick(item, ['productType'], '') === 'package' ||
    !!pick(item, ['packageCode', 'packageId'], '') ||
    String(level).includes('包')
  // 收款记录本身不带「剩余数量」，只有接口真返回了剩余字段才算已知
  // （否则 0 会被误读成「已用完」，剩余要去用户权益里反查）
  const rawRemaining = pick(
    item,
    ['remainingCount', 'remainQuantity', 'leftCount', 'remaining'],
    null
  )
  const remainingCount = rawRemaining === null ? 0 : Number(rawRemaining) || 0
  const remainingKnown = rawRemaining !== null

  // 直租查看包按「次」，录房包/推广包按「套」
  const packageUnit =
    entitlementTypeOf(planCode) === 'landlord_contact' || String(level).includes('直租查看')
      ? '次'
      : '套'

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
    userId: pick(item, ['userId', 'userID'], ''),
    productCode: planCode,
    entitlementType: isPackage ? entitlementTypeOf(planCode) : '',
    name: pick(item, ['userName', 'nickName', 'agentName', 'realName', 'name'], '') || '—',
    phone: pick(item, ['phone', 'mobile', 'userPhone'], '') || '—',
    level,
    benefits:
      // 顺序：收款行上的本次额度（运营改过的值）→ 后端若给批次明细也兼容 →
      // 接口真没带才回落到商品配置
      quotaTextFromPayment(item, isPackage, planCode) ||
      (Array.isArray(item.granted) ? grantedBenefitsText(item.granted) || '—' : '') ||
      formatBenefits(item) ||
      productBenefitText(planCode, isPackage),
    startDate: start ? start.format('YYYY-MM-DD') : '—',
    endDate: end ? end.format('YYYY-MM-DD') : '—',
    totalDays,
    daysLeft,
    memberType: isPackage ? 'package' : 'plan',
    remainingCount,
    remainingKnown,
    remainingDetail: '',
    packageUnit,
    amount: amountFen / 100,
    status,
    rawStatus
  }
}

// 收款记录只返回 userId + userPhone，姓名要另外按手机号查 sys_users 补齐
const userCache = new Map()

const resolveNames = async (rows) => {
  const phones = [
    ...new Set(
      rows.map((row) => row.phone).filter((phone) => phone && phone !== '—' && !userCache.has(phone))
    )
  ]
  await Promise.all(
    phones.map(async (phone) => {
      try {
        const res = await getUserList({ page: 1, pageSize: 10, phone })
        const list = res.code === 0 ? res.data?.list || [] : []
        const hit = list.find((user) => user.phone === phone) || list[0]
        userCache.set(phone, hit ? hit.nickName || hit.userName || '' : '')
      } catch {
        userCache.set(phone, '')
      }
    })
  )
  rows.forEach((row) => {
    const name = userCache.get(row.phone)
    if (name) row.name = name
  })
}

// 包类记录的「剩余」：收款记录里没有这个字段，按 userId 查权益汇总反推
// 每个用户只查一次，翻页/搜索复用缓存
const userEntitlementCache = new Map()

const resolvePackageRemaining = async (rows) => {
  const targets = rows.filter(
    (row) => row.memberType === 'package' && row.userId && row.entitlementType
  )
  if (!targets.length) return
  const userIds = [...new Set(targets.map((row) => String(row.userId)))]
  await Promise.all(
    userIds.map(async (userId) => {
      if (userEntitlementCache.has(userId)) return
      try {
        const res = await getMemberDetail(userId)
        userEntitlementCache.set(userId, res.code === 0 ? res.data || null : null)
      } catch {
        userEntitlementCache.set(userId, null)
      }
    })
  )
  targets.forEach((row) => {
    const view = userEntitlementCache.get(String(row.userId))
    // 接口没返回（或失败）：保持未知，显示「—」，不再把 0 当成真实剩余
    if (!view) return
    const entitlements = view.entitlements || view.entitlementSummary || null
    const lots = Array.isArray(view.lots) ? view.lots : null
    const detail = entitlements ? entitlements[row.entitlementType] : null
    if (detail) {
      // packageRemaining 只统计独立包批次，不含会员自带额度
      const remaining = Number(detail.packageRemaining ?? detail.remaining)
      if (!Number.isFinite(remaining)) return
      row.remainingCount = Math.max(0, remaining)
      row.remainingKnown = true
      row.remainingDetail = `总计 ${detail.total ?? '—'} · 已用 ${detail.used ?? 0} · 占用 ${detail.allocated ?? 0} · 剩余 ${detail.remaining ?? remaining}`
      return
    }
    if (!lots) return
    // 汇总里没有时按批次明细自己合计
    const mine = lots.filter((lot) => lot?.entitlementType === row.entitlementType)
    if (!mine.length) {
      row.remainingCount = 0
      row.remainingKnown = true
      row.remainingDetail = '该用户当前没有此项权益的有效批次（已过期或用完）'
      return
    }
    const sum = (key) => mine.reduce((acc, lot) => acc + (Number(lot[key]) || 0), 0)
    row.remainingCount = Math.max(0, sum('remaining'))
    row.remainingKnown = true
    row.remainingDetail = `总计 ${sum('total')} · 已用 ${sum('used')} · 占用 ${sum('allocated')} · 剩余 ${sum('remaining')}（按批次合计）`
  })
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
      // 后端 payment/list 只支持分页和 userId，手机号与状态在前端兜底过滤
      const keyword = searchInfo.value.phone
      const filtered = rows.filter((row) => {
        if (keyword && !String(row.phone).includes(keyword)) return false
        if (searchInfo.value.status && row.status !== searchInfo.value.status) return false
        return true
      })
      await resolveNames(filtered)
      await resolvePackageRemaining(filtered)
      tableData.value = filtered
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
  // 独立权益包只有 quantity；会员套餐带出三项额度，允许运营改
  if (product.productType === 'package') {
    addForm.value.quantity = product.quantity || 1
    addForm.value.rentContactQuota = 0
    addForm.value.publishQuota = 0
    addForm.value.promotionQuota = 0
  } else {
    addForm.value.quantity = 0
    addForm.value.rentContactQuota = product.rentContactQuota
    addForm.value.publishQuota = product.publishQuota
    addForm.value.promotionQuota = product.promotionQuota
  }
  addForm.value.amount = product.price / 100
  if (product.durationDays > 0) addForm.value.days = product.durationDays
}

let matchTimer = null
// 手机号匹配状态：'' 未开始 / matching 匹配中 / matched 已匹配 / unmatched 未匹配
const matchState = ref('')

const phoneHint = computed(() => {
  const phone = String(addForm.value.phone || '')
  if (!phone) return '请输入 11 位手机号，用于匹配经纪人账号'
  if (phone.length < 11) return `手机号应为 11 位数字，还差 ${11 - phone.length} 位`
  if (!phone.startsWith('1')) return '手机号需以 1 开头，请检查'
  if (matchState.value === 'matching') return '正在匹配经纪人账号…'
  if (matchState.value === 'matched') {
    const name = addForm.value.name
    return name ? `已匹配经纪人账号：${name}` : '已匹配到经纪人账号'
  }
  if (matchState.value === 'unmatched') return '未匹配到经纪人账号，请确认手机号'
  return ''
})

const phoneHintClass = computed(() => {
  const phone = String(addForm.value.phone || '')
  if (!phone) return ''
  // 位数不足、首位不是 1 都按错误提示，避免看起来像普通说明文字
  if (phone.length < 11 || !phone.startsWith('1')) return 'is-error'
  if (matchState.value === 'matched') return 'is-success'
  if (matchState.value === 'unmatched') return 'is-error'
  return ''
})

const onPhoneInput = () => {
  clearTimeout(matchTimer)
  // 只保留数字：粘贴「+86 138-0013-8000」这类内容也能用
  const cleaned = String(addForm.value.phone || '').replace(/\D/g, '').slice(0, 11)
  if (cleaned !== addForm.value.phone) addForm.value.phone = cleaned
  addForm.value.name = ''
  addForm.value.userId = ''
  matchState.value = ''
  const phone = cleaned
  if (!/^1\d{10}$/.test(phone)) return
  matchState.value = 'matching'
  matchTimer = setTimeout(async () => {
    const res = await matchMemberAgent(phone)
    // 输入框已经变了就丢弃这次结果，避免把别人的账号回填到新手机号上
    if (addForm.value.phone !== phone) return
    if (res.code !== 0) {
      matchState.value = ''
      return
    }
    // /user/getSaler 返回分页列表，优先取手机号完全一致的那条
    const list = res.data?.list || []
    const total = Number(res.data?.total ?? list.length) || 0
    const hit = list.find((u) => u.phone === phone) || list[0]
    if (total === 0 || !hit) {
      addForm.value.userId = ''
      addForm.value.name = ''
      // 只在输入框下方给红字提示，不再弹 toast
      matchState.value = 'unmatched'
      return
    }
    matchState.value = 'matched'
    // 登记收款必须传 userId，这里一并存下来
    addForm.value.userId = pick(hit, ['ID', 'id'], '')
    addForm.value.name = hit.nickName || hit.wxNickName || hit.userName || hit.phone || ''
  }, 400)
}

const handleAdd = () => {
  const today = dayjs().format('YYYY-MM-DD')
  addForm.value = {
    userId: '',
    phone: '',
    name: '',
    level: '',
    // 会员套餐三项额度 / 独立权益包数量，选中等级时按商品配置带出
    rentContactQuota: 0,
    publishQuota: 0,
    promotionQuota: 0,
    quantity: 0,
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
  if (!/^1\d{10}$/.test(f.phone)) {
    ElMessage.warning('手机号格式不对，请输入 11 位手机号')
    return
  }
  if (matchState.value === 'matching') {
    ElMessage.warning('正在匹配经纪人账号，请稍候')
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
  if (!f.days || f.days < 1) {
    ElMessage.warning('开通时长至少 1 天')
    return
  }
  if (!f.startDate) {
    ElMessage.warning('请选择开始日期')
    return
  }

  // 后端 paymentRegisterRequest：UserID / ProductType / ProductCode / PaymentDate / IdempotencyKey 均为必填
  const payload = {
    userId: f.userId,
    // membership 套餐 / package 权益包
    productType: PRODUCT_TYPES[product.productType] || PRODUCT_TYPES.plan,
    productCode: product.code,
    // 金额后端按“分”存储，这里把元换算成分
    amount: Math.round(Number(f.amount || 0) * 100),
    // durationDays 至少 1：后端传 0 的含义是「用商品默认天数」，不能误传
    durationDays: Math.max(1, Math.floor(Number(f.days) || 1)),
    // 权益生效时间，字段名是 startsAt（不是 startDate），留空则从收款日期起算
    startsAt: f.startDate,
    paymentDate: f.payDate || f.startDate,
    remark: f.remark,
    idempotencyKey: f.idempotencyKey
  }

  if (product.productType === 'package') {
    // 独立权益包只能传 quantity，且必须大于 0；传三个会员额度后端会直接报错
    const quantity = Math.floor(Number(f.quantity))
    if (!Number.isFinite(quantity) || quantity < 1) {
      ElMessage.warning('权益包数量必须大于 0')
      return
    }
    payload.quantity = quantity
  } else {
    // 会员套餐可覆盖本次三项额度：0 表示本次不发放该项，不传则用商品配置
    for (const key of QUOTA_KEYS) {
      const val = f[key]
      if (val === null || val === undefined || val === '') continue
      const quota = Math.floor(Number(val))
      if (!Number.isFinite(quota) || quota < 0) {
        ElMessage.warning('权益额度不能为负')
        return
      }
      payload[key] = quota
    }
  }

  const res = await createMember(payload)
  if (res.code === 0) {
    // replayed=true 表示幂等命中（同一笔收款重复提交），不是又开通了一份
    ElMessage.success(
      res.data?.replayed ? '该收款已登记过，返回原发放结果' : '添加成功'
    )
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
  const res = await disableMember(row.ID, `后台停用${row.name ? ' ' + row.name : ''} 的会员`)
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

// 会员中心入口开关：后端 feature_switches 表里的 membership_enabled
// 关闭只隐藏入口，不影响已发放的权益（后端 List 会用默认值补齐，没记录时取默认 false）
const MEMBERSHIP_SWITCH_KEY = 'membership_enabled'
const membershipEnabled = ref(false)
const switchLoading = ref(false)

const loadFeatureSwitch = async () => {
  try {
    const res = await getFeatureList()
    if (res.code !== 0) return
    const list = Array.isArray(res.data) ? res.data : res.data?.list || []
    const hit = list.find((item) => item.key === MEMBERSHIP_SWITCH_KEY)
    if (hit) membershipEnabled.value = !!hit.enabled
  } catch {
    // 拉不到就保持关闭展示，不阻塞下面列表
  }
}

const handleToggleMembership = async (val) => {
  switchLoading.value = true
  try {
    const res = await toggleFeature(MEMBERSHIP_SWITCH_KEY, val)
    if (res.code === 0) {
      ElMessage.success(val ? '已开启会员中心入口' : '已关闭会员中心入口')
    } else {
      // 失败要回滚，否则开关显示的状态和实际生效的不一致
      membershipEnabled.value = !val
      ElMessage.error(res.msg || '操作失败')
    }
  } catch {
    membershipEnabled.value = !val
  } finally {
    switchLoading.value = false
  }
}

// 先取真实商品配置（拿 productCode），再拉收款列表
const initPage = async () => {
  loadFeatureSwitch()
  await loadProducts()
  getTableData()
}

initPage()
</script>

<style lang="scss" scoped>
.table-actions {
  margin-bottom: 12px;
  display: flex;
  align-items: center;
  justify-content: space-between;
}

.feature-switch {
  display: flex;
  align-items: center;
  gap: 8px;

  .feature-switch-label {
    font-size: 13px;
    color: #606266;
  }

  .feature-switch-help {
    color: #909399;
    cursor: help;
  }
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

  &.is-error {
    color: var(--el-color-danger);
  }

  &.is-success {
    color: var(--el-color-success);
  }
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
