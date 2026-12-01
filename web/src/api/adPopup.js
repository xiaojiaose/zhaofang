import service from '@/utils/request'

// @Summary 弹窗版本列表（按版本倒序）
// @Param page query integer 页码
// @Param pageSize query integer 每页条数
// @Router /house/popup/list [get]
export const getAdPopup = (params) => {
  return service({
    url: '/house/popup/list',
    method: 'get',
    params
  })
}

// @Summary 保存弹窗版本（每次保存生成新版本）
// @Param data body {"title": "string","content": "string","images": [],"audience": [],"timesPerUser": 0}
// @Router /house/popup/save [post]
export const saveAdPopup = (data) => {
  return service({
    url: '/house/popup/save',
    method: 'post',
    data
  })
}

// @Summary 启用或停用弹窗版本（启用会自动停用其他版本）
// @Param data body {"id": 0,"enabled": true}
// @Router /house/popup/toggle [post]
export const toggleAdPopup = (data) => {
  return service({
    url: '/house/popup/toggle',
    method: 'post',
    data
  })
}
