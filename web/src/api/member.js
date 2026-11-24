import service from '@/utils/request'

// 会员与收款列表
export const getMemberList = (data) => {
  return service({
    url: '/member/list',
    method: 'post',
    data
  })
}

// 添加会员
export const createMember = (data) => {
  return service({
    url: '/member/create',
    method: 'post',
    data
  })
}

// 根据手机号匹配经纪人档案
export const matchMemberAgent = (phone) => {
  return service({
    url: '/member/matchAgent',
    method: 'post',
    data: { phone }
  })
}

// 停用会员
export const disableMember = (id) => {
  return service({
    url: '/member/disable',
    method: 'post',
    data: { id }
  })
}
