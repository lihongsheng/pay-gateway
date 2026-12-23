import request from '@/utils/request'

const root = '/private/v1/plugin/risk'
export const schema = () => request.get(root + '/schema').then(r => r.data)
export const policies = () => request.get(root + '/rule/search').then(r => r.data)
export const save = data => request.post(root + '/rule', data)
export const toggle = ({ id, version, enabled }) => request.post(root + '/rule/status', { id, version, enabled: !enabled })
export const cases = params => request.get(root + '/case/search', { params }).then(r => r.data)
export const review = (id, status) => request.post(root + '/case/review', { id, status })
