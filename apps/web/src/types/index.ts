// 前端类型定义集中在这里。
//
// 与后端 dto 一一对应：字段名保持一致，改接口时两边一起改，
// 不要在前端另起一套「更顺手」的名字——那会让每次联调都要查一遍对应关系。

/** 后端统一分页响应里的 data 部分。 */
export interface PageResult<T> {
  list: T[]
  total: number
  page: number
  page_size: number
}

/** 示例实体。 */
export interface NoteItem {
  id: number
  title: string
  content: string
  /** 创建者的 users.id（字符串，形如 "usr_xxx"）。 */
  owner_id: string
  created_at: string
  updated_at: string
}

/** 当前登录账号。字段与后端 dto.UserInfo 一一对应。 */
export interface UserInfo {
  id: string
  name: string
  email: string
  role: string
  status: string
}

/** 登录成功的响应体。 */
export interface LoginResult {
  token: string
  expires_at: number
  user: UserInfo
}
