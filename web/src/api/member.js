import service from '@/utils/request'

// 会员与收款列表（收款记录查询，按实际收款日期倒序）
// @Summary 收款记录查询
// @Router /house/membership/payment/list [post]
export const getMemberList = (data) => {
  return service({
    url: '/house/membership/payment/list',
    method: 'post',
    data
  })
}

// 商品配置列表（会员套餐 + 独立权益包），用于登记收款时选真实 productCode
// @Summary 商品配置列表
// @Router /house/membership/product/list [get]
export const getMembershipProducts = () => {
  return service({
    url: '/house/membership/product/list',
    method: 'get'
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

// 作废收款（对应列表里的「停用」）：不删记录，生成反向权益流水
// 后端 paymentCancelRequest：paymentId、reason 均为必填
// @Summary 作废线下收款
// @Router /house/membership/payment/cancel [post]
export const disableMember = (paymentId, reason = '后台停用会员') => {
  return service({
    url: '/house/membership/payment/cancel',
    method: 'post',
    data: {
      paymentId,
      reason
    }
  })
}

// 查看某个用户的会员权益明细（含各权益汇总与批次），供排查额度问题
// 列表里为每行补「剩余」时会批量调用，不挂全局 loading，避免整屏遮罩闪烁
// @Summary 查看某个用户的权益明细
// @Router /house/membership/user [get]
export const getMemberDetail = (userId) => {
  return service({
    url: '/house/membership/user',
    method: 'get',
    params: { userId },
    donNotShowLoading: true
  })
}
