export type TagTone = 'default' | 'info' | 'warning' | 'success' | 'error' | 'primary'

export interface StatusMeta {
  label: string
  type?: TagTone
}
