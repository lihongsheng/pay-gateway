import request from '@/utils/request'

// user
export const userList   = (params) => request.get('/private/v1/system/user/list', { params })
export const userCreate = (data)   => request.post('/private/v1/system/user', data)
export const userUpdate = (data)   => request.put('/private/v1/system/user', data)
export const userDelete = (id)     => request.delete('/private/v1/system/user/' + id)

// upload
export const uploadFile = (file) => {
  const fd = new FormData()
  fd.append('file', file)
  return request.post('/private/v1/base/upload', fd, {
    headers: { 'Content-Type': 'multipart/form-data' }
  })
}

// role
export const roleList       = (params)  => request.get('/private/v1/system/role/list', { params })
export const roleCreate     = (data)    => request.post('/private/v1/system/role', data)
export const roleUpdate     = (data)    => request.put('/private/v1/system/role', data)
export const roleDelete     = (id)      => request.delete('/private/v1/system/role/' + id)
export const roleAuth            = (data)    => request.post('/private/v1/system/role/auth', data)
export const roleAuthDetail      = (id)      => request.get('/private/v1/system/role/auth/' + id)
export const roleSetDefaultRouter = (id, data) => request.put('/private/v1/system/role/' + id + '/default-router', data)

// menu
export const menuTree   = (params) => request.get('/private/v1/system/menu/tree', { params })
export const menuCreate = (data)    => request.post('/private/v1/system/menu', data)
export const menuUpdate = (data)    => request.put('/private/v1/system/menu', data)
export const menuDelete = (id)      => request.delete('/private/v1/system/menu/' + id)
