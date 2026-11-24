<template>
  <div class="ad-page">
    <div class="ad-config">
      <div class="config-header">
        <div class="config-title">
          弹窗状态
          <el-tag :type="form.status === '弹出中' ? 'success' : 'info'" size="small">
            {{ form.status }}
          </el-tag>
        </div>
        <el-button :disabled="form.status !== '弹出中'" @click="handleClose">
          关闭弹窗
        </el-button>
      </div>

      <div class="field">
        <div class="field-label">弹出身份</div>
        <el-checkbox-group v-model="form.identities">
          <el-checkbox value="经纪人端" label="经纪人端" />
          <el-checkbox value="房东端" label="房东端" />
        </el-checkbox-group>
      </div>

      <div class="field">
        <div class="field-label">每人弹出次数</div>
        <div class="inline-row">
          <el-input-number v-model="form.timesPerUser" :min="0" style="width: 100px" />
          <span class="inline-hint">0 = 每次打开小程序都弹</span>
        </div>
      </div>

      <div class="field">
        <div class="field-label">弹窗标题</div>
        <el-input v-model="form.title" placeholder="请输入弹窗标题" />
      </div>

      <div class="field">
        <div class="field-label">弹窗内容（每行一条）</div>
        <el-input
          v-model="form.content"
          type="textarea"
          :rows="6"
          placeholder="每行一条内容"
        />
      </div>

      <div class="field">
        <div class="field-label">配图</div>
        <div class="inline-row">
          <el-input v-model="imageUrl" placeholder="图片链接，填好点添加" />
          <el-button type="primary" @click="handleAddImage">添加图片</el-button>
        </div>
        <div v-if="form.images.length" class="image-list">
          <div v-for="(img, index) in form.images" :key="index" class="image-item">
            <el-image :src="img" fit="cover" class="image-thumb" />
            <el-button link type="danger" @click="form.images.splice(index, 1)">
              移除
            </el-button>
          </div>
        </div>
        <div v-else class="field-hint">还没有配图，弹窗只显示文字</div>
      </div>

      <el-button type="primary" @click="handleSave">保存</el-button>
    </div>

    <div class="ad-preview">
      <div class="preview-header">
        <span class="preview-title">小程序端预览</span>
        <span class="preview-tip">改动后实时更新</span>
      </div>

      <div class="phone-frame">
        <div class="popup-card">
          <el-icon class="popup-close"><Close /></el-icon>
          <img v-if="form.images.length" :src="form.images[0]" class="popup-image" alt="" />
          <div class="popup-title">{{ form.title || '弹窗标题' }}</div>
          <ul class="popup-lines">
            <li v-for="(line, index) in contentLines" :key="index">{{ line }}</li>
          </ul>
          <el-button type="primary" class="popup-btn">我知道了</el-button>
        </div>
      </div>

      <div class="preview-meta">弹出身份：{{ identityText }} · {{ timesText }}</div>
    </div>
  </div>
</template>

<script setup>
import { ref, computed } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Close } from '@element-plus/icons-vue'
import { getAdPopup, saveAdPopup, closeAdPopup } from '@/api/adPopup'

defineOptions({ name: 'AdPopup' })

const form = ref({
  status: '弹出中',
  identities: [],
  timesPerUser: 1,
  title: '',
  content: '',
  images: []
})
const imageUrl = ref('')

const contentLines = computed(() =>
  form.value.content
    .split('\n')
    .map((line) => line.trim())
    .filter((line) => line)
)

const identityText = computed(() =>
  form.value.identities.length ? form.value.identities.join('、') : '未选择'
)

const timesText = computed(() =>
  form.value.timesPerUser > 0
    ? `每人弹 ${form.value.timesPerUser} 次`
    : '每次打开都弹'
)

const loadDetail = async () => {
  const res = await getAdPopup()
  if (res.code === 0 && res.data) {
    form.value = {
      status: res.data.status,
      identities: res.data.identities || [],
      timesPerUser: res.data.timesPerUser || 0,
      title: res.data.title || '',
      content: res.data.content || '',
      images: res.data.images || []
    }
  }
}

const handleAddImage = () => {
  const url = imageUrl.value.trim()
  if (!url) {
    ElMessage.warning('请输入图片链接')
    return
  }
  form.value.images.push(url)
  imageUrl.value = ''
}

const handleSave = async () => {
  if (!form.value.identities.length) {
    ElMessage.warning('请选择弹出身份')
    return
  }
  if (!form.value.title) {
    ElMessage.warning('请输入弹窗标题')
    return
  }
  const res = await saveAdPopup({ ...form.value })
  if (res.code === 0) {
    ElMessage.success('保存成功')
    loadDetail()
  }
}

const handleClose = async () => {
  await ElMessageBox.confirm('确定要关闭弹窗吗？关闭后用户将不再看到该弹窗。', '提示', {
    confirmButtonText: '确定',
    cancelButtonText: '取消',
    type: 'warning'
  })
  const res = await closeAdPopup()
  if (res.code === 0) {
    ElMessage.success('已关闭弹窗')
    loadDetail()
  }
}

loadDetail()
</script>

<style lang="scss" scoped>
.ad-page {
  display: flex;
  gap: 16px;
  align-items: flex-start;
}

.ad-config {
  flex: 0 0 560px;
  background: #fff;
  border: 1px solid #ebeef5;
  border-radius: 6px;
  padding: 16px;
}

.config-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  padding-bottom: 14px;
  border-bottom: 1px solid #ebeef5;
  margin-bottom: 16px;
}

.config-title {
  font-size: 14px;
  color: #303133;
  display: flex;
  align-items: center;
  gap: 8px;
}

.field {
  margin-bottom: 18px;
}

.field-label {
  font-size: 13px;
  font-weight: 500;
  color: #303133;
  margin-bottom: 8px;
}

.field-hint {
  font-size: 12px;
  color: #909399;
  margin-top: 6px;
}

.inline-row {
  display: flex;
  align-items: center;
  gap: 12px;
}

.inline-hint {
  font-size: 12px;
  color: #909399;
}

.image-list {
  margin-top: 10px;
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.image-item {
  display: flex;
  align-items: center;
  gap: 12px;
}

.image-thumb {
  width: 120px;
  height: 60px;
  border-radius: 4px;
  border: 1px solid #ebeef5;
}

.ad-preview {
  flex: 1;
  background: #fff;
  border: 1px solid #ebeef5;
  border-radius: 6px;
  padding: 16px;
}

.preview-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  padding-bottom: 14px;
  border-bottom: 1px solid #ebeef5;
  margin-bottom: 16px;
}

.preview-title {
  font-size: 14px;
  font-weight: 600;
  color: #303133;
}

.preview-tip {
  font-size: 12px;
  color: #909399;
}

.phone-frame {
  background: #1e1e1e;
  border-radius: 16px;
  padding: 30px 24px;
  display: flex;
  justify-content: center;
}

.popup-card {
  position: relative;
  width: 100%;
  max-width: 540px;
  background: #fff;
  border-radius: 8px;
  padding: 22px 20px 18px;
}

.popup-close {
  position: absolute;
  top: 12px;
  right: 12px;
  color: #c0c4cc;
  cursor: pointer;
}

.popup-image {
  width: 100%;
  border-radius: 6px;
  margin-bottom: 12px;
  display: block;
}

.popup-title {
  font-size: 17px;
  font-weight: 600;
  color: #303133;
  margin-bottom: 12px;
}

.popup-lines {
  margin: 0 0 18px;
  padding: 0;
  list-style: none;

  li {
    position: relative;
    padding-left: 12px;
    font-size: 13px;
    color: #606266;
    line-height: 2;
  }

  li::before {
    content: '·';
    position: absolute;
    left: 0;
    color: #606266;
  }
}

.popup-btn {
  width: 100%;
}

.preview-meta {
  margin-top: 12px;
  font-size: 12px;
  color: #909399;
}
</style>
