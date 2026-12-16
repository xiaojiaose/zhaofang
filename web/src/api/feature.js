import service from '@/utils/request'

// 查询全部功能开关（数据库缺失的键由后端用默认值补齐，列表总是完整的）
// @Summary [本期新增] 查询功能开关
// @Router /house/feature/list [get]
export const getFeatureList = () => {
  return service({
    url: '/house/feature/list',
    method: 'get'
  })
}

// 修改功能开关。enabled 必须是布尔值，漏传会被当成关闭
// @Summary [本期新增] 修改功能开关
// @Router /house/feature/toggle [post]
export const toggleFeature = (key, enabled) => {
  return service({
    url: '/house/feature/toggle',
    method: 'post',
    data: { key, enabled }
  })
}
