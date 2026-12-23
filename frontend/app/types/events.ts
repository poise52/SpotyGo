export interface DeviceAuthInfo {
  url: string
  code: string
  expiresAt: string
}

export interface AppErrorPayload {
  code: string
  message: string
}
