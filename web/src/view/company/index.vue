<template>
  <div class="company-page">
    <div class="company-sidebar">
      <div class="sidebar-header">
        <span class="sidebar-title">公司</span>
        <el-button type="primary" size="small" @click="handleCreate">
          <el-icon><Plus /></el-icon>
          新增
        </el-button>
      </div>

      <div class="sidebar-search">
        <el-input
          v-model="searchInfo.keyword"
          placeholder="公司名模糊搜索"
          clearable
          size="small"
          @keyup.enter="onSearch"
          @clear="onSearch"
        />
        <el-select
          v-model="searchInfo.status"
          size="small"
          placeholder="全部状态"
          class="status-select"
          @change="onSearch"
        >
          <el-option label="全部状态" value="" />
          <el-option label="正常" value="active" />
          <el-option label="停用" value="disabled" />
        </el-select>
      </div>

      <div v-loading="listLoading" class="sidebar-list">
        <div
          v-for="item in companyList"
          :key="item.ID"
          class="company-item"
          :class="{ active: currentCompany?.ID === item.ID }"
          @click="selectCompany(item)"
        >
          <div class="company-item-top">
            <span class="company-name">{{ item.name }}</span>
            <el-button
              link
              type="info"
              size="small"
              class="toggle-btn"
              @click.stop="handleToggleStatus(item)"
            >
              {{ isActive(item) ? '停用' : '启用' }}
            </el-button>
          </div>
          <div class="company-item-meta">
            {{ item.memberCount }} 名成员 · 创建于 {{ item.createdAt }}
          </div>
          <div class="company-item-bottom">
            <el-tag :type="isActive(item) ? 'success' : 'info'" size="small">
              {{ statusText(item) }}
            </el-tag>
          </div>
        </div>

        <el-empty
          v-if="!listLoading && companyList.length === 0"
          description="暂无公司"
          :image-size="80"
        />
      </div>

      <div class="sidebar-pagination">
        <el-pagination
          v-model:current-page="page"
          :page-size="pageSize"
          :total="total"
          size="small"
          background
          layout="prev, pager, next"
          @current-change="fetchList"
        />
      </div>
    </div>

    <div class="company-detail">
      <template v-if="currentCompany">
        <div class="detail-header">
          <div class="detail-title">
            {{ currentCompany.name }}
            <el-tag
              :type="isActive(currentCompany) ? 'success' : 'info'"
              size="small"
              class="status-tag"
            >
              {{ statusText(currentCompany) }}
            </el-tag>
          </div>
          <el-button type="primary" plain @click="handleInvite">
            邀请经纪人加入
          </el-button>
        </div>

        <div class="detail-meta">
          管理员：{{ adminDisplay }}
          &nbsp;&nbsp;|&nbsp;&nbsp;
          成员：{{ currentCompany.memberCount }} 人
          &nbsp;&nbsp;|&nbsp;&nbsp;
          创建：{{ currentCompany.createdAt }}
        </div>

        <el-table
          v-loading="memberLoading"
          :data="memberList"
          border
          stripe
          class="member-table"
        >
          <el-table-column prop="name" label="姓名" min-width="120" />
          <el-table-column prop="phone" label="手机号" min-width="150" />
          <el-table-column prop="role" label="角色" min-width="120">
            <template #default="scope">
              <el-tag
                :type="scope.row.role === '管理员' ? 'primary' : ''"
                size="small"
              >
                {{ scope.row.role }}
              </el-tag>
            </template>
          </el-table-column>
          <el-table-column prop="joinedAt" label="加入时间" min-width="170" />
          <el-table-column label="操作" min-width="100" fixed="right">
            <template #default="scope">
              <el-button
                link
                type="danger"
                :disabled="scope.row.role === '管理员'"
                @click="handleRemoveMember(scope.row)"
              >
                移出
              </el-button>
            </template>
          </el-table-column>
        </el-table>
      </template>

      <el-empty v-else description="请选择左侧公司查看详情" />
    </div>

    <!-- 新增公司 -->
    <el-dialog v-model="createDialog" title="新增公司" width="480px">
      <el-form :model="createForm" label-width="120px">
        <el-form-item label="公司名称" required>
          <el-input v-model="createForm.name" placeholder="请输入公司名称" />
        </el-form-item>
        <el-form-item label="管理员手机号" required>
          <el-input
            v-model="createForm.ownerPhone"
            placeholder="请输入已存在用户的手机号"
          />
          <div class="form-tip">填写后该用户自动成为公司管理员及成员</div>
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="createDialog = false">取消</el-button>
        <el-button type="primary" @click="submitCreate">确定</el-button>
      </template>
    </el-dialog>

    <!-- 邀请经纪人 -->
    <el-dialog v-model="inviteDialog" title="邀请经纪人" width="420px">
      <el-form :model="inviteForm" label-width="120px">
        <el-form-item label="经纪人手机号" required>
          <el-input v-model="inviteForm.phone" placeholder="请输入经纪人手机号" />
        </el-form-item>
      </el-form>
      <div class="form-tip invite-tip">
        提交后生成待审批邀请，经公司管理员审批通过后加入
      </div>
      <template #footer>
        <el-button @click="inviteDialog = false">取消</el-button>
        <el-button type="primary" @click="submitInvite">确定</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup>
import { ref, computed, onMounted } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Plus } from '@element-plus/icons-vue'
import dayjs from 'dayjs'
import {
  getCompanyList,
  getCompanyMembers,
  createCompany,
  toggleCompanyStatus,
  inviteCompanyMember,
  removeCompanyMember
} from '@/api/company'

defineOptions({ name: 'Company' })

const companyList = ref([])
const currentCompany = ref(null)
const memberList = ref([])

const listLoading = ref(false)
const memberLoading = ref(false)

const page = ref(1)
const pageSize = ref(10)
const total = ref(0)
const searchInfo = ref({ keyword: '', status: '' })

const createDialog = ref(false)
const createForm = ref({ name: '', ownerPhone: '' })

const inviteDialog = ref(false)
const inviteForm = ref({ phone: '' })

const pick = (obj, keys, fallback = '') => {
  for (const key of keys) {
    const val = obj?.[key]
    if (val !== undefined && val !== null && val !== '') return val
  }
  return fallback
}

const formatTime = (val) => {
  if (!val) return '-'
  if (typeof val === 'number') {
    return dayjs(val < 1e12 ? val * 1000 : val).format('YYYY-MM-DD HH:mm')
  }
  const parsed = dayjs(val)
  return parsed.isValid() ? parsed.format('YYYY-MM-DD HH:mm') : val
}

// 后端返回字段可能为下划线或驼峰，这里统一兜底
const normalizeCompany = (item = {}) => ({
  ID: pick(item, ['ID', 'id', 'companyId', 'company_id']),
  name: pick(item, ['name', 'companyName', 'company_name'], '-'),
  status: pick(item, ['status'], ''),
  memberCount: pick(
    item,
    ['memberCount', 'member_count', 'membersCount', 'members_count'],
    0
  ),
  ownerName: pick(item, [
    'ownerName',
    'owner_name',
    'adminName',
    'admin_name',
    'ownerNickName'
  ]),
  ownerPhone: pick(item, ['ownerPhone', 'owner_phone', 'adminPhone', 'admin_phone']),
  createdAt: formatTime(
    pick(item, ['CreatedAt', 'createdAt', 'created_at', 'createTime', 'create_time'])
  )
})

const isActive = (item) =>
  item?.status === 'active' || item?.status === '正常' || item?.status === 1

const statusText = (item) => {
  if (isActive(item)) return '正常'
  if (item?.status === 'disabled' || item?.status === '停用' || item?.status === 0) {
    return '停用'
  }
  return item?.status || '未知'
}

const adminDisplay = computed(() => {
  if (currentCompany.value?.ownerName) return currentCompany.value.ownerName
  const admin = memberList.value.find((m) => m.role === '管理员')
  return admin?.name || '-'
})

const normalizeMember = (m = {}) => {
  const rawRole = pick(m, ['role', 'roleName', 'role_name'], '')
  const isOwner =
    pick(m, ['isOwner', 'is_owner'], false) === true ||
    ['owner', 'admin', '管理员'].includes(rawRole)
  return {
    ID: pick(m, ['ID', 'id', 'userId', 'user_id']),
    name: pick(m, ['name', 'nickName', 'nick_name', 'username', 'realName'], '-'),
    phone: pick(m, ['phone', 'mobile', 'telephone'], '-'),
    role: isOwner ? '管理员' : '成员',
    joinedAt: formatTime(
      pick(m, ['joinedAt', 'joined_at', 'CreatedAt', 'createdAt', 'created_at'])
    )
  }
}

const extractList = (data) => {
  if (Array.isArray(data)) return data
  return data?.list || data?.records || data?.items || []
}

const fetchMembers = async (company) => {
  memberList.value = []
  if (!company?.ID) return
  memberLoading.value = true
  try {
    const res = await getCompanyMembers(company.ID)
    if (res.code === 0) {
      memberList.value = extractList(res.data).map(normalizeMember)
    }
  } finally {
    memberLoading.value = false
  }
}

const fetchList = async () => {
  listLoading.value = true
  try {
    const res = await getCompanyList({
      keyword: searchInfo.value.keyword || '',
      status: searchInfo.value.status || '',
      page: page.value,
      pageSize: pageSize.value
    })
    if (res.code === 0) {
      companyList.value = extractList(res.data).map(normalizeCompany)
      total.value = Number(pick(res.data, ['total'], companyList.value.length)) || 0
      if (res.data?.page) page.value = res.data.page
      if (res.data?.pageSize) pageSize.value = res.data.pageSize

      if (companyList.value.length > 0) {
        const stillExists = currentCompany.value
          ? companyList.value.find((c) => c.ID === currentCompany.value.ID)
          : null
        if (stillExists) {
          currentCompany.value = stillExists
        } else {
          selectCompany(companyList.value[0])
        }
      } else {
        currentCompany.value = null
        memberList.value = []
      }
    }
  } finally {
    listLoading.value = false
  }
}

const onSearch = () => {
  page.value = 1
  fetchList()
}

const selectCompany = (item) => {
  currentCompany.value = item
  fetchMembers(item)
}

const handleCreate = () => {
  createForm.value = { name: '', ownerPhone: '' }
  createDialog.value = true
}

const submitCreate = async () => {
  if (!createForm.value.name) {
    ElMessage.warning('请输入公司名称')
    return
  }
  if (!createForm.value.ownerPhone) {
    ElMessage.warning('请输入管理员手机号')
    return
  }
  const payload = { name: createForm.value.name }
  if (createForm.value.ownerPhone) payload.ownerPhone = createForm.value.ownerPhone
  const res = await createCompany(payload)
  if (res.code === 0) {
    ElMessage.success('创建成功')
    createDialog.value = false
    page.value = 1
    await fetchList()
  }
}

const handleToggleStatus = async (item) => {
  const next = isActive(item) ? 'disabled' : 'active'
  await ElMessageBox.confirm(
    `确定要${next === 'active' ? '启用' : '停用'}「${item.name}」吗？`,
    '提示',
    { type: 'warning' }
  )
  const res = await toggleCompanyStatus({ companyId: item.ID, status: next })
  if (res.code === 0) {
    ElMessage.success('操作成功')
    await fetchList()
  }
}

const handleInvite = () => {
  inviteForm.value = { phone: '' }
  inviteDialog.value = true
}

const submitInvite = async () => {
  if (!inviteForm.value.phone) {
    ElMessage.warning('请输入经纪人手机号')
    return
  }
  const res = await inviteCompanyMember({
    companyId: currentCompany.value.ID,
    phone: inviteForm.value.phone
  })
  if (res.code === 0) {
    ElMessage.success('邀请已发出')
    inviteDialog.value = false
    await fetchList()
    await fetchMembers(currentCompany.value)
  }
}

const handleRemoveMember = async (member) => {
  await ElMessageBox.confirm(
    `确定要将「${member.name}」移出「${currentCompany.value.name}」吗？`,
    '提示',
    { type: 'warning' }
  )
  const res = await removeCompanyMember({
    companyId: currentCompany.value.ID,
    userId: member.ID
  })
  if (res.code === 0) {
    ElMessage.success('移出成功')
    await fetchList()
    await fetchMembers(currentCompany.value)
  }
}

onMounted(fetchList)
</script>

<style lang="scss" scoped>
.company-page {
  display: flex;
  gap: 16px;
  height: calc(100vh - 180px);
  min-height: 520px;
}

.company-sidebar {
  width: 340px;
  flex-shrink: 0;
  background: #fff;
  border: 1px solid #ebeef5;
  border-radius: 6px;
  display: flex;
  flex-direction: column;
  overflow: hidden;
}

.sidebar-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  padding: 14px 16px;
  border-bottom: 1px solid #ebeef5;

  .sidebar-title {
    font-size: 15px;
    font-weight: 600;
    color: #303133;
  }
}

.sidebar-search {
  display: flex;
  gap: 8px;
  padding: 12px 12px 4px;

  .status-select {
    width: 110px;
    flex-shrink: 0;
  }
}

.sidebar-list {
  flex: 1;
  overflow-y: auto;
  padding: 8px;
}

.company-item {
  padding: 12px;
  border-radius: 6px;
  cursor: pointer;
  border: 1px solid transparent;
  transition: background 0.2s;

  &:hover {
    background: #f5f7fa;
  }

  &.active {
    background: #ecf5ff;
    border-color: #b3d8ff;
  }
}

.company-item-top {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 6px;

  .company-name {
    font-weight: 600;
    color: #303133;
    font-size: 14px;
  }

  .toggle-btn {
    padding: 0;
    font-size: 12px;
  }
}

.company-item-meta {
  font-size: 12px;
  color: #909399;
  line-height: 1.5;
}

.company-item-bottom {
  margin-top: 6px;
}

.sidebar-pagination {
  padding: 8px;
  border-top: 1px solid #ebeef5;
  display: flex;
  justify-content: center;
}

.company-detail {
  flex: 1;
  background: #fff;
  border: 1px solid #ebeef5;
  border-radius: 6px;
  padding: 20px;
  overflow-y: auto;
}

.detail-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 8px;

  .detail-title {
    font-size: 16px;
    font-weight: 600;
    color: #303133;
    display: flex;
    align-items: center;
    gap: 10px;

    .status-tag {
      font-weight: normal;
    }
  }
}

.detail-meta {
  font-size: 13px;
  color: #909399;
  margin-bottom: 16px;
}

.member-table {
  margin-top: 8px;
}

.form-tip {
  font-size: 12px;
  color: #909399;
  line-height: 1.5;
  margin-top: 4px;
}

.invite-tip {
  padding-left: 100px;
}
</style>
