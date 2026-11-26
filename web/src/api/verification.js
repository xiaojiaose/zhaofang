import service from '@/utils/request'

// @Summary 实名认证记录列表
// @Produce  application/json
// @Param data body {"page":0,"pageSize":0,"phone":"string"}
// @Router /verification/list [post]
export const getVerificationList = (data) => {
  return service({
    url: '/house/identity/admin/list',
    method: 'get',
    params: data
  })
}

// @Summary 删除实名认证记录
// @Produce  application/json
// @Param data body {"id":0}
// @Router /verification/delete [post]
export const deleteVerification = (id) => {
  return service({
    url: '/verification/delete',
    method: 'post',
    data: {
      id: id
    }
  })
}
