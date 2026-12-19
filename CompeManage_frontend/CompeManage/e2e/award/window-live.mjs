import { chromium, expect } from '@playwright/test'

const { url, tokens } = JSON.parse(process.env.COMPE_WINDOW_FIXTURE)
const browser = await chromium.launch()
const endpoint = url + '/api/award/student/window'
const headers = role => ({ Authorization: 'Bearer ' + tokens[role] })
const format = seconds => new Date((seconds + 28800) * 1000).toISOString().slice(0, 19).replace('T', ' ')

async function visit(role, path) {
  const page = await browser.newPage()
  page.setDefaultTimeout(5000)
  await page.addInitScript(({ role, token }) => {
    localStorage.setItem('role', role)
    localStorage.setItem('token', token)
    localStorage.setItem('userInfo', JSON.stringify({ role, username: 'F000' }))
  }, { role, token: tokens[role] })
  await page.goto(url + '/#/award/' + path)
  return page
}

try {
  const admin = await visit('school_admin', 'list')
  const student = await visit('student', 'student')
  const entry = student.locator('.declare-btn')
  await expect(entry).toBeEnabled()
  const button = admin.getByRole('button', { name: '学生获奖申报时段' })
  await button.click()
  const dialog = admin.getByRole('dialog', { name: '学生获奖申报时段' })
  await dialog.getByText('指定时段').click()
  const fields = dialog.locator('input[role="combobox"]')
  const now = Math.floor(Date.now() / 1000)
  async function fill(index, seconds) {
    await fields.nth(index).click()
    await fields.nth(index).fill(format(seconds))
    await expect(fields.nth(index)).toHaveValue(format(seconds))
    await fields.nth(index).press('Tab')
    await dialog.getByText('开放方式').click()
    await expect(fields.nth(index)).toHaveValue(format(seconds))
  }
  const save = dialog.getByRole('button', { name: '保存' })
  await fill(0, now + 300)
  await fill(1, now + 300)
  await save.click()
  await expect(dialog.getByText('截止时间必须晚于开始时间')).toBeVisible()
  await fill(1, now + 600)
  await save.click()
  await expect(dialog).toBeHidden()
  await button.click()
  await expect(fields.first()).toHaveValue(format(now + 300))
  await expect(fields.last()).toHaveValue(format(now + 600))
  await student.clock.install()
  await student.reload()
  await expect(student.getByText('申报尚未开放')).toBeVisible()
  await expect(entry).toBeDisabled()
  await student.clock.fastForward(310000)
  await expect(student.getByText('申报开放中')).toBeVisible()
  await expect(entry).toBeEnabled()
  await student.clock.fastForward(300000)
  await expect(student.getByText('申报已截止')).toBeVisible()
  await expect(entry).toBeDisabled()
  async function change(end) {
    const data = { enabled: true, start: now - 600, end }
    const response = await admin.request.put(endpoint, { headers: headers('school_admin'), data })
    expect(response.status()).toBe(200)
  }
  for (const role of ['student', 'operations', 'college_admin']) {
    const result = await admin.request.put(endpoint, { headers: headers(role), data: { enabled: false } })
    expect(result.status()).toBe(403)
  }
  await change(now + 300)
  await student.reload()
  await expect(entry).toBeEnabled()
  await entry.click()
  const submit = student.locator('.btn-submit')
  await expect(submit).toBeEnabled()
  await change(now - 1)
  const late = await student.request.post(url + '/api/award/student/supplement', { headers: headers('student'), data: {} })
  expect(late.status()).toBe(403)
  expect((await late.json()).error_type).toBe('award_window_closed')
  await student.reload()
  await expect(submit).toBeDisabled()
  await expect(submit).toHaveText('申报已截止')
  await change(now + 600)
  await student.reload()
  await expect(submit).toBeEnabled()
} finally {
  await browser.close()
}
