import service from '@/utils/request'

export const getMembershipGrantList = (data) => {
  return service({
    url: '/house/membership/list',
    method: 'post',
    data
  })
}

export const disableMembershipGrant = (data) => {
  return service({
    url: '/house/membership/disable',
    method: 'post',
    data
  })
}
