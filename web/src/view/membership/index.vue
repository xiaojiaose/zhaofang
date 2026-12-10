<template>
  <div>
    <div class="gva-search-box">
      <el-form :inline="true" :model="searchInfo">
        <el-form-item label="经纪人手机号">
          <el-input v-model="searchInfo.phone" clearable placeholder="请输入手机号" @keyup.enter="handleSearch" />
        </el-form-item>
        <el-form-item label="权益状态">
          <el-select v-model="searchInfo.status" clearable placeholder="全部状态">
            <el-option label="生效中" value="active" />
            <el-option label="待生效" value="pending" />
            <el-option label="已过期" value="expired" />
            <el-option label="已停用/作废" value="cancelled" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" icon="search" @click="handleSearch">搜索</el-button>
          <el-button icon="refresh" @click="handleReset">重置</el-button>
        </el-form-item>
      </el-form>
    </div>

    <div class="gva-table-box">
      <el-table v-loading="loading" :data="tableData" row-key="paymentId">
        <el-table-column prop="paymentId" label="开通记录" width="100" />
        <el-table-column prop="phone" label="经纪人手机号" min-width="140" />
        <el-table-column prop="userName" label="经纪人" min-width="120" />
        <el-table-column label="权益内容" min-width="300">
          <template #default="scope">
            <div>{{ scope.row.productName || scope.row.productCode || '-' }}</div>
            <div v-for="benefit in scope.row.benefits || []" :key="benefit.entitlementType" class="benefit-line">
              {{ entitlementLabel(benefit.entitlementType) }}：总量 {{ benefit.total }}，已用 {{ benefit.used }}，
              占用 {{ benefit.allocated }}，剩余 {{ benefit.remaining }}
            </div>
          </template>
        </el-table-column>
        <el-table-column label="有效期" min-width="240">
          <template #default="scope">
            <div>{{ formatTime(scope.row.startsAt) }}</div>
            <div>至 {{ scope.row.expiresAt ? formatTime(scope.row.expiresAt) : '永久' }}</div>
          </template>
        </el-table-column>
        <el-table-column prop="amount" label="收款金额（元）" width="130" />
        <el-table-column label="状态" width="110">
          <template #default="scope">
            <el-tag :type="statusType(scope.row.status)">{{ scope.row.statusLabel || scope.row.status }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column label="操作" width="110" fixed="right">
          <template #default="scope">
            <el-button
              v-if="scope.row.status === 'active' || scope.row.status === 'pending'"
              type="danger"
              link
              @click="handleDisable(scope.row)"
            >
              停用
            </el-button>
            <span v-else>-</span>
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
  </div>
</template>

<script setup>
import { onMounted, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import dayjs from 'dayjs'
import { disableMembershipGrant, getMembershipGrantList } from '@/api/membership'

defineOptions({ name: 'MembershipGrantList' })

const loading = ref(false)
const searchInfo = ref({ phone: '', status: '' })
const tableData = ref([])
const page = ref(1)
const pageSize = ref(10)
const total = ref(0)

const entitlementLabels = {
  landlord_contact: '查看房东电话',
  publish_slot: '可录入房源',
  promotion_slot: '房源推广'
}

const entitlementLabel = (type) => entitlementLabels[type] || type || '权益'
const statusType = (status) => ({ active: 'success', pending: 'warning', expired: 'info', cancelled: 'danger' }[status] || 'info')
const formatTime = (value) => value ? dayjs(value).format('YYYY-MM-DD HH:mm') : '-'

const getTableData = async () => {
  loading.value = true
  try {
    const res = await getMembershipGrantList({
      page: page.value,
      pageSize: pageSize.value,
      phone: searchInfo.value.phone,
      status: searchInfo.value.status
    })
    if (res.code === 0) {
      tableData.value = res.data.list || []
      total.value = res.data.total || 0
    }
  } finally {
    loading.value = false
  }
}

const handleDisable = async (row) => {
  try {
    const { value: reason } = await ElMessageBox.prompt(
      '停用后立即撤销该收款对应的剩余权益；若录房或推广额度不足，会按规则下架房源或取消推广。已使用权益不返还，收款记录保留并继续计入营收。',
      `确认停用「${row.productName || row.productCode || '该权益'}」？`,
      {
        confirmButtonText: '确认停用',
        cancelButtonText: '取消',
        inputPlaceholder: '请填写停用原因',
        inputType: 'textarea',
        inputValidator: (value) => Boolean(value && value.trim()) || '请填写停用原因',
        type: 'warning'
      }
    )
    const res = await disableMembershipGrant({ paymentId: row.paymentId, reason: reason.trim() })
    if (res.code === 0) {
      ElMessage.success('权益已停用')
      await getTableData()
    }
  } catch (error) {
    if (error !== 'cancel' && error !== 'close') throw error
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

const handleCurrentChange = (value) => {
  page.value = value
  getTableData()
}

const handleSizeChange = (value) => {
  pageSize.value = value
  page.value = 1
  getTableData()
}

onMounted(getTableData)
</script>

<style lang="scss" scoped>
.benefit-line {
  color: var(--el-text-color-secondary);
  font-size: 12px;
  line-height: 1.8;
}
</style>
