import service from '@/utils/request'

// 会员与收款列表
export const getMemberList = (data) => {
  return service({
    url: '/member/list',
    method: 'post',
    data
  })
}

// 添加会员（后台登记线下收款并开通权益）
// @Summary 登记线下收款并开通权益
// @Router /house/membership/payment [post]
export const createMember = (data) => {
  return service({
    url: '/house/membership/payment',
    method: 'post',
    data
  })
}

// 根据手机号匹配经纪人档案
// @Summary 分页获取 saler 用户列表
// @Param data body {"page": 1,"pageSize": 20,"phone": "string"}
// @Router /user/getSaler [post]
export const matchMemberAgent = (phone) => {
  return service({
    url: '/user/getSaler',
    method: 'post',
    data: {
      page: 1,
      pageSize: 20,
      phone
    }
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
