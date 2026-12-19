import request from '@/utils/request'

export const pluginList = () => request.get('/private/v1/plugin/list')
