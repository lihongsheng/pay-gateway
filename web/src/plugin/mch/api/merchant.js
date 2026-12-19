import request from '@/utils/request'

const base = '/private/v1/system/mch'

export const mchList = (params) => request.get(base + '/list', { params })
export const mchCreate = (data) => request.post(base, data)
export const mchUpdate = (data) => request.put(base, data)
export const mchDetail = (id) => request.get(base + '/' + id)
export const mchDetailByNo = (mchNo) => request.get(base + '/no/' + mchNo)
export const mchChangeStatus = (data) => request.put(base + '/status', data)
