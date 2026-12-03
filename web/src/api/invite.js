import service from '@/utils/request'

// @Summary 邀约列表（后台）
// @Param status query string 状态：pending_owner_auth / authorized / expired / failed / cancelled
// @Param inviterUserId query integer 邀约人 ID
// @Param resourceId query integer 房源 ID
// @Param start query string 发放开始日期 2006-01-02
// @Param end query string 发放结束日期 2006-01-02（含当日）
// @Param page query integer 页码
// @Param pageSize query integer 每页条数，上限 100
// @Router /house/invite/admin/list [get]
export const getInviteList = (params) => {
  return service({
    url: '/house/invite/admin/list',
    method: 'get',
    params
  })
}
