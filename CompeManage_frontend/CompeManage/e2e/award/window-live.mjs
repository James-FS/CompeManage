import { chromium, expect } from '@playwright/test'

const { url, tokens } = JSON.parse(process.env.COMPE_WINDOW_FIXTURE)
const browser = await chromium.launch()
const endpoint = url + '/api/award/student/window'
const headers = role => ({ Authorization: 'Bearer ' + tokens[role] })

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
  const button = admin.getByRole('button', { name: '学生获奖申报设置' })
  const dialog = admin.getByRole('dialog', { name: '学生获奖申报设置' })
  const toggle = dialog.getByRole('switch')
  const save = dialog.getByRole('button', { name: '保存' })
  await button.click()
  await expect(toggle).toBeChecked()
  await dialog.locator('.el-switch').click()
  await dialog.getByRole('button', { name: '取消' }).click()
  await expect(dialog).toBeHidden()
  await button.click()
  await expect(toggle).toBeChecked()
  for (const role of ['student', 'operations', 'college_admin']) {
    const result = await admin.request.put(endpoint, { headers: headers(role), data: { open: false } })
    expect(result.status()).toBe(403)
  }
  await entry.click()
  const submit = student.locator('.btn-submit')
  await expect(submit).toBeEnabled()
  await dialog.locator('.el-switch').click()
  await save.click()
  await expect(dialog).toBeHidden()
  const late = await student.request.post(url + '/api/award/student/supplement', { headers: headers('student'), data: {} })
  expect(late.status()).toBe(403)
  expect((await late.json()).error_type).toBe('award_window_closed')
  await student.reload()
  await expect(submit).toBeDisabled()
  await expect(submit).toHaveText('申报已关闭')
  await student.goto(url + '/#/award/student')
  await expect(student.getByText('学生获奖申报已关闭，仍可查看已有记录。')).toBeVisible()
  await expect(entry).toBeDisabled()
  await entry.hover()
  await expect(entry).toHaveCSS('cursor', 'not-allowed')
  await expect(entry).toHaveCSS('background-color', 'rgb(245, 247, 250)')
  await entry.click({ force: true })
  await expect(student).toHaveURL(url + '/#/award/student')
  await button.click()
  await expect(toggle).not.toBeChecked()
  await dialog.locator('.el-switch').click()
  await save.click()
  await expect(dialog).toBeHidden()
  await student.reload()
  await expect(entry).toBeEnabled()
} finally {
  await browser.close()
}
