import { apiClient } from './client'

const root = '/user/private-pool/oauth'

export const privatePoolOAuthAPI = {
  async post<T>(path: string, payload?: unknown): Promise<T> {
    return (await apiClient.post<T>(`${root}${path}`, payload)).data
  },
  async get<T>(path: string): Promise<T> {
    return (await apiClient.get<T>(`${root}${path}`)).data
  }
}
