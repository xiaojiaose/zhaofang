import service from '@/utils/request'

// 获取公司列表（含成员）
export const getCompanyList = () => {
  return service({
    url: '/company/list',
    method: 'post'
  })
}

// 新增公司
export const createCompany = (data) => {
  return service({
    url: '/company/create',
    method: 'post',
    data
  })
}

// 启用/停用公司
export const toggleCompanyStatus = (data) => {
  return service({
    url: '/company/toggle',
    method: 'post',
    data
  })
}

// 邀请经纪人加入公司
export const inviteCompanyMember = (data) => {
  return service({
    url: '/company/invite',
    method: 'post',
    data
  })
}

// 移出公司成员
export const removeCompanyMember = (data) => {
  return service({
    url: '/company/removeMember',
    method: 'post',
    data
  })
}
