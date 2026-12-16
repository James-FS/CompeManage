// Started by TestFeedbackBrowserMySQL with a temporary database and signed sessions.
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import { chromium, expect } from '@playwright/test'

const { url, tokens } = JSON.parse(process.env.COMPE_FEEDBACK_FIXTURE)
const browser = await chromium.launch()
async function visit(role, path) {
  const page = await browser.newPage()
  page.setDefaultTimeout(10000)
  page.on('pageerror', err => console.error(err.message))
  page.on('response', r => {
    if (r.status() >= 400) console.error(r.status(), new URL(r.url()).pathname)
  })
  await page.addInitScript(({ role, token }) => {
    localStorage.setItem('token', token)
    localStorage.setItem('role', role)
    localStorage.setItem('userInfo', JSON.stringify({ role, name: '测试' + role }))
  }, { role, token: tokens[role] })
  await page.goto(url + '/#/' + path)
  return page
}

try {
  const student = await visit('student', 'home')
  const menu = page => page.getByRole('menuitem', { name: '系统反馈' })
  await expect(student.locator('.feedback-trigger')).toBeVisible()
  await expect(menu(student)).toHaveCount(0)
  const panel = student.locator('.feedback-panel')
  const issue = '首页通知无法查看，附上操作截图'
  const suggestion = '希望支持按时间排序'
  const originals = []
  const file = Buffer.from('反馈操作记录，第一步、第二步。')
  for (const text of [issue, suggestion]) {
    await student.locator('.feedback-trigger').click()
    await expect(panel.getByText('反馈类型')).toHaveCount(0)
    await expect(panel.locator('.file-upload-field__dropzone')).toBeVisible()
    expect((await panel.locator('.file-upload-field__dropzone').boundingBox()).height).toBeGreaterThanOrEqual(140)
    if (text === suggestion) await panel.getByLabel('具体位置', { exact: true }).fill('')
    await panel.locator('textarea').fill(text)
    if (text === issue) {
      for (const type of ['png', 'jpeg']) {
        const buffer = await panel.screenshot({ type })
        originals.push(buffer)
        await panel.locator('input[type=file]').setInputFiles({
          name: '反馈 截图.' + type, mimeType: 'image/' + type, buffer,
        })
        await expect(panel.getByText('已上传', { exact: true })).toHaveCount(originals.length)
      }
      await panel.locator('input[type=file]').setInputFiles({ name: '操作记录.txt', mimeType: 'text/plain', buffer: file })
      await expect(panel.getByText('已上传', { exact: true })).toHaveCount(3)
    }
    const posted = student.waitForResponse(r => r.url().endsWith('/api/feedback') && r.request().method() === 'POST')
    await panel.getByRole('button', { name: '提交反馈' }).click()
    const result = await posted
    assert.equal(result.status(), 200, await result.text())
    await expect(panel).toBeHidden()
    console.log('Submitted', text)
  }
  await student.close()
  const admin = await visit('school_admin', 'home')
  await menu(admin).click()
  await expect(admin).toHaveURL(url + '/#/feedback')
  const rows = admin.locator('.el-table__body tr')
  await expect(rows).toHaveCount(2)
  await expect(rows.first()).toContainText(suggestion)
  await expect(admin.getByText('反馈类型')).toHaveCount(0)
  const row = rows.filter({ hasText: issue })
  await expect(row).toContainText('测试student')
  await row.getByText('查看详情').click()
  const dialog = admin.getByRole('dialog')
  await expect(dialog).toContainText('测试学院')
  await expect(dialog).toContainText(issue)
  for (const [i, original] of originals.entries()) {
    const [downloaded] = await Promise.all([
      admin.waitForEvent('download'),
      dialog.locator('.file-name').nth(i).click(),
    ])
    assert.ok((await readFile(await downloaded.path())).equals(original))
    const [popup, image] = await Promise.all([
      admin.waitForEvent('popup'),
      admin.waitForResponse(r => r.url().includes('/api/file/download/feedback/')),
      dialog.getByRole('button', { name: /^预览 / }).nth(i).click(),
    ])
    assert.equal(image.status(), 200)
    await popup.waitForFunction(() => document.querySelector('img')?.naturalWidth > 0)
    const bytes = await popup.evaluate(async () => {
      const response = await fetch(location.href)
      return Array.from(new Uint8Array(await response.arrayBuffer()))
    })
    assert.ok(Buffer.from(bytes).equals(original))
    await popup.close()
    console.log('Preview and byte comparison passed', i + 1)
    const request = admin.request
    for (const role of ['other', 'college_admin']) {
      const headers = { Authorization: 'Bearer ' + tokens[role] }
      for (const path of [url + '/api/feedback', image.url()]) {
        assert.equal((await request.get(path, { headers })).status(), 403, role + ' ' + path)
      }
      const data = { kind: 'issue', module: '首页', location: '通知', description: issue, images: [new URL(image.url()).pathname] }
      assert.equal((await request.post(url + '/api/feedback', { headers, data })).status(), 400)
    }
  }
  const ops = await visit('operations', 'home')
  await ops.getByRole('menuitem', { name: '反馈处理' }).click()
  await expect(ops).toHaveURL(url + '/#/feedback/manage')
  const ticket = ops.locator('.el-table__body tr').filter({ hasText: issue })
  await expect(ticket).toContainText('待处理')
  await ticket.getByText('查看处理').click()
  const detail = ops.getByRole('dialog')
  const [download, response] = await Promise.all([
    ops.waitForEvent('download'),
    ops.waitForResponse(r => r.url().includes('/api/file/download/feedback/')),
    detail.getByText('操作记录.txt', { exact: true }).click(),
  ])
  assert.ok((await readFile(await download.path())).equals(file))
  const headers = role => ({ Authorization: 'Bearer ' + tokens[role] })
  assert.equal((await ops.request.get(response.url(), { headers: headers('other') })).status(), 403)
  await detail.getByText('已解决').click()
  await detail.locator('textarea').fill('测试已核实')
  const [saved] = await Promise.all([
    ops.waitForResponse(r => r.request().method() === 'PUT' && r.url().includes('/api/feedback/')),
    detail.getByText('保存处理结果').click(),
  ])
  assert.equal(saved.status(), 200)
  await expect(ticket).toContainText('已解决')
  for (const role of ['school_admin', 'college_admin', 'student', 'operations']) {
    const res = await ops.request.put(saved.url(), { headers: headers(role), data: { status: 'pending', revision: 0 } })
    assert.equal(res.status(), role === 'operations' ? 400 : 403)
  }
  await admin.reload()
  await row.getByText('查看详情').click()
  await expect(dialog).toContainText('测试operations')
  await expect(dialog).toContainText('测试已核实')
  await expect(dialog).toContainText('已解决')
  await expect(dialog.getByText('保存处理结果')).toHaveCount(0)
  console.log('Operations download, status update, stale write and access checks passed')
} finally {
  await browser.close()
}
