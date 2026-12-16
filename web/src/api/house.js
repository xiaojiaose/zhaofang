import service from '@/utils/request'
// @Summary 房源审核列表
// @Produce  application/json
// @Param data body {"approvalStatus": "string","desc": true,"keyword": "string","orderKey": "string","page": 0,"pageSize": 0,"phone": "string","xiaoquId": 0}
// @Router /house/list [post]
export const getHouseList = (data) => {
  return service({
    url: '/house/list',
    method: 'post',
    data: data
  })
}

// @Summary 后台房东直租房源审核列表
// @Description 服务端固定筛选 source_type=landlord_direct 后再分页
// @Produce  application/json
// @Param data body {"approvalStatus": "string","page": 0,"pageSize": 0,"phone": "string","xiaoquId": 0,"updatedAtStart": "","updatedAtLast": ""}
// @Router /house/landlordDirect/list [post]
export const getLandlordDirectList = (data) => {
  return service({
    url: '/house/landlordDirect/list',
    method: 'post',
    data: data
  })
}

// @Summary 后台房东直租房源全部列表
// @Description 服务端固定筛选 source_type=landlord_direct，返回全状态房源（入参 SearchNameResource）
// @Produce  application/json
// @Param data body {"approvalStatus": "string","hasPic": "string","isPromoted": "string","keyword": "string","page": 0,"pageSize": 0,"xiaoquId": 0,"updatedAtStart": "","updatedAtLast": ""}
// @Router /house/landlordDirect/all [post]
export const getLandlordDirectAllList = (data) => {
  return service({
    url: '/house/landlordDirect/all',
    method: 'post',
    data: data
  })
}

// @Summary 标记房东直租房源是否已添加房东微信
// @Produce  application/json
// @Param data body {"resourceId": 0,"added": true}
// @Router /house/landlordDirect/addWechat [post]
export const markLandlordDirectWechat = (data) => {
  return service({
    url: '/house/landlordDirect/addWechat',
    method: 'post',
    data: data
  })
}

// @Summary 房源上下架
// @Produce  application/json
// @Param data body {"ids": [0],"state": 0}
// @Router /house/changeState [post]
export const changeHouseState = (data) => {
  return service({
    url: '/house/state',
    method: 'post',
    data: data
  })
}

export const createHouse = (data) => { //筛选用到的筛选项
  return service({
    url: '/house/create',
    method: 'post',
    data: data
  })
}

export const getHouseListMy = (data) => { //经纪人自己创建的房源列表
  return service({
    url: '/house/my',
    method: 'post',
    data: data
  })
}

export const batchPass = (data) => { //批量审核通过
  return service({
    url: '/house/approvalState',
    method: 'post',
    data: data
  })
}

export const deleteHouse = (id) => {
  return service({
    url: '/house/del',
    method: 'post',
    data: {
      id: id
    }
  })
}

export const editHouse = (data) => {
  return service({
    url: '/house/edit',
    method: 'post',
    data: data
  })
}

export const batchUploadHouse = (data) => {
  return service({
    url: '/house/batchUpload',
    method: 'post',
    data,
    headers: {
      'Content-Type': 'multipart/form-data'
    }
  })
}


