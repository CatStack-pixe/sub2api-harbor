const root = '/user/private-pool/oauth'

export const privatePoolOAuthAPI = {
  async post<T>(path: string, payload?: unknown): Promise<T> {
    const { apiClient } = await import('./client')
    return (await apiClient.post<T>(`${root}${path}`, payload)).data
  },
  async get<T>(path: string): Promise<T> {
    const { apiClient } = await import('./client')
    return (await apiClient.get<T>(`${root}${path}`)).data
  }
}
