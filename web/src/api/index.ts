import axios from 'axios'
import { TOKEN_KEY, logout } from '../composables/useAuth'
import { requestTraceparent } from '../monitor'
import { CLIENT_ID } from '../config/client'

// 导出共享 axios 实例：同目录的领域模块（如 poetry.ts）复用拦截器与 baseURL。
export const http = axios.create({
  baseURL: '/api',
  timeout: 30000,
})

// 请求拦截器：注入 Bearer 令牌、应用客户端标识与 W3C traceparent；用户身份由
// 网关校验 JWT 后注入，前端不再直接携带 X-User-Id。
// X-Client-Id 声明登录发起方应用：JWT 的 aud（应用受众）由该标识决定，
// 网关按路由前缀校验应用匹配，多应用间令牌不通用。
// traceparent 使每个 API 请求在前端事件与后端链路间共用同一 Trace ID：
// 前端报"接口慢"时，可直接用该 ID 在 Tempo 中下钻后端 SQL/第三方调用耗时。
export function authRequestInterceptor(config: import('axios').InternalAxiosRequestConfig) {
  const token = localStorage.getItem(TOKEN_KEY)
  if (token) {
    config.headers.Authorization = `Bearer ${token}`
  }
  config.headers['X-Client-Id'] = CLIENT_ID
  try {
    config.headers.traceparent = requestTraceparent()
  } catch {
    /* trace 注入失败不影响业务请求 */
  }
  return config
}

// 401 统一处理：清除登录态并跳转登录页（避免重复跳转）。
export async function authResponseErrorInterceptor(error: unknown) {
  const status = (error as { response?: { status?: number } })?.response?.status
  if (status === 401) {
    logout()
    const { default: router } = await import('../router')
    if (router.currentRoute.value.path !== '/login') {
      await router.push('/login')
    }
  }
  return Promise.reject(error)
}

http.interceptors.request.use(authRequestInterceptor)
http.interceptors.response.use((res) => res, authResponseErrorInterceptor)

// 统一响应结构。
export interface ApiResponse<T = unknown> {
  code: number
  message: string
  data?: T
}

// 发送验证码结果：ticket 供登录携带，debugCode 仅开发模式返回。
export interface SendCodeResult {
  ticket: string
  debugCode?: string
}

// 登录用户信息。
export interface User {
  id: number
  account: string
  phone: string | null
  email: string | null
  name: string
  email_verified: boolean
}

// 发送短信验证码（mock 通道，验证码记录在 user-service 日志）。
export async function sendSmsCode(phone: string): Promise<SendCodeResult> {
  const { data } = await http.post<ApiResponse<{ ticket: string; debug_code?: string }>>(
    '/users/auth/sms/code',
    { phone },
  )
  const d = data.data as { ticket: string; debug_code?: string }
  return { ticket: d.ticket, debugCode: d.debug_code }
}

// 手机验证码登录（未注册手机号自动注册），成功返回 JWT 与用户信息。
export async function smsLogin(phone: string, code: string, ticket: string): Promise<{ token: string; user: User }> {
  const { data } = await http.post<ApiResponse<{ token: string; user: User }>>(
    '/users/auth/sms/login',
    { phone, code, ticket },
  )
  return data.data as { token: string; user: User }
}

// 发送邮箱验证码结果：debugCode 仅开发模式返回。
export interface SendEmailCodeResult {
  debugCode?: string
}

// 发送邮箱验证码：purpose 为 'register'（注册确认）或 'reset'（密码重置）。
export async function sendEmailCode(email: string, purpose: 'register' | 'reset'): Promise<SendEmailCodeResult> {
  const { data } = await http.post<ApiResponse<{ debug_code?: string }>>(
    '/users/auth/email/code',
    { email, purpose },
  )
  const d = data.data as { debug_code?: string }
  return { debugCode: d.debug_code }
}

// 邮箱+密码注册（凭注册验证码），成功返回 JWT 与用户信息。
export async function emailRegister(
  email: string,
  password: string,
  code: string,
): Promise<{ token: string; user: User }> {
  const { data } = await http.post<ApiResponse<{ token: string; user: User }>>(
    '/users/auth/email/register',
    { email, password, code },
  )
  return data.data as { token: string; user: User }
}

// 密码登录：account 为手机号或邮箱。
export async function passwordLogin(account: string, password: string): Promise<{ token: string; user: User }> {
  const { data } = await http.post<ApiResponse<{ token: string; user: User }>>(
    '/users/auth/password/login',
    { account, password },
  )
  return data.data as { token: string; user: User }
}

// 通过邮箱验证码重置密码。
export async function resetPassword(email: string, code: string, password: string): Promise<void> {
  await http.post('/users/auth/password/reset', { email, code, password })
}

// 查询当前登录用户信息（身份由网关从 JWT 注入）。
export async function getMe(): Promise<User> {
  const { data } = await http.get<ApiResponse<User>>('/users/me')
  return data.data as User
}

// 修改当前用户登录密码：需校验当前密码，成功后新密码用于下次登录。
export async function changePassword(oldPassword: string, newPassword: string): Promise<void> {
  await http.put('/users/me/password', { old_password: oldPassword, new_password: newPassword })
}

// 修改当前用户昵称，返回更新后的用户信息。
export async function updateMyName(name: string): Promise<User> {
  const { data } = await http.put<ApiResponse<User>>('/users/me', { name })
  return data.data as User
}

// 识别任务。
export interface RecognitionTask {
  id: number
  image_id: number
  status: 'pending' | 'processing' | 'success' | 'failed'
  progress: number
  progress_text?: string
  result_json?: string
  error_message?: string
  provider: string
}

// 题目配图引用：存储 key + 图号标识（如"图1"）。
//
// 图号来自识别阶段：AI 重绘只保留图形本身，原图的"图1/图2"文字标注需要显式保留，
// 才能在导出文档里标注回配图。label 缺省表示该图无图号。
export interface QuestionImageRef {
  key: string
  label?: string
}

// 题干中的表格：题干文本里以 {{table1}} 占位，按 id 关联。
export interface QuestionTable {
  id: string
  headers: string[]
  rows: string[][]
}

// 识别结果。
export interface RecognitionResult {
  stem_text: string
  answer: string
  subject?: string
  question_type?: string
  geometry: { shape_type: string; properties: Record<string, string>; description: string }
  // 几何重绘产出的子图：key 为独立 SVG 的存储 key，label 为图号（如"图1"）；
  // 一张原图含多个几何子图时逐个列出。
  redraw_figures?: QuestionImageRef[]
  // 几何重绘求解报告。
  redraw_report?: {
    max_hard: number
    max_soft: number
    attempts: number
    consistent: boolean
  }
  // 服务端在识别前把整图转正所用的顺时针角度（0/90/180/270，不含 EXIF 方向）。
  // 用于把本地预览图转到与模型识别时相同的朝向。
  image_rotation?: number
  // 题干中的表格：stem_text 里以 {{table1}} 占位。
  tables?: QuestionTable[]
  // 文档识别出的多道题。
  questions?: QuestionItem[]
  // 非致命错误提示（如公式/几何识别失败）。
  warning?: string
}

// 文档识别拆分出的单道题。
export interface SubQuestion {
  label: string
  text: string
  geometry_refs: number[]
  geometry_desc: string
  geometry_keys?: string[]
}

export interface QuestionItem {
  stem_text: string
  answer: string
  subject?: string
  question_type?: string
  geometry: { shape_type: string; properties: Record<string, string>; description: string }
  sub_questions?: SubQuestion[]
}

// 分类。
export interface Category {
  id: number
  parent_id: number | null
  name: string
  type: string
  sort_order: number
}

// 上传图片并创建识别任务。
export async function uploadImage(file: File): Promise<RecognitionTask> {
  const form = new FormData()
  form.append('image', file)
  const { data } = await http.post<ApiResponse<RecognitionTask>>('/recognition/tasks', form)
  return data.data as RecognitionTask
}

// 上传 word/pdf 文档并创建识别任务。
export async function uploadDocument(file: File): Promise<RecognitionTask> {
  const form = new FormData()
  form.append('document', file)
  const { data } = await http.post<ApiResponse<RecognitionTask>>('/recognition/tasks', form)
  return data.data as RecognitionTask
}

// 判断文件是否为文档类型（word/pdf）。
export function isDocument(file: File): boolean {
  const name = file.name.toLowerCase()
  return name.endsWith('.docx') || name.endsWith('.pdf') || name.endsWith('.doc')
}

// 查询识别任务状态。
export async function getTask(id: number): Promise<RecognitionTask> {
  const { data } = await http.get<ApiResponse<RecognitionTask>>(`/recognition/tasks/${id}`)
  return data.data as RecognitionTask
}

// 重试识别任务。
export async function retryTask(id: number): Promise<void> {
  await http.post(`/recognition/tasks/${id}/retry`)
}

// 批量获取识别产物（几何重绘 SVG 等）的短时签名访问 URL，返回 key -> url 映射。
// <img> 无法携带 Authorization 头，图片一律走签名 URL 访问。
export async function getRecognitionFileURLs(
  taskId: number,
  keys: string[],
): Promise<Record<string, string>> {
  const { data } = await http.post<ApiResponse<{ urls: Record<string, string> }>>(
    '/recognition/file-urls',
    { task_id: taskId, keys },
  )
  return (data.data as { urls?: Record<string, string> } | null)?.urls ?? {}
}

// 批量获取错题正式区配图（committed/）的短时签名访问 URL，返回 key -> url 映射。
export async function getMistakeFileURLs(keys: string[]): Promise<Record<string, string>> {
  const { data } = await http.post<ApiResponse<{ urls: Record<string, string> }>>(
    '/mistakes/file-urls',
    { keys },
  )
  return (data.data as { urls?: Record<string, string> } | null)?.urls ?? {}
}

// 查询分类。
export async function listCategories(type?: string): Promise<Category[]> {
  const { data } = await http.get<ApiResponse<Category[]>>('/categories', {
    params: { type },
  })
  return (data.data as Category[]) ?? []
}

// 题目。
// 年级固定选项：录入页与编辑弹窗共用同一口径（与列表分组顺序一致）。
export const GRADE_OPTIONS: string[] = ['七年级上', '七年级下', '八年级上', '八年级下', '九年级上', '九年级下']

export interface Question {
  id: number
  subject: string
  grade?: string
  stem_text: string
  answer: string
  analysis: string
  question_type: string
  image?: string // JSON 字符串：配图引用数组（QuestionImageRef[]，含图号）
  knowledge_points?: string // JSON 字符串：知识点标签数组
  source?: string // 题目来源（试卷/练习册等）
}

// 单条复习记录。
export interface ReviewRecord {
  reviewed_at: string // 复习时间
  result: string // 复习结果
  /** 本次重做仍出错的原因，结果为「正确」时为空。 */
  wrong_reason?: string
}

// 错题（含关联题目）。
export interface Mistake {
  id: number
  user_id: number
  question_id: number
  wrong_reason: string
  source: string // 该次错题的来源
  review_records?: ReviewRecord[] // 复习记录
  recorded_at: string
  question?: Question
}

// 创建题目（题目本体，供错题关联）。
export async function createQuestion(payload: Record<string, unknown>): Promise<Question> {
  const { data } = await http.post<ApiResponse<Question>>('/questions', payload)
  return data.data as Question
}

// 保存错题（需先创建题目得到 question_id）。
export async function createMistake(payload: Record<string, unknown>): Promise<unknown> {
  const { data } = await http.post<ApiResponse>('/mistakes', payload)
  return data.data
}

// 更新错题（修正错误原因、来源、重做记录等）。
//
// 服务端按整条记录覆盖保存，payload 需带上 user_id/question_id/recorded_at 等
// 不可丢字段，否则会被写成零值；前端在编辑弹窗里基于原记录构造。
export async function updateMistake(id: number, payload: Record<string, unknown>): Promise<Mistake> {
  const { data } = await http.put<ApiResponse<Mistake>>(`/mistakes/${id}`, payload)
  return data.data as Mistake
}

// 更新题目（如修改年级）。服务端按整条记录覆盖保存（仅保留 created_at），
// payload 需带上 subject/stem_text/answer 等全部题目字段，否则会被写成零值；
// 前端在编辑弹窗里基于原题目构造。
export async function updateQuestion(id: number, payload: Record<string, unknown>): Promise<Question> {
  const { data } = await http.put<ApiResponse<Question>>(`/questions/${id}`, payload)
  return data.data as Question
}

// 删除错题：后端会级联清理题目、图片记录、识别任务等关联数据，
// 并删除存储（本地/S3）中的正式区配图文件。
export async function deleteMistake(id: number): Promise<void> {
  await http.delete(`/mistakes/${id}`)
}

// 错题列表查询参数：分页 + 服务端筛选。
export interface MistakeListParams {
  offset?: number
  limit?: number
  /** 关键词：空格分隔多个词，全部命中（匹配 题干/知识点/题型/来源）。 */
  keyword?: string
  /** 学科精确匹配。 */
  subject?: string
  /** 来源精确匹配（题目来源优先，其次错题记录来源）。 */
  source?: string
}

// 错题列表查询结果：当前页条目、总数与分面计数。
export interface MistakeListResult {
  items: Mistake[]
  total: number
  /** 学科分布计数（仅按关键词统计）。 */
  subjectCounts: Record<string, number>
  /** 来源分布计数（仅按关键词统计，不含空来源）。 */
  sourceCounts: Record<string, number>
}

// 查询错题列表：筛选在服务端完成，返回当前页、总数与分面计数。
export async function listMistakes(params: MistakeListParams = {}): Promise<MistakeListResult> {
  const { offset = 0, limit = 20, keyword, subject, source } = params
  const query: Record<string, string | number> = { offset, limit }
  if (keyword?.trim()) query.keyword = keyword.trim()
  if (subject) query.subject = subject
  if (source) query.source = source

  const { data } = await http.get<ApiResponse<{
    items: Mistake[]
    total: number
    subject_counts?: Record<string, number>
    source_counts?: Record<string, number>
  }>>('/mistakes', { params: query })

  return {
    items: data.data?.items ?? [],
    total: data.data?.total ?? 0,
    subjectCounts: data.data?.subject_counts ?? {},
    sourceCounts: data.data?.source_counts ?? {},
  }
}

// 导出格式。
export type ExportFormat = 'pdf' | 'docx'

// 导出错题：服务端直接返回文件流，文件名由 Content-Disposition 给出。
//
// 导出耗时明显高于普通接口（需取图与排版），这里单独放宽超时，不影响列表等请求。
export async function exportMistakes(
  ids: number[],
  format: ExportFormat,
): Promise<{ blob: Blob; filename: string }> {
  const response = await http.post(
    '/mistakes/export',
    { ids, format },
    { responseType: 'blob', timeout: 120000 },
  )
  const filename =
    parseContentDisposition(response.headers['content-disposition']) ?? `我的错题本.${format}`
  return { blob: response.data as Blob, filename }
}

// parseContentDisposition 解析响应头中的文件名，优先 RFC 5987 的 filename*（UTF-8）。
export function parseContentDisposition(disposition?: string): string | null {
  if (!disposition) return null

  const utf8Match = /filename\*=UTF-8''([^;]+)/i.exec(disposition)
  if (utf8Match?.[1]) {
    try {
      return decodeURIComponent(utf8Match[1])
    } catch {
      return null
    }
  }

  const asciiMatch = /filename="?([^";]+)"?/i.exec(disposition)
  return asciiMatch?.[1] ?? null
}
