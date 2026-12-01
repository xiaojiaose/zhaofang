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

      <el-table :data="tableData" border stripe>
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
          <div class="field-hint">注册会员免费，不需要在这里添加</div>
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
  matchMemberAgent
} from '@/api/member'

defineOptions({ name: 'Member' })

const levelOptions = [
  { value: '初级会员', label: '初级会员' },
  { value: '高级会员', label: '高级会员' },
  { value: '录房包', label: '录房包' },
  { value: '直租查看包', label: '直租查看包' }
]

const levelDefaults = {
  初级会员: { directRent: 10, entry: 20, promotion: 2, amount: 19.8 },
  高级会员: { directRent: 25, entry: 80, promotion: 8, amount: 59.8 },
  录房包: { directRent: 0, entry: 10, promotion: 0, amount: 10 },
  直租查看包: { directRent: 10, entry: 0, promotion: 0, amount: 9.9 }
}

const durationOptions = [30, 90, 180, 365]

// 商品编码：后端套餐/权益包按 code 识别，这里先按常见命名约定映射，联调时按真实 code 调整
const levelCodeMap = {
  初级会员: 'basic',
  高级会员: 'senior',
  录房包: 'publish_pack',
  直租查看包: 'contact_pack'
}
// 这两个是独立权益包，走 packageCode；其余是会员套餐，走 planCode
const packageLevels = ['录房包', '直租查看包']

const genIdempotencyKey = () =>
  `member-${Date.now()}-${Math.random().toString(36).slice(2, 10)}`


const searchInfo = ref({ phone: '', status: '' })
const tableData = ref([])
const page = ref(1)
const pageSize = ref(10)
const total = ref(0)

const addDialog = ref(false)
const addForm = ref({})

const benefitRows = computed(() => {
  if (addForm.value.level === '录房包') {
    return [{ key: 'entry', label: '可录入房源', unit: '套' }]
  }
  if (addForm.value.level === '直租查看包') {
    return [{ key: 'directRent', label: '查看房东直租', unit: '次' }]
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
  return `${f.level || ''}：${parts.join(' · ')}`
})

const addEndDate = computed(() => {
  const { startDate, days } = addForm.value
  if (!startDate || !days) return ''
  return dayjs(startDate).add(Number(days), 'day').format('YYYY-MM-DD')
})

const getTableData = async () => {
  const res = await getMemberList({
    page: page.value,
    pageSize: pageSize.value,
    phone: searchInfo.value.phone,
    status: searchInfo.value.status
  })
  if (res.code === 0) {
    tableData.value = res.data.list
    total.value = res.data.total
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

const applyLevel = (level) => {
  const cfg = levelDefaults[level]
  addForm.value.level = level
  addForm.value.directRent = cfg.directRent
  addForm.value.entry = cfg.entry
  addForm.value.promotion = cfg.promotion
  addForm.value.amount = cfg.amount
}

let matchTimer = null
const onPhoneInput = () => {
  clearTimeout(matchTimer)
  addForm.value.name = ''
  const phone = addForm.value.phone
  if (!/^1\d{10}$/.test(phone)) return
  matchTimer = setTimeout(async () => {
    const res = await matchMemberAgent(phone)
    if (res.code === 0 && addForm.value.phone === phone) {
      // /user/getSaler 返回分页列表，优先取手机号完全一致的那条
      const list = res.data?.list || []
      const hit = list.find((u) => u.phone === phone) || list[0]
      addForm.value.name = hit
        ? hit.nickName || hit.wxNickName || hit.userName || hit.phone || ''
        : ''
    }
  }, 400)
}

const handleAdd = () => {
  const today = dayjs().format('YYYY-MM-DD')
  addForm.value = {
    phone: '',
    name: '',
    level: '初级会员',
    directRent: 10,
    entry: 20,
    promotion: 2,
    days: 30,
    amount: 19.8,
    payDate: today,
    startDate: today,
    remark: '',
    idempotencyKey: genIdempotencyKey()
  }
  addDialog.value = true
}

const submitAdd = async () => {
  const f = addForm.value
  if (!f.phone) {
    ElMessage.warning('请输入经纪人手机号')
    return
  }
  if (!f.name) {
    ElMessage.warning('未匹配到经纪人档案，请确认手机号')
    return
  }
  if (!f.level) {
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
  const code = levelCodeMap[f.level] || f.level
  const payload = {
    phone: f.phone,
    // 金额后端按“分”存储，这里把元换算成分
    amount: Math.round(Number(f.amount || 0) * 100),
    durationDays: Number(f.days),
    startDate: f.startDate,
    payDate: f.payDate || f.startDate,
    remark: f.remark,
    idempotencyKey: f.idempotencyKey
  }
  // 独立权益包传 packageCode，会员套餐传 planCode
  payload[packageLevels.includes(f.level) ? 'packageCode' : 'planCode'] = code

  const res = await createMember(payload)
  if (res.code === 0) {
    ElMessage.success('添加成功')
    addDialog.value = false
    getTableData()
  }
}

const handleDisable = async (row) => {
  await ElMessageBox.confirm(
    `确定要停用 ${row.name} 的会员吗？`,
    '提示',
    { confirmButtonText: '确定', cancelButtonText: '取消', type: 'warning' }
  )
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

getTableData()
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
