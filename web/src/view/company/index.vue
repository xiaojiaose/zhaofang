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

      <div class="sidebar-list">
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
              {{ item.status === '正常' ? '停用' : '启用' }}
            </el-button>
          </div>
          <div class="company-item-meta">
            管理员 {{ item.adminName }} · {{ item.adminPhone }} · {{ item.memberCount }} 人 · 创建
          </div>
          <div class="company-item-time">{{ item.createdAt }}</div>
        </div>

        <el-empty
          v-if="companyList.length === 0"
          description="暂无公司"
          :image-size="80"
        />
      </div>
    </div>

    <div class="company-detail">
      <template v-if="currentCompany">
        <div class="detail-header">
          <div class="detail-title">
            {{ currentCompany.name }}
            <el-tag
              :type="currentCompany.status === '正常' ? 'success' : 'info'"
              size="small"
              class="status-tag"
            >
              {{ currentCompany.status }}
            </el-tag>
          </div>
          <el-button type="primary" plain @click="handleInvite">
            邀请经纪人加入
          </el-button>
        </div>

        <div class="detail-meta">
          管理员：{{ currentCompany.adminName }} · {{ currentCompany.adminPhone }}
          &nbsp;&nbsp;|&nbsp;&nbsp;
          成员：{{ currentCompany.memberCount }} 人
          &nbsp;&nbsp;|&nbsp;&nbsp;
          创建：{{ currentCompany.createdAt }}
        </div>

        <el-table :data="currentCompany.members" border stripe class="member-table">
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
      <el-form :model="createForm" label-width="100px">
        <el-form-item label="公司名称">
          <el-input v-model="createForm.name" placeholder="请输入公司名称" />
        </el-form-item>
        <el-form-item label="管理员姓名">
          <el-input v-model="createForm.adminName" placeholder="请输入管理员姓名" />
        </el-form-item>
        <el-form-item label="管理员手机号">
          <el-input v-model="createForm.adminPhone" placeholder="请输入管理员手机号" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="createDialog = false">取消</el-button>
        <el-button type="primary" @click="submitCreate">确定</el-button>
      </template>
    </el-dialog>

    <!-- 邀请经纪人 -->
    <el-dialog v-model="inviteDialog" title="邀请经纪人" width="420px">
      <el-form :model="inviteForm" label-width="100px">
        <el-form-item label="经纪人姓名">
          <el-input v-model="inviteForm.name" placeholder="请输入经纪人姓名" />
        </el-form-item>
        <el-form-item label="经纪人手机号">
          <el-input v-model="inviteForm.phone" placeholder="请输入经纪人手机号" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="inviteDialog = false">取消</el-button>
        <el-button type="primary" @click="submitInvite">确定</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup>
import { ref, onMounted } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Plus } from '@element-plus/icons-vue'
import {
  getCompanyList,
  createCompany,
  toggleCompanyStatus,
  removeCompanyMember,
  inviteCompanyMember
} from '@/api/company'

defineOptions({ name: 'Company' })

const companyList = ref([])
const currentCompany = ref(null)

const createDialog = ref(false)
const createForm = ref({ name: '', adminName: '', adminPhone: '' })

const inviteDialog = ref(false)
const inviteForm = ref({ name: '', phone: '' })

const fetchList = async () => {
  const res = await getCompanyList()
  if (res.code === 0) {
    companyList.value = res.data?.list || res.data || []
    // 保持当前选中或默认选中第一条
    if (companyList.value.length > 0) {
      const stillExists = currentCompany.value
        ? companyList.value.find((c) => c.ID === currentCompany.value.ID)
        : null
      currentCompany.value = stillExists || companyList.value[0]
    } else {
      currentCompany.value = null
    }
  }
}

const selectCompany = (item) => {
  currentCompany.value = item
}

const handleCreate = () => {
  createForm.value = { name: '', adminName: '', adminPhone: '' }
  createDialog.value = true
}

const submitCreate = async () => {
  if (!createForm.value.name || !createForm.value.adminName || !createForm.value.adminPhone) {
    ElMessage.warning('请填写完整信息')
    return
  }
  const res = await createCompany(createForm.value)
  if (res.code === 0) {
    ElMessage.success('创建成功')
    createDialog.value = false
    await fetchList()
  }
}

const handleToggleStatus = async (item) => {
  const next = item.status === '正常' ? '停用' : '正常'
  await ElMessageBox.confirm(`确定要${next}「${item.name}」吗？`, '提示', {
    type: 'warning'
  })
  const res = await toggleCompanyStatus({ id: item.ID, status: next })
  if (res.code === 0) {
    ElMessage.success('操作成功')
    await fetchList()
  }
}

const handleInvite = () => {
  inviteForm.value = { name: '', phone: '' }
  inviteDialog.value = true
}

const submitInvite = async () => {
  if (!inviteForm.value.name) {
    ElMessage.warning('请输入经纪人姓名')
    return
  }
  if (!inviteForm.value.phone) {
    ElMessage.warning('请输入经纪人手机号')
    return
  }
  const res = await inviteCompanyMember({
    id: currentCompany.value.ID,
    name: inviteForm.value.name,
    phone: inviteForm.value.phone
  })
  if (res.code === 0) {
    ElMessage.success('邀请成功')
    inviteDialog.value = false
    await fetchList()
  }
}

const handleRemoveMember = async (member) => {
  await ElMessageBox.confirm(
    `确定要将「${member.name}」移出「${currentCompany.value.name}」吗？`,
    '提示',
    { type: 'warning' }
  )
  const res = await removeCompanyMember({
    id: currentCompany.value.ID,
    memberId: member.ID
  })
  if (res.code === 0) {
    ElMessage.success('移出成功')
    await fetchList()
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
  width: 320px;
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

.company-item-time {
  font-size: 12px;
  color: #c0c4cc;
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
</style>
