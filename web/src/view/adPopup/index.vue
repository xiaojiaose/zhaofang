<template>
  <div class="ad-page">
    <div class="ad-config">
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
        <div class="field-label">配图（仅一张）</div>
        <div v-if="form.images.length" class="image-list">
          <div class="image-item">
            <el-image
              :src="form.images[0]"
              fit="cover"
              class="image-thumb"
              :preview-src-list="form.images"
              preview-teleported
            />
            <el-button link type="danger" @click="handleRemoveImage">移除</el-button>
          </div>
          <div class="field-hint">已添加 1 张配图，要更换请先移除</div>
        </div>
        <template v-else>
          <div class="inline-row image-row">
            <el-input
              v-model="imageUrl"
              class="url-input"
              placeholder="粘贴图片链接，或点右侧本地上传"
            />
            <el-button type="primary" @click="handleAddImage">添加链接</el-button>
            <el-upload
              ref="uploadRef"
              class="upload-inline"
              :show-file-list="false"
              :auto-upload="false"
              :on-change="handleUploadImage"
              accept="image/*"
            >
              <el-button :loading="uploading">本地上传</el-button>
            </el-upload>
          </div>
          <div class="field-hint">链接与本地上传二选一，只能添加一张；不加则弹窗只显示文字</div>
        </template>
      </div>

      <div class="save-row">
        <div class="save-actions">
          <el-checkbox v-model="autoEnable">保存后立即启用</el-checkbox>
          <el-button link type="primary" @click="handleResetForm">清空表单</el-button>
          <el-button type="primary" class="save-btn" @click="handleSave">保存</el-button>
        </div>
        <div class="field-hint">每次保存都会生成新版本；需要改历史版本可点右侧「载入」</div>
      </div>
    </div>

    <div class="ad-preview">
      <div class="preview-header">
        <span class="preview-title">小程序端预览</span>
      </div>

      <div class="phone-frame">
        <div class="popup-card">
          <div class="popup-close">
            <el-icon><Close /></el-icon>
          </div>
          <div class="popup-title">{{ form.title || '弹窗标题' }}</div>
          <img v-if="form.images.length" :src="form.images[0]" class="popup-image" alt="" />
          <ul v-if="contentLines.length" class="popup-lines">
            <li v-for="(line, index) in contentLines" :key="index">{{ line }}</li>
          </ul>
          <div class="popup-footer">
            <span class="popup-btn">我知道了</span>
          </div>
        </div>
      </div>

      <div class="preview-meta">弹出身份：{{ identityText }} · {{ timesText }}</div>

      <div class="version-block">
        <div class="preview-header version-header">
          <span class="preview-title">版本历史</span>
          <span class="preview-tip">同一时间只有一个版本在投</span>
        </div>
        <el-table
          v-loading="listLoading"
          :data="versions"
          size="small"
          border
          empty-text="还没有保存过弹窗"
        >
          <el-table-column label="版本" width="80">
            <template #default="scope">v{{ scope.row.version }}</template>
          </el-table-column>
          <el-table-column label="标题" min-width="140">
            <template #default="scope">
              {{ scope.row.title || '-' }}
            </template>
          </el-table-column>
          <el-table-column label="受众" min-width="120">
            <template #default="scope">
              {{ audienceText(scope.row.audience) }}
            </template>
          </el-table-column>
          <el-table-column label="每人次数" width="90">
            <template #default="scope">
              {{ scope.row.timesPerUser > 0 ? scope.row.timesPerUser : '不限' }}
            </template>
          </el-table-column>
          <el-table-column label="状态" width="90">
            <template #default="scope">
              <el-tag :type="scope.row.enabled ? 'success' : 'info'" size="small">
                {{ scope.row.enabled ? '弹出中' : '未启用' }}
              </el-tag>
            </template>
          </el-table-column>
          <el-table-column prop="createdAt" label="创建时间" min-width="150" />
          <el-table-column label="操作" width="140">
            <template #default="scope">
              <el-button link type="primary" @click="applyVersion(scope.row)">
                载入
              </el-button>
              <el-button
                link
                :type="scope.row.enabled ? 'danger' : 'success'"
                @click="handleToggle(scope.row)"
              >
                {{ scope.row.enabled ? '停用' : '启用' }}
              </el-button>
            </template>
          </el-table-column>
        </el-table>
        <div v-if="total > versions.length" class="version-more">
          共 {{ total }} 个版本，仅展示最近 {{ versions.length }} 个
        </div>
      </div>
    </div>
  </div>
</template>

<script setup>
import { ref, computed, onMounted } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Close } from '@element-plus/icons-vue'
import dayjs from 'dayjs'
import { getAdPopup, saveAdPopup, toggleAdPopup } from '@/api/adPopup'
import { uploadFile } from '@/api/center'

defineOptions({ name: 'AdPopup' })

// 表单初始态：身份不勾选、次数 1、标题与内容为空、无配图
const createEmptyForm = () => ({
  identities: [],
  timesPerUser: 1,
  title: '',
  content: '',
  images: []
})
const form = ref(createEmptyForm())
const imageUrl = ref('')
const uploadRef = ref(null)
const uploading = ref(false)
const autoEnable = ref(true)

const versions = ref([])
const listLoading = ref(false)
const total = ref(0)

// 后端受众是单个字符串，取值与实名接口的身份枚举一致：agent / landlord（全部为 all）
const audienceLabels = { agent: '经纪人端', saler: '经纪人端', broker: '经纪人端', landlord: '房东端' }
const audienceCodes = { 经纪人端: 'agent', 房东端: 'landlord' }
const AUDIENCE_ALL = 'all'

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

// 后端字段命名不统一（camelCase / PascalCase / snake_case），统一按小写去分隔符匹配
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

// 有些接口把正文放在嵌套对象里（如 config / data），把一层嵌套摊平后一起取
const flattenItem = (item = {}) => {
  const nested = {}
  const top = {}
  Object.keys(item).forEach((key) => {
    const val = item[key]
    if (val && typeof val === 'object' && !Array.isArray(val)) {
      Object.keys(val).forEach((inner) => {
        const innerVal = val[inner]
        if (innerVal !== null) {
          nested[normalizeKey(inner)] = innerVal
        }
      })
    } else {
      top[normalizeKey(key)] = val
    }
  })
  return { ...nested, ...top }
}

const toStringArray = (raw) => {
  if (Array.isArray(raw)) return raw.filter(Boolean).map(String)
  if (raw === undefined || raw === null) return []
  const text = String(raw).trim()
  if (!text) return []
  if (text.startsWith('[')) {
    try {
      const parsed = JSON.parse(text)
      if (Array.isArray(parsed)) return parsed.filter(Boolean).map(String)
    } catch {
      // 不是合法 JSON，按换行文本处理
    }
  }
  return text
    .split('\n')
    .map((line) => line.trim())
    .filter(Boolean)
}

const toImageList = (raw) => {
  if (!raw) return []
  if (Array.isArray(raw)) return raw.filter(Boolean).map(String)
  const text = String(raw).trim()
  if (!text) return []
  if (text.startsWith('[')) {
    try {
      const parsed = JSON.parse(text)
      if (Array.isArray(parsed)) return parsed.filter(Boolean).map(String)
    } catch {
      // 不是合法 JSON，按逗号串处理
    }
  }
  return text
    .split(',')
    .map((item) => item.trim())
    .filter(Boolean)
}

const formatTime = (val) => {
  if (!val) return '-'
  if (typeof val === 'number') {
    return dayjs(val < 1e12 ? val * 1000 : val).format('YYYY-MM-DD HH:mm')
  }
  const parsed = dayjs(val)
  return parsed.isValid() ? parsed.format('YYYY-MM-DD HH:mm') : val
}

const toAudienceLabels = (audience) => {
  const raw = Array.isArray(audience)
    ? audience
    : audience
      ? String(audience).split(',')
      : []
  const list = raw.map((item) => String(item).trim()).filter((item) => item)
  if (list.includes(AUDIENCE_ALL)) return ['经纪人端', '房东端']
  return list.map((item) => audienceLabels[item] || item)
}

// 界面勾选 → 后端受众字符串
const toAudienceValue = (labels) => {
  if (labels.length >= 2) return AUDIENCE_ALL
  if (!labels.length) return AUDIENCE_ALL
  return audienceCodes[labels[0]] || labels[0]
}

const audienceText = (audience) => {
  if (!audience || String(audience) === AUDIENCE_ALL) return '全部'
  const labels = toAudienceLabels(audience)
  return labels.length ? labels.join('、') : '全部'
}

// 正文在库里存成 contentJson 字符串：{"lines":["..."],"images":["..."]}
const parseContentJson = (raw) => {
  if (!raw) return { lines: [], images: [] }
  if (typeof raw === 'object') {
    return {
      lines: toStringArray(pick(raw, ['lines', 'content', 'items'])),
      images: toImageList(pick(raw, ['images', 'imgs', 'pics']))
    }
  }
  const text = String(raw).trim()
  if (!text) return { lines: [], images: [] }
  if (text.startsWith('{')) {
    try {
      const parsed = JSON.parse(text)
      return {
        lines: toStringArray(pick(parsed, ['lines', 'content', 'items'])),
        images: toImageList(pick(parsed, ['images', 'imgs', 'pics']))
      }
    } catch {
      // 不是合法 JSON，按纯文本处理
    }
  }
  return { lines: toStringArray(text), images: [] }
}

const normalizeVersion = (item = {}) => {
  const flat = flattenItem(item)
  const cfg = parseContentJson(pick(flat, ['contentJson', 'contentConfig'], ''))
  let lines = cfg.lines
  if (!lines.length) lines = toStringArray(pick(flat, ['content', 'lines', 'text'], ''))
  let images = cfg.images
  if (!images.length) images = toImageList(pick(flat, ['images', 'imageUrls', 'imgs', 'pics'], []))
  if (!images.length) {
    const single = pick(flat, ['image', 'cover', 'pic'], '')
    if (single) images = toImageList(single)
  }

  const rawEnabled = pick(flat, ['enabled', 'status', 'enable'], false)
  const enabled =
    rawEnabled === true ||
    rawEnabled === 1 ||
    rawEnabled === '1' ||
    rawEnabled === 'true' ||
    rawEnabled === 'active' ||
    rawEnabled === 'enabled'

  return {
    ID: pick(flat, ['id'], ''),
    version: pick(flat, ['version', 'id'], '-'),
    enabled,
    audience: pick(flat, ['audience', 'audiences', 'identities'], []),
    timesPerUser:
      Number(
        pick(flat, ['maxShowCount', 'timesPerUser', 'displayTimes', 'times', 'maxTimes'], 0)
      ) || 0,
    title: String(pick(flat, ['title', 'popupTitle', 'name'], '') || ''),
    content: lines.join('\n'),
    images,
    createdAt: formatTime(pick(flat, ['createdAt', 'createTime', 'created']))
  }
}

const applyVersion = (item) => {
  form.value = {
    identities: toAudienceLabels(item.audience),
    timesPerUser: item.timesPerUser,
    title: item.title,
    content: item.content,
    // 配图只保留一张，历史版本若存了多张也只载入第一张
    images: item.images.slice(0, 1)
  }
}

const handleResetForm = () => {
  form.value = createEmptyForm()
  imageUrl.value = ''
}

const fetchVersions = async () => {
  listLoading.value = true
  try {
    const res = await getAdPopup({ page: 1, pageSize: 20 })
    if (res.code === 0) {
      versions.value = (res.data?.list || []).map(normalizeVersion)
      total.value = Number(res.data?.total) || versions.value.length
    }
  } finally {
    listLoading.value = false
  }
}

// 配图只允许一张：链接与本地上传二选一，写入时统一覆盖
const MAX_IMAGES = 1

const handleAddImage = () => {
  if (form.value.images.length >= MAX_IMAGES) {
    ElMessage.warning('只能添加一张配图，请先移除当前图片')
    return
  }
  const url = imageUrl.value.trim()
  if (!url) {
    ElMessage.warning('请输入图片链接')
    return
  }
  form.value.images = [url]
  imageUrl.value = ''
}

const handleRemoveImage = () => {
  form.value.images = []
  imageUrl.value = ''
}

// 本地上传：先传到 OSS 拿 url，之后与链接图一样存进 images，保存时统一提交
const MAX_IMAGE_SIZE = 10 * 1024 * 1024

const handleUploadImage = async (file) => {
  const raw = file?.raw
  if (!raw) return
  if (form.value.images.length >= MAX_IMAGES) {
    ElMessage.warning('只能添加一张配图，请先移除当前图片')
    uploadRef.value?.clearFiles()
    return
  }
  if (!String(raw.type || '').startsWith('image/')) {
    ElMessage.warning('只能上传图片文件')
    uploadRef.value?.clearFiles()
    return
  }
  if (raw.size > MAX_IMAGE_SIZE) {
    ElMessage.warning('图片不能超过 10MB')
    uploadRef.value?.clearFiles()
    return
  }
  uploading.value = true
  try {
    const payload = new FormData()
    payload.append('file', raw)
    const res = await uploadFile(payload)
    if (res.code === 0 && res.data?.url) {
      form.value.images = [res.data.url]
      imageUrl.value = ''
      ElMessage.success('上传成功')
    } else {
      ElMessage.error(res.msg || '上传失败')
    }
  } catch {
    ElMessage.error('上传失败')
  } finally {
    uploading.value = false
    // 清空内部文件列表，否则重复选同一个文件不会再触发 change
    uploadRef.value?.clearFiles()
  }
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
  // 后端把正文拆成 lines / images 两个数组存，返回时再拼成 contentJson 字符串
  const lines = form.value.content
    .split('\n')
    .map((line) => line.trim())
    .filter((line) => line)
  const payload = {
    title: form.value.title.trim(),
    lines,
    images: form.value.images,
    // 界面中文 ↔ 后端受众字符串（all / agent / landlord）
    audience: toAudienceValue(form.value.identities),
    // 0 是合法值（每次打开都弹），不要用 || 1 兜底
    maxShowCount: Math.max(0, Math.floor(Number(form.value.timesPerUser) || 0))
  }
  const res = await saveAdPopup(payload)
  if (res.code !== 0) return

  if (autoEnable.value) {
    let newId = pick(res.data || {}, ['ID', 'id'])
    if (!newId) {
      await fetchVersions()
      newId = versions.value[0]?.ID
    }
    if (newId) {
      await toggleAdPopup({ id: newId, enabled: true })
    }
  }
  ElMessage.success('已保存为新版本')
  await fetchVersions()
}

const handleToggle = async (version) => {
  const next = !version.enabled
  if (!next) {
    await ElMessageBox.confirm(
      `停用后小程序将不再弹出（版本 v${version.version}），确定停用吗？`,
      '提示',
      { confirmButtonText: '确定', cancelButtonText: '取消', type: 'warning' }
    )
  }
  const res = await toggleAdPopup({ id: version.ID, enabled: next })
  if (res.code === 0) {
    ElMessage.success(next ? '已启用' : '已停用')
    await fetchVersions()
  }
}

onMounted(fetchVersions)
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

// 配图行：链接输入占满剩余宽度，本地上传按钮跟在后面；窄屏自动换行
.image-row {
  flex-wrap: wrap;

  .url-input {
    flex: 1;
    min-width: 180px;
  }

  .upload-inline {
    display: inline-flex;
    align-items: center;
  }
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

.save-row {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 6px;
  padding-top: 14px;
  border-top: 1px solid #ebeef5;

  .save-actions {
    display: flex;
    align-items: center;
    gap: 12px;
    width: 100%;
  }

  .save-btn {
    margin-left: auto;
    min-width: 88px;
  }

  .field-hint {
    margin-top: 0;
  }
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
  background: #dcdcdc;
  border-radius: 16px;
  padding: 26px 22px;
  display: flex;
  justify-content: center;
}

.popup-card {
  position: relative;
  width: 100%;
  max-width: 320px;
  background: #fff;
  border-radius: 12px;
  padding: 18px 16px 6px;
  box-shadow: 0 8px 24px rgba(0, 0, 0, 0.12);
}

.popup-close {
  position: absolute;
  top: 14px;
  right: 14px;
  width: 24px;
  height: 24px;
  border-radius: 50%;
  background: #f2f2f2;
  color: #999;
  font-size: 12px;
  display: flex;
  align-items: center;
  justify-content: center;
  cursor: pointer;
}

.popup-image {
  width: 100%;
  /* 小程序里写死 320rpx，按 750rpx = 375px 折算约 160px */
  height: 160px;
  object-fit: cover;
  background: #f5f5f5;
  border-radius: 8px;
  margin-bottom: 12px;
  display: block;
}

.popup-title {
  font-size: 17px;
  font-weight: 600;
  color: #111;
  line-height: 1.4;
  margin-bottom: 12px;
  padding-right: 30px;
}

.popup-lines {
  margin: 0 0 14px;
  padding: 4px 12px;
  list-style: none;
  background: #f7f7f7;
  border-radius: 8px;

  li {
    position: relative;
    padding-left: 10px;
    font-size: 13px;
    color: #666;
    line-height: 26px;
    word-break: break-all;
  }

  li::before {
    content: '·';
    position: absolute;
    left: 0;
    color: #999;
  }
}

.popup-footer {
  border-top: 1px solid #f0f0f0;
  padding: 12px 2px 10px;
}

.popup-btn {
  font-size: 14px;
  font-weight: 500;
  color: #07c160;
  cursor: pointer;

  &:hover {
    opacity: 0.8;
  }
}

.preview-meta {
  margin-top: 12px;
  font-size: 12px;
  color: #909399;
}

.version-block {
  margin-top: 24px;
}

.version-header {
  margin-bottom: 12px;
}

.version-more {
  margin-top: 8px;
  font-size: 12px;
  color: #909399;
}
</style>
