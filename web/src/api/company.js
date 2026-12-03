import service from '@/utils/request'

// @Summary 公司列表（后台）
// @Param keyword query string 公司名模糊匹配
// @Param status query string 状态，空=全部（active/disabled）
// @Param page query integer 页码
// @Param pageSize query integer 每页条数，上限 100
// @Router /house/company/admin/list [get]
export const getCompanyList = (params) => {
  return service({
    url: '/house/company/admin/list',
    method: 'get',
    params
  })
}

// @Summary 后台查看公司成员
// @Param companyId query integer 公司 ID
// @Router /house/company/admin/members [get]
export const getCompanyMembers = (companyId) => {
  return service({
    url: '/house/company/admin/members',
    method: 'get',
    params: { companyId }
  })
}

// @Summary 后台新增公司
// @Param data body {"name": "string","ownerPhone": "string","ownerUserId": 0}
// @Router /house/company/admin/create [post]
export const createCompany = (data) => {
  return service({
    url: '/house/company/admin/create',
    method: 'post',
    data
  })
}

// @Summary 后台启用或停用公司
// @Param data body {"companyId": 0,"status": "active"}
// @Router /house/company/admin/status [post]
export const toggleCompanyStatus = (data) => {
  return service({
    url: '/house/company/admin/status',
    method: 'post',
    data
  })
}

// @Summary 后台发起公司成员邀请
// @Param data body {"companyId": 0,"phone": "string","userId": 0}
// @Router /house/company/admin/member/invite [post]
export const inviteCompanyMember = (data) => {
  return service({
    url: '/house/company/admin/member/invite',
    method: 'post',
    data
  })
}

// @Summary 后台移除公司成员
// @Param data body {"companyId": 0,"phone": "string","userId": 0}
// @Router /house/company/admin/member/remove [post]
export const removeCompanyMember = (data) => {
  return service({
    url: '/house/company/admin/member/remove',
    method: 'post',
    data
  })
}
