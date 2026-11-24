import service from '@/utils/request'

// 获取弹窗广告配置
export const getAdPopup = () => {
  return service({
    url: '/adPopup/detail',
    method: 'post'
  })
}

// 保存弹窗广告配置
export const saveAdPopup = (data) => {
  return service({
    url: '/adPopup/save',
    method: 'post',
    data
  })
}

// 关闭弹窗
export const closeAdPopup = () => {
  return service({
    url: '/adPopup/close',
    method: 'post'
  })
}
