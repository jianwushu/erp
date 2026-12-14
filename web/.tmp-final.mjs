import { chromium } from 'playwright-core'

const API = 'http://127.0.0.1:8070/api/v1'
const cap = await (await fetch(`${API}/system/auth/captcha`)).json()
const svg = Buffer.from(cap.data.image.split(',')[1], 'base64').toString()
const m = svg.match(/>(\d+)\s*([+-])\s*(\d+)\s*=\s*\?</)
const ans = m[2] === '+' ? Number(m[1]) + Number(m[3]) : Number(m[1]) - Number(m[3])
const lr = await (
  await fetch(`${API}/system/auth/login`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({
      username: 'demo_admin',
      password: 'Admin@123',
      captchaId: cap.data.captchaId,
      captchaCode: String(ans),
      extra: { tenantCode: 'demo_mfg' },
    }),
  })
).json()

const browser = await chromium.launch({ channel: 'msedge', headless: true })
const ctx = await browser.newContext({ viewport: { width: 1280, height: 860 } })
await ctx.addInitScript(([a, r]) => {
  localStorage.setItem('ba_access_token', a)
  localStorage.setItem('ba_refresh_token', r)
}, [lr.data.accessToken, lr.data.refreshToken])
const page = await ctx.newPage()
const errs = []
page.on('console', (msg) => {
  const t = msg.type()
  const txt = String(msg.text())
  if ((t === 'error' || t === 'warning') && !txt.includes('deprecated')) errs.push(`[${t}] ${txt.slice(0, 120)}`)
})
page.on('pageerror', (e) => errs.push(`[pageerror] ${e.message.slice(0, 120)}`))

const nav = async (p) => {
  await page.evaluate((path) => document.querySelector('#app').__vue_app__.config.globalProperties.$router.push(path), p)
  await page.waitForTimeout(1500)
}

await page.goto('http://localhost:5173/pur/order', { waitUntil: 'networkidle' })
await page.waitForTimeout(1500)
const rows1 = await page.locator('table tbody tr').count()
console.log('order rows:', rows1)

for (const p of ['/pur/requisition', '/pur/order', '/pur/receipt', '/pur/order', '/pur/price-change', '/pur/order']) {
  await nav(p)
  const rows = await page.locator('table tbody tr').count()
  console.log(`nav ${p} -> rows=${rows}`)
}

// 打开详情 + 关闭
const link = page.locator('td .el-link').first()
if (await link.count()) {
  await link.click()
  await page.waitForTimeout(1800)
  console.log('drawer open:', await page.locator('.erp-doc-form-drawer').count())
  await page.keyboard.press('Escape')
  await page.waitForTimeout(600)
}

console.log('--- console:', errs.length ? '\n' + errs.join('\n') : '(clean)')
await browser.close()
