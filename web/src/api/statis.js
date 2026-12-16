import service from '@/utils/request'

export const getStatis = (params) => {
  return service({
    url: '/house/statis/view',
    method: 'get',
    params
  })
}

export const getVisitList = (data) => {
  return service({
    url: '/house/statis/visit',
    method: 'post',
    data
  })
}

// post /api/statis/list
export const getPostList = (data) => {
  return service({
    url: '/house/statis/list',
    method: 'post',
    data
  })
}

// 数据中心统计（新增接口）：{ start, end }，格式 YYYY-MM-DD，闭区间
export const getDashboard = (data) => {
  return service({
    url: '/house/statistics/dashboard',
    method: 'post',
    data
  })
}
