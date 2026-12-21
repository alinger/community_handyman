import { useUserStore } from '@/store/user'

/**
 * 需要登录才能访问的页面：内容本身就是「这个用户的数据」。
 * 预约页（pages/order/create）不在此列 —— 服务方案、日期时段、价格是公开信息，
 * 访客应当能先浏览体验，只有选地址、试算、提交才由页面按需引导登录。
 */
const AUTH_PAGES = [
  'pages/order/list',
  'pages/order/detail',
  'pages/address/',
  'pages/settings/',
  'pages/provider/',
]

/** 访客可浏览的页面：不拦，页面内自行降级展示（浏览板块不应要求授权） */
const GUEST_PAGES = [
  'pages/index/index',
  'pages/mine/index',
  'pages/doc/index',
  'pages/scope/index',
  'pages/order/create',
]

function currentRoute(): { route: string; redirect: string } {
  const pages = getCurrentPages()
  const cur = pages.length ? pages[pages.length - 1] : null
  const route = (cur as { route?: string } | null)?.route || ''
  const options = ((cur as { options?: Record<string, string> } | null)?.options) || {}

  let redirect = route ? `/${route}` : '/pages/index/index'
  const qs = Object.keys(options)
    .filter((k) => options[k] !== undefined)
    .map((k) => `${k}=${encodeURIComponent(options[k])}`)
    .join('&')
  if (qs) redirect += `?${qs}`
  return { route, redirect }
}

/** 受限页面的用途说明：弹窗里讲清「为什么这次要登录」 */
const AUTH_TIPS: [string, string][] = [
  ['pages/order/list', '查看我的订单需要登录，是否前往登录？'],
  ['pages/order/detail', '查看订单详情需要登录，是否前往登录？'],
  ['pages/address/', '管理常用地址需要登录，是否前往登录？'],
  ['pages/settings/', '账号设置需要登录，是否前往登录？'],
  ['pages/provider/', '服务方功能需要登录，是否前往登录？'],
]

/**
 * 页面级登录守卫。未登录时弹窗说明原由并询问是否去登录，返回 false。
 *
 * 用法：在页面 onShow / onLoad 的第一行调用
 *   if (!ensureAuth()) return
 *
 * 为什么不用 uni.addInterceptor：拦截器只能拦 navigateTo/reLaunch 这类主动跳转，
 * 无法拦住用户直接打开页面、或从 tab 切换过来的情况，页面级判断才是唯一可靠的位置。
 *
 * 不能在 onShow 里直接 reLaunch 登录页：若本页本身是被 reLaunch 打开的
 * （例如点自定义 TabBar 进订单页），两次 reLaunch 会互相打断，页面停在空白渲染态。
 * 访客态放行浏览类页面，其余弹窗由用户决定；取消时回首页继续浏览，不停在空白受限页。
 */
export function ensureAuth(): boolean {
  const user = useUserStore()
  if (user.isLoggedIn) return true

  const { route, redirect } = currentRoute()

  // 已经在登录/注册等公开页时不再重复跳，避免死循环
  if (route.startsWith('pages/auth/')) return true

  const needAuth = AUTH_PAGES.some((p) => route.startsWith(p))
  const canGuest = GUEST_PAGES.some((p) => route.startsWith(p))

  // 访客态且当前页允许浏览：放行，页面自己处理无数据的情况
  if (user.isGuest && canGuest && !needAuth) return true

  const content = AUTH_TIPS.find(([p]) => route.startsWith(p))?.[1] || '登录后才能查看此页，是否前往登录？'
  uni.showModal({
    title: '需要登录',
    content,
    confirmText: '去登录',
    cancelText: '再逛逛',
    success: (r) => {
      // 本页可能刚由 reLaunch 打开（自定义 TabBar、分享直达），回调里立刻再
      // reLaunch 会打断首帧渲染，出现白屏。延后一帧等页面稳定再跳。
      setTimeout(() => {
        if (r.confirm) {
          uni.reLaunch({ url: `/pages/auth/login?redirect=${encodeURIComponent(redirect)}&reason=auth` })
        } else {
          uni.reLaunch({ url: '/pages/index/index' })
        }
      }, 150)
    },
  })
  return false
}

/**
 * 受限操作前调用（如选服务地址、提交预约、查看我的订单）：
 * 未登录时弹窗说明原因并询问是否去登录，返回 false。
 * 给用户一个「再逛逛」的退路，比直接跳走体验好；
 * redirect 带上当前页与参数，登录成功后回到原页面继续操作。
 */
/**
 * 登录/授权弹窗专用错误文案。
 *
 * 后端 `service/wechat_auth.go` 的错误枚举里带「微信登录已失效」「未配置微信登录」等字样，
 * 若原样透传到登录页/资料页弹窗，等于又在「调用手机号快速验证组件的前置页面」
 * 出现易混淆的官方字样。这里统一中性化，只影响登录相关弹窗，其它页面的错误提示不动。
 */
export function neutralAuthError(e: unknown): string {
  const raw = (e as { message?: string } | null)?.message || ''
  const safe = raw
    .replace(/微信(一键|授权)*登录/g, '快捷登录')
    .replace(/微信「手机号快速验证组件」/g, '手机号快捷登录')
    .replace(/微信手机号/g, '手机号快捷登录')
    .replace(/微信/g, '平台')
  return safe || '请稍后重试'
}

export function requireLogin(content = '登录后才能继续操作，是否前往登录？', target?: string): boolean {
  const user = useUserStore()
  if (user.isLoggedIn) return true

  const { redirect: current } = currentRoute()
  const back = target || current
  uni.showModal({
    title: '需要登录',
    content,
    confirmText: '去登录',
    cancelText: '再逛逛',
    success: (r) => {
      if (r.confirm) {
        uni.reLaunch({ url: `/pages/auth/login?redirect=${encodeURIComponent(back)}&reason=auth` })
      }
    },
  })
  return false
}
